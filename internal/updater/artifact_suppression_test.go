package updater

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type countingArtifacts struct {
	mu    sync.Mutex
	inner fakeArtifacts
	calls int
}

func (c *countingArtifacts) Download(ctx context.Context, url string, size int64, digest string, dst io.Writer) error {
	c.mu.Lock()
	c.calls++
	c.mu.Unlock()
	return c.inner.Download(ctx, url, size, digest, dst)
}

func (c *countingArtifacts) Calls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
}

func rollBackRelease(t *testing.T, c *Coordinator, clock *fakeClock, rel Release) {
	t.Helper()
	if _, err := c.Prepare(context.Background(), rel.ReleaseID, rel.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Activate(context.Background(), rel.ReleaseID); err != nil {
		t.Fatal(err)
	}
	clock.now = clock.now.Add(2 * time.Minute)
	if err := c.Recover(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestRolledBackArtifactIsSuppressedUnderAnySequenceUntilAnotherArtifactInstalls(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	archiveA := makeArchive(t, map[string][]byte{"meltora-runner": []byte("a"), "meltora-runner-updater": []byte("a")})
	relA := releaseFor(archiveA, 10, "10.0.0")
	clock := &fakeClock{now: time.Unix(1_800_000_000, 0)}
	service := &fakeService{}
	c := newTestCoordinator(t, dir, fakeCatalog{release: relA}, fakeArtifacts{body: archiveA}, service, clock)
	currentBefore := mustReadlink(t, filepath.Join(dir, "current"))
	updaterBefore := mustReadlink(t, filepath.Join(dir, "updater-current"))
	rollBackRelease(t, c, clock, relA)

	state, err := c.loadState()
	if err != nil {
		t.Fatal(err)
	}
	if state.FailedArtifactDigest != relA.SHA256 {
		t.Fatalf("failed artifact digest=%q want %q", state.FailedArtifactDigest, relA.SHA256)
	}

	refreshed := releaseFor(archiveA, 11, "11.0.0")
	if refreshed.SHA256 != relA.SHA256 || refreshed.ReleaseID == relA.ReleaseID || refreshed.PayloadDigest == relA.PayloadDigest {
		t.Fatalf("fixture must reuse the archive under a new release: %+v", refreshed)
	}
	fetcher := &countingArtifacts{inner: fakeArtifacts{body: archiveA}}
	c.catalog = fakeCatalog{release: refreshed}
	c.artifacts = fetcher
	clock.now = clock.now.Add(2 * time.Hour)
	callsBefore := len(service.Calls())
	if _, err := c.Prepare(context.Background(), refreshed.ReleaseID, refreshed.Version); !errors.Is(err, ErrSuppressed) {
		t.Fatalf("refreshed manifest for the rolled back archive err=%v", err)
	}
	if fetcher.Calls() != 0 {
		t.Fatalf("suppressed artifact was downloaded %d times", fetcher.Calls())
	}
	if got := mustReadlink(t, filepath.Join(dir, "current")); got != currentBefore {
		t.Fatalf("current changed to %q", got)
	}
	if got := mustReadlink(t, filepath.Join(dir, "updater-current")); got != updaterBefore {
		t.Fatalf("updater-current changed to %q", got)
	}
	if got := len(service.Calls()); got != callsBefore {
		t.Fatalf("service touched: %v", service.Calls())
	}
	if _, err := os.Stat(filepath.Join(dir, "versions", "00000000000000000011-11.0.0")); !os.IsNotExist(err) {
		t.Fatalf("suppressed release staged: %v", err)
	}

	archiveB := makeArchive(t, map[string][]byte{"meltora-runner": []byte("b"), "meltora-runner-updater": []byte("b")})
	relB := releaseFor(archiveB, 12, "12.0.0")
	fetcherB := &countingArtifacts{inner: fakeArtifacts{body: archiveB}}
	c.catalog = fakeCatalog{release: relB}
	c.artifacts = fetcherB
	clock.now = clock.now.Add(2 * time.Hour)
	if _, err := c.Prepare(context.Background(), relB.ReleaseID, relB.Version); err != nil {
		t.Fatalf("new archive refused: %v", err)
	}
	if fetcherB.Calls() != 1 {
		t.Fatalf("new archive downloads=%d", fetcherB.Calls())
	}
	state, err = c.loadState()
	if err != nil || state.FailedArtifactDigest != relA.SHA256 {
		t.Fatalf("suppression cleared before install: %+v err=%v", state, err)
	}
	if _, err := c.Activate(context.Background(), relB.ReleaseID); err != nil {
		t.Fatal(err)
	}
	if err := c.Health(context.Background(), relB.ReleaseID, relB.Version); err != nil {
		t.Fatal(err)
	}
	state, err = c.loadState()
	if err != nil {
		t.Fatal(err)
	}
	if state.FailedArtifactDigest != "" || state.FailedReleaseID != "" || state.FailedVersion != "" || !state.FailedAt.IsZero() {
		t.Fatalf("suppression not cleared after install: %+v", state)
	}
}

func TestRollbackRecordsFailedVersionTimeAndReasonInStatus(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	archive := makeArchive(t, map[string][]byte{"meltora-runner": []byte("r"), "meltora-runner-updater": []byte("u")})
	rel := releaseFor(archive, 5, "0.5.1")
	clock := &fakeClock{now: time.Unix(1_800_000_000, 0).UTC()}
	c := newTestCoordinator(t, dir, fakeCatalog{release: rel}, fakeArtifacts{body: archive}, &fakeService{}, clock)
	rollBackRelease(t, c, clock, rel)
	rolledBackAt := clock.now

	status, err := c.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.FailedReleaseID != rel.ReleaseID || status.FailedVersion != "0.5.1" || !status.FailedAt.Equal(rolledBackAt) || status.FailedReason != "health deadline expired" {
		t.Fatalf("status=%+v", status)
	}

	reloaded := newTestCoordinator(t, dir, fakeCatalog{release: rel}, fakeArtifacts{body: archive}, &fakeService{}, clock)
	again, err := reloaded.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if again.FailedVersion != status.FailedVersion || !again.FailedAt.Equal(status.FailedAt) || again.FailedReason != status.FailedReason {
		t.Fatalf("failure details not durable: %+v", again)
	}
}

func TestStateWithoutArtifactSuppressionFieldsStillLoads(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	c := newTestCoordinator(t, dir, fakeCatalog{}, fakeArtifacts{}, &fakeService{}, &fakeClock{now: time.Now()})
	digest := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	legacy := `{"schema":1,"phase":"idle","failed_sequence":3,"failed_digest":"` + digest + `","failed_reason":"health deadline expired","failed_release_id":"rel-3"}`
	if err := os.MkdirAll(c.cfg.StateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.statePath(), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := c.loadState()
	if err != nil {
		t.Fatalf("legacy state rejected: %v", err)
	}
	if state.FailedArtifactDigest != "" || state.FailedVersion != "" || !state.FailedAt.IsZero() || state.FailedReleaseID != "rel-3" {
		t.Fatalf("legacy state=%+v", state)
	}
	status, err := c.Status(context.Background())
	if err != nil || status.FailedReleaseID != "rel-3" || status.FailedReason != "health deadline expired" || status.FailedVersion != "" {
		t.Fatalf("legacy status=%+v err=%v", status, err)
	}
}

func TestStateRejectsMalformedArtifactSuppressionFields(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	c := newTestCoordinator(t, dir, fakeCatalog{}, fakeArtifacts{}, &fakeService{}, &fakeClock{now: time.Now()})
	digest := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	failed := durableState{Schema: 1, Phase: PhaseIdle, FailedSequence: 3, FailedDigest: digest, FailedReason: "x", FailedReleaseID: "rel-3"}
	cases := map[string]durableState{
		"bad artifact digest":        func() durableState { s := failed; s.FailedArtifactDigest = "NOTHEX"; return s }(),
		"artifact without failure":   {Schema: 1, Phase: PhaseIdle, FailedArtifactDigest: digest},
		"version without failure":    {Schema: 1, Phase: PhaseIdle, FailedVersion: "1.0.0"},
		"time without failure":       {Schema: 1, Phase: PhaseIdle, FailedAt: time.Now()},
		"unsafe failed version":      func() durableState { s := failed; s.FailedVersion = "../x"; return s }(),
		"idle with pending artifact": {Schema: 1, Phase: PhaseIdle, PendingArtifactDigest: digest},
		"bad pending artifact":       {Schema: 1, Phase: PhaseIdle, PendingArtifactDigest: "zz"},
	}
	for name, s := range cases {
		if err := c.validateState(s); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	ok := failed
	ok.FailedArtifactDigest = digest
	ok.FailedVersion = "1.0.0"
	ok.FailedAt = time.Now()
	if err := c.validateState(ok); err != nil {
		t.Fatalf("complete failure rejected: %v", err)
	}
}
