package updater

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	appUpdateID      = "runner-update-0f8c3a52-6d1e-4b7a-9c3e-1a2b3c4d5e6f"
	otherAppUpdateID = "runner-update-7d2e9b41-3a5c-4e8f-b1d2-6c7a8e9f0a1b"
)

type swappableCatalog struct {
	release Release
	calls   int
}

func (s *swappableCatalog) Latest(context.Context, CatalogQuery) (Release, error) {
	s.calls++
	return s.release, nil
}

func readStateBytes(t *testing.T, c *Coordinator) []byte {
	t.Helper()
	raw, err := os.ReadFile(c.statePath())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAppUpdateIDDrivesTheWholeTransactionIndependentOfReleaseID(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	archive := makeArchive(t, map[string][]byte{"meltora-runner": []byte("r"), "meltora-runner-updater": []byte("u")})
	rel := releaseFor(archive, 3, "0.5.1")
	rel.ReleaseID = "v0.5.1-stable-1800000000"
	c := newTestCoordinator(t, dir, fakeCatalog{release: rel}, fakeArtifacts{body: archive}, &fakeService{}, &fakeClock{now: time.Now()})
	prepared, err := c.Prepare(context.Background(), appUpdateID, "0.5.1")
	if err != nil {
		t.Fatalf("app update id refused: %v", err)
	}
	if prepared.Phase != PhasePrepared || prepared.UpdateID != appUpdateID {
		t.Fatalf("prepared=%+v", prepared)
	}
	if _, err := c.Activate(context.Background(), rel.ReleaseID); !errors.Is(err, ErrTransactionMismatch) {
		t.Fatalf("activation under the manifest release id err=%v", err)
	}
	if _, err := c.Activate(context.Background(), appUpdateID); err != nil {
		t.Fatal(err)
	}
	if err := c.Health(context.Background(), appUpdateID, "0.5.1"); err != nil {
		t.Fatal(err)
	}
	status, err := c.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.Phase != PhaseIdle || status.ReleaseID != rel.ReleaseID || status.InstalledUpdateID != appUpdateID || status.Version != "0.5.1" {
		t.Fatalf("status=%+v", status)
	}
}

func TestTargetVersionMismatchRefusesWithoutTouchingTheInstallation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	archive := makeArchive(t, map[string][]byte{"meltora-runner": []byte("r"), "meltora-runner-updater": []byte("u")})
	rel := releaseFor(archive, 3, "0.5.2")
	fetcher := &countingArtifacts{inner: fakeArtifacts{body: archive}}
	service := &fakeService{}
	c := newTestCoordinator(t, dir, fakeCatalog{release: rel}, fetcher, service, &fakeClock{now: time.Now()})
	currentBefore := mustReadlink(t, c.cfg.CurrentLink)
	slotsBefore := slotNames(t, c.cfg.VersionsDir)
	_, err := c.Prepare(context.Background(), appUpdateID, "0.5.1")
	if !errors.Is(err, ErrTargetVersionMismatch) {
		t.Fatalf("err=%v", err)
	}
	if got := errorCode(err); got != "target_version_mismatch" {
		t.Fatalf("errorCode=%q", got)
	}
	if fetcher.Calls() != 0 || len(service.Calls()) != 0 {
		t.Fatalf("downloads=%d service=%v", fetcher.Calls(), service.Calls())
	}
	if got := mustReadlink(t, c.cfg.CurrentLink); got != currentBefore {
		t.Fatalf("current changed to %q", got)
	}
	if got := slotNames(t, c.cfg.VersionsDir); strings.Join(got, ",") != strings.Join(slotsBefore, ",") {
		t.Fatalf("slots changed from %v to %v", slotsBefore, got)
	}
	state, err := c.loadState()
	if err != nil || state.Phase != PhaseIdle || state.UpdateID != "" || state.ConsecutiveFailures != 1 {
		t.Fatalf("state=%+v err=%v", state, err)
	}
}

func TestReusingAnUpdateIDWithAnotherTargetLeavesTheTransactionUnchanged(t *testing.T) {
	t.Parallel()
	archive := makeArchive(t, map[string][]byte{"meltora-runner": []byte("r"), "meltora-runner-updater": []byte("u")})
	rel := releaseFor(archive, 4, "0.5.1")
	setups := map[string]func(t *testing.T, c *Coordinator, clock *fakeClock){
		"prepared": func(t *testing.T, c *Coordinator, _ *fakeClock) {
			if _, err := c.Prepare(context.Background(), appUpdateID, "0.5.1"); err != nil {
				t.Fatal(err)
			}
		},
		"awaiting health": func(t *testing.T, c *Coordinator, _ *fakeClock) {
			if _, err := c.Prepare(context.Background(), appUpdateID, "0.5.1"); err != nil {
				t.Fatal(err)
			}
			if _, err := c.Activate(context.Background(), appUpdateID); err != nil {
				t.Fatal(err)
			}
		},
		"installed": func(t *testing.T, c *Coordinator, clock *fakeClock) {
			if _, err := c.Prepare(context.Background(), appUpdateID, "0.5.1"); err != nil {
				t.Fatal(err)
			}
			if _, err := c.Activate(context.Background(), appUpdateID); err != nil {
				t.Fatal(err)
			}
			if err := c.Health(context.Background(), appUpdateID, "0.5.1"); err != nil {
				t.Fatal(err)
			}
			clock.now = clock.now.Add(2 * time.Minute)
		},
		"rolled back": func(t *testing.T, c *Coordinator, clock *fakeClock) {
			if _, err := c.Prepare(context.Background(), appUpdateID, "0.5.1"); err != nil {
				t.Fatal(err)
			}
			if _, err := c.Activate(context.Background(), appUpdateID); err != nil {
				t.Fatal(err)
			}
			clock.now = clock.now.Add(2 * time.Minute)
			if err := c.Recover(context.Background()); err != nil {
				t.Fatal(err)
			}
			clock.now = clock.now.Add(2 * time.Minute)
		},
	}
	for name, setup := range setups {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			catalog := &swappableCatalog{release: rel}
			clock := &fakeClock{now: time.Unix(1_800_000_000, 0)}
			c := newTestCoordinator(t, dir, catalog, fakeArtifacts{body: archive}, &fakeService{}, clock)
			setup(t, c, clock)
			before := readStateBytes(t, c)
			callsBefore := catalog.calls
			_, err := c.Prepare(context.Background(), appUpdateID, "0.5.2")
			if !errors.Is(err, ErrTransactionMismatch) {
				t.Fatalf("reuse with another target err=%v", err)
			}
			if after := readStateBytes(t, c); !bytes.Equal(before, after) {
				t.Fatalf("stored transaction changed:\nbefore %s\nafter  %s", before, after)
			}
			if catalog.calls != callsBefore {
				t.Fatal("catalog consulted for a reused update id")
			}
		})
	}
}

func TestSameUpdateIDAndTargetWhilePreparedIsANoOp(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	archive := makeArchive(t, map[string][]byte{"meltora-runner": []byte("r"), "meltora-runner-updater": []byte("u")})
	rel := releaseFor(archive, 4, "0.5.1")
	catalog := &swappableCatalog{release: rel}
	fetcher := &countingArtifacts{inner: fakeArtifacts{body: archive}}
	c := newTestCoordinator(t, dir, catalog, fetcher, &fakeService{}, &fakeClock{now: time.Now()})
	if _, err := c.Prepare(context.Background(), appUpdateID, "0.5.1"); err != nil {
		t.Fatal(err)
	}
	before := readStateBytes(t, c)
	again, err := c.Prepare(context.Background(), appUpdateID, "0.5.1")
	if err != nil || again.Phase != PhasePrepared || again.UpdateID != appUpdateID {
		t.Fatalf("again=%+v err=%v", again, err)
	}
	if !bytes.Equal(before, readStateBytes(t, c)) || catalog.calls != 1 || fetcher.Calls() != 1 {
		t.Fatalf("idempotent prepare changed state or refetched: catalog=%d downloads=%d", catalog.calls, fetcher.Calls())
	}
	if _, err := c.Prepare(context.Background(), otherAppUpdateID, "0.5.1"); err == nil || !strings.Contains(err.Error(), "prepared") {
		t.Fatalf("a different update id during a prepared transaction err=%v", err)
	}
}

func TestInstalledAndFailedUpdateIDsStayKeyedByUpdateID(t *testing.T) {
	t.Parallel()
	archive := makeArchive(t, map[string][]byte{"meltora-runner": []byte("r"), "meltora-runner-updater": []byte("u")})
	rel := releaseFor(archive, 4, "0.5.1")
	t.Run("installed", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		clock := &fakeClock{now: time.Unix(1_800_000_000, 0)}
		c := newTestCoordinator(t, dir, &swappableCatalog{release: rel}, fakeArtifacts{body: archive}, &fakeService{}, clock)
		if _, err := c.Prepare(context.Background(), appUpdateID, "0.5.1"); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Activate(context.Background(), appUpdateID); err != nil {
			t.Fatal(err)
		}
		if err := c.Health(context.Background(), appUpdateID, "0.5.1"); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Prepare(context.Background(), appUpdateID, "0.5.1"); !errors.Is(err, ErrAlreadyInstalled) {
			t.Fatalf("duplicate installed update err=%v", err)
		}
	})
	t.Run("rolled back", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		clock := &fakeClock{now: time.Unix(1_800_000_000, 0)}
		c := newTestCoordinator(t, dir, &swappableCatalog{release: rel}, fakeArtifacts{body: archive}, &fakeService{}, clock)
		rollBackRelease(t, c, clock, Release{ReleaseID: appUpdateID, Version: "0.5.1"})
		status, err := c.Status(context.Background())
		if err != nil || status.FailedUpdateID != appUpdateID || status.FailedReleaseID != rel.ReleaseID {
			t.Fatalf("status=%+v err=%v", status, err)
		}
		clock.now = clock.now.Add(2 * time.Minute)
		if _, err := c.Prepare(context.Background(), appUpdateID, "0.5.1"); !errors.Is(err, ErrSuppressed) {
			t.Fatalf("retry of a rolled back update err=%v", err)
		}
	})
}

func TestManifestChecksRunBeforeTheTargetVersionMatch(t *testing.T) {
	t.Parallel()
	manifestClass := map[string]bool{
		"unsigned envelope": true, "untrusted key": true, "foreign key under a trusted id": true, "threshold two with one key": true,
		"key outside its validity window": true, "revoked key": true, "expired manifest": true, "lifetime over 48 hours": true,
		"issued in the future beyond skew": true, "wrong channel": true, "older than the running version": true,
		"sequence lower than observed": true, "same sequence with a different payload": true, "manifest origin not allowed": true,
	}
	for _, tc := range refusalCases() {
		if !manifestClass[tc.name] {
			continue
		}
		tc.target = "9.9.9"
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runRefusalCase(t, tc, false)
		})
	}
	t.Run("suppressed release", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		archive := makeArchive(t, map[string][]byte{"meltora-runner": []byte("r"), "meltora-runner-updater": []byte("u")})
		rel := releaseFor(archive, 4, "0.5.1")
		clock := &fakeClock{now: time.Unix(1_800_000_000, 0)}
		c := newTestCoordinator(t, dir, &swappableCatalog{release: rel}, fakeArtifacts{body: archive}, &fakeService{}, clock)
		rollBackRelease(t, c, clock, Release{ReleaseID: appUpdateID, Version: "0.5.1"})
		clock.now = clock.now.Add(2 * time.Minute)
		_, err := c.Prepare(context.Background(), otherAppUpdateID, "9.9.9")
		if !errors.Is(err, ErrSuppressed) || errorCode(err) != "release_suppressed" {
			t.Fatalf("suppressed release with a mismatched target err=%v code=%q", err, errorCode(err))
		}
	})
}

func TestManifestRefreshMidTransactionDoesNotBreakTheUpdate(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	archive := makeArchive(t, map[string][]byte{"meltora-runner": []byte("r"), "meltora-runner-updater": []byte("u")})
	first := releaseFor(archive, 5, "0.5.1")
	first.ReleaseID = "v0.5.1-stable-1800000000"
	refreshed := first
	refreshed.Sequence = 6
	refreshed.ReleaseID = "v0.5.1-stable-1800043200"
	refreshed.PayloadDigest = strings.Repeat("b", 64)
	catalog := &swappableCatalog{release: first}
	fetcher := &countingArtifacts{inner: fakeArtifacts{body: archive}}
	clock := &fakeClock{now: time.Unix(1_800_000_000, 0)}
	c := newTestCoordinator(t, dir, catalog, fetcher, &fakeService{}, clock)
	if _, err := c.Prepare(context.Background(), appUpdateID, "0.5.1"); err != nil {
		t.Fatal(err)
	}
	catalog.release = refreshed
	clock.now = clock.now.Add(2 * time.Minute)
	if again, err := c.Prepare(context.Background(), appUpdateID, "0.5.1"); err != nil || again.Phase != PhasePrepared {
		t.Fatalf("redelivered prepare after refresh=%+v err=%v", again, err)
	}
	if fetcher.Calls() != 1 {
		t.Fatalf("refresh caused a second download: %d", fetcher.Calls())
	}
	if _, err := c.Activate(context.Background(), appUpdateID); err != nil {
		t.Fatal(err)
	}
	if err := c.Health(context.Background(), appUpdateID, "0.5.1"); err != nil {
		t.Fatal(err)
	}
	state, err := c.loadState()
	if err != nil || state.Phase != PhaseIdle || state.ReleaseID != first.ReleaseID || state.InstalledUpdateID != appUpdateID {
		t.Fatalf("state=%+v err=%v", state, err)
	}
	clock.now = clock.now.Add(2 * time.Minute)
	if _, err := c.Prepare(context.Background(), otherAppUpdateID, "0.5.1"); !errors.Is(err, ErrAlreadyInstalled) {
		t.Fatalf("refreshed manifest for the installed version err=%v", err)
	}
	if fetcher.Calls() != 1 {
		t.Fatalf("installed version downloaded again: %d", fetcher.Calls())
	}
}

func TestPrepareRejectsUnsafeUpdateIDsAndTargetsBeforeAnyWork(t *testing.T) {
	t.Parallel()
	archive := makeArchive(t, map[string][]byte{"meltora-runner": []byte("r"), "meltora-runner-updater": []byte("u")})
	rel := releaseFor(archive, 4, "0.5.1")
	cases := map[string][2]string{
		"empty id":        {"", "0.5.1"},
		"traversal id":    {"../x", "0.5.1"},
		"dot id":          {"..", "0.5.1"},
		"space id":        {"a b", "0.5.1"},
		"slash id":        {"a/b", "0.5.1"},
		"oversized id":    {strings.Repeat("a", 129), "0.5.1"},
		"empty target":    {appUpdateID, ""},
		"prefixed target": {appUpdateID, "v0.5.1"},
		"prerelease":      {appUpdateID, "0.5.1-rc.1"},
		"leading zero":    {appUpdateID, "0.05.1"},
		"oversized part":  {appUpdateID, "2147483648.0.0"},
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			catalog := &swappableCatalog{release: rel}
			c := newTestCoordinator(t, dir, catalog, fakeArtifacts{body: archive}, &fakeService{}, &fakeClock{now: time.Now()})
			if _, err := c.Prepare(context.Background(), input[0], input[1]); !errors.Is(err, ErrTransactionMismatch) {
				t.Fatalf("err=%v", err)
			}
			if catalog.calls != 0 || readStateBytes(t, c) != nil {
				t.Fatal("invalid input reached the catalog or the state file")
			}
			if _, err := os.Stat(filepath.Join(dir, "versions", "00000000000000000004-0.5.1")); !os.IsNotExist(err) {
				t.Fatalf("slot staged: %v", err)
			}
		})
	}
}

func TestStateRejectsMalformedUpdateIDFields(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	c := newTestCoordinator(t, dir, fakeCatalog{}, fakeArtifacts{}, &fakeService{}, &fakeClock{now: time.Now()})
	digest := strings.Repeat("a", 64)
	failed := durableState{Schema: 1, Phase: PhaseIdle, FailedSequence: 3, FailedDigest: digest, FailedReason: "x", FailedReleaseID: "rel-3"}
	installed := durableState{Schema: 1, Phase: PhaseIdle, Sequence: 3, ReleaseID: "rel-3", PayloadDigest: digest}
	cases := map[string]durableState{
		"failed update id without failure":     {Schema: 1, Phase: PhaseIdle, FailedUpdateID: appUpdateID},
		"unsafe failed update id":              func() durableState { s := failed; s.FailedUpdateID = "../x"; return s }(),
		"installed update id without install":  {Schema: 1, Phase: PhaseIdle, InstalledUpdateID: appUpdateID},
		"unsafe installed update id":           func() durableState { s := installed; s.InstalledUpdateID = "a b"; return s }(),
		"idle with pending release id":         {Schema: 1, Phase: PhaseIdle, PendingReleaseID: "rel-3"},
		"preparing without pending release id": {Schema: 1, Phase: PhasePreparing, UpdateID: appUpdateID, PendingSequence: 3, PendingDigest: digest, PendingVersion: "1.0.0"},
	}
	for name, s := range cases {
		if err := c.validateState(s); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	okFailed := failed
	okFailed.FailedUpdateID = appUpdateID
	okInstalled := installed
	okInstalled.InstalledUpdateID = appUpdateID
	for _, s := range []durableState{okFailed, okInstalled} {
		if err := c.validateState(s); err != nil {
			t.Fatalf("valid state rejected: %v", err)
		}
	}
}
