package updater

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/example/app-runner/internal/updatecatalog"
)

const refusalArtifactPath = "/release-6/archive.tgz"

type refusalCase struct {
	name         string
	manifest     func(m *updatecatalog.Manifest, artifactOrigin, otherOrigin string)
	trust        func(now time.Time, primary, secondary *ecdsa.PrivateKey) updatecatalog.TrustPolicy
	envelope     func(t *testing.T, m updatecatalog.Manifest, primary, secondary, impostor *ecdsa.PrivateKey) []byte
	archive      func(t *testing.T, signed []byte) []byte
	files        map[string][]byte
	observed     func(m updatecatalog.Manifest) durableState
	manifestFrom string
	redirect     bool
	target       string
	want         error
	wantText     string
}

func trustedKeyFor(key *ecdsa.PrivateKey, id string, notBefore, notAfter time.Time) updatecatalog.TrustedKey {
	return updatecatalog.TrustedKey{KeyID: id, PublicKey: &key.PublicKey, NotBefore: notBefore, NotAfter: notAfter}
}

func singleKeyTrust(now time.Time, primary, _ *ecdsa.PrivateKey) updatecatalog.TrustPolicy {
	return updatecatalog.TrustPolicy{Threshold: 1, Keys: []updatecatalog.TrustedKey{trustedKeyFor(primary, "release-key", now.Add(-time.Hour), now.Add(24*time.Hour))}}
}

func signWith(t *testing.T, m updatecatalog.Manifest, signers ...updatecatalog.Signer) []byte {
	t.Helper()
	raw, err := updatecatalog.Sign(m, signers)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func primarySigned(t *testing.T, m updatecatalog.Manifest, primary, _, _ *ecdsa.PrivateKey) []byte {
	return signWith(t, m, updatecatalog.Signer{KeyID: "release-key", PrivateKey: primary})
}

func refusalCases() []refusalCase {
	return []refusalCase{
		{name: "unsigned envelope", envelope: func(t *testing.T, m updatecatalog.Manifest, _, _, _ *ecdsa.PrivateKey) []byte {
			payload, err := updatecatalog.CanonicalPayload(m)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(map[string]any{"payload": base64.StdEncoding.EncodeToString(payload), "signatures": []any{}})
			return raw
		}, want: updatecatalog.ErrMalformed, wantText: "signatures are required"},
		{name: "untrusted key", envelope: func(t *testing.T, m updatecatalog.Manifest, _, _, impostor *ecdsa.PrivateKey) []byte {
			return signWith(t, m, updatecatalog.Signer{KeyID: "impostor-key", PrivateKey: impostor})
		}, want: updatecatalog.ErrInsufficientSignatures},
		{name: "foreign key under a trusted id", envelope: func(t *testing.T, m updatecatalog.Manifest, _, _, impostor *ecdsa.PrivateKey) []byte {
			return signWith(t, m, updatecatalog.Signer{KeyID: "release-key", PrivateKey: impostor})
		}, want: updatecatalog.ErrInsufficientSignatures},
		{name: "threshold two with one key", trust: func(now time.Time, primary, secondary *ecdsa.PrivateKey) updatecatalog.TrustPolicy {
			return updatecatalog.TrustPolicy{Threshold: 2, Keys: []updatecatalog.TrustedKey{trustedKeyFor(primary, "release-key", now.Add(-time.Hour), now.Add(24*time.Hour)), trustedKeyFor(secondary, "second-key", now.Add(-time.Hour), now.Add(24*time.Hour))}}
		}, want: updatecatalog.ErrInsufficientSignatures},
		{name: "expired manifest", manifest: func(m *updatecatalog.Manifest, _, _ string) {
			m.IssuedAt = m.IssuedAt.Add(-3 * time.Hour)
			m.ExpiresAt = m.IssuedAt.Add(time.Hour)
		}, want: updatecatalog.ErrInvalidManifest, wantText: "expired"},
		{name: "lifetime over 48 hours", manifest: func(m *updatecatalog.Manifest, _, _ string) {
			m.ExpiresAt = m.IssuedAt.Add(49 * time.Hour)
		}, want: updatecatalog.ErrInvalidManifest, wantText: "lifetime"},
		{name: "issued in the future beyond skew", manifest: func(m *updatecatalog.Manifest, _, _ string) {
			m.IssuedAt = m.IssuedAt.Add(11 * time.Minute)
			m.ExpiresAt = m.IssuedAt.Add(time.Hour)
		}, want: updatecatalog.ErrInvalidManifest, wantText: "future"},
		{name: "key outside its validity window", trust: func(now time.Time, primary, _ *ecdsa.PrivateKey) updatecatalog.TrustPolicy {
			return updatecatalog.TrustPolicy{Threshold: 1, Keys: []updatecatalog.TrustedKey{trustedKeyFor(primary, "release-key", now.Add(time.Hour), now.Add(24*time.Hour))}}
		}, want: updatecatalog.ErrInsufficientSignatures},
		{name: "revoked key", trust: func(now time.Time, primary, _ *ecdsa.PrivateKey) updatecatalog.TrustPolicy {
			key := trustedKeyFor(primary, "release-key", now.Add(-time.Hour), now.Add(24*time.Hour))
			revoked := now.Add(-2 * time.Minute)
			key.RevokedAt = &revoked
			return updatecatalog.TrustPolicy{Threshold: 1, Keys: []updatecatalog.TrustedKey{key}}
		}, want: updatecatalog.ErrInsufficientSignatures},
		{name: "wrong channel", manifest: func(m *updatecatalog.Manifest, _, _ string) { m.Channel = "beta" }, want: updatecatalog.ErrVersionGate, wantText: "channel"},
		{name: "older than the running version", manifest: func(m *updatecatalog.Manifest, _, _ string) {
			m.Version = "0.0.9"
			m.MinRunner = "0.0.1"
		}, want: updatecatalog.ErrVersionGate, wantText: "downgrade"},
		{name: "sequence lower than observed", manifest: func(m *updatecatalog.Manifest, _, _ string) { m.Sequence = 4 }, observed: observedAt(5, "release-5"), want: updatecatalog.ErrReplay},
		{name: "same sequence with a different payload", manifest: func(m *updatecatalog.Manifest, _, _ string) { m.Sequence = 5 }, observed: observedAt(5, "release-5"), want: updatecatalog.ErrEquivocation},
		{name: "manifest origin not allowed", manifestFrom: "https://manifests.attacker.invalid", wantText: "manifest URL"},
		{name: "artifact origin not allowed", manifest: func(m *updatecatalog.Manifest, _, _ string) {
			m.Artifacts[0].URL = "https://artifacts.attacker.invalid" + refusalArtifactPath
		}, wantText: "origin"},
		{name: "artifact redirect to another origin", redirect: true, wantText: "origin"},
		{name: "artifact size mismatch", archive: func(_ *testing.T, signed []byte) []byte { return append(append([]byte(nil), signed...), 0) }, wantText: "length mismatch"},
		{name: "artifact digest mismatch", archive: func(_ *testing.T, signed []byte) []byte {
			tampered := append([]byte(nil), signed...)
			tampered[len(tampered)-1] ^= 0xff
			return tampered
		}, wantText: "digest mismatch"},
		{name: "archive with legacy binary names", files: map[string][]byte{"our-runner": []byte("x"), "our-runner-updater": []byte("y")}, wantText: "archive must contain exactly meltora-runner and meltora-runner-updater"},
		{name: "archive with an extra file", files: map[string][]byte{"meltora-runner": []byte("x"), "meltora-runner-updater": []byte("y"), "extra": []byte("z")}, wantText: "archive must contain exactly meltora-runner and meltora-runner-updater"},
		{name: "archive missing the updater", files: map[string][]byte{"meltora-runner": []byte("x")}, wantText: "archive must contain exactly meltora-runner and meltora-runner-updater"},
	}
}

func observedAt(sequence uint64, releaseID string) func(updatecatalog.Manifest) durableState {
	return func(updatecatalog.Manifest) durableState {
		sum := sha256.Sum256([]byte(releaseID))
		return durableState{Schema: 1, Phase: PhaseIdle, ObservedSequence: sequence, ObservedReleaseID: releaseID, ObservedDigest: hex.EncodeToString(sum[:])}
	}
}

func TestEverySupplyChainRefusalLeavesTheInstallationUntouched(t *testing.T) {
	t.Parallel()
	t.Run("genuine control", func(t *testing.T) {
		t.Parallel()
		runRefusalCase(t, refusalCase{}, true)
	})
	for _, tc := range refusalCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runRefusalCase(t, tc, false)
		})
	}
}

func runRefusalCase(t *testing.T, tc refusalCase, expectSuccess bool) {
	t.Helper()
	now := time.Unix(1_800_000_000, 0).UTC()
	primary, secondary, impostor := throwawayTrustKey(t), throwawayTrustKey(t), throwawayTrustKey(t)
	files := map[string][]byte{"meltora-runner": []byte("runner"), "meltora-runner-updater": []byte("updater")}
	if tc.files != nil {
		files = tc.files
	}
	signedArchive := makeArchive(t, files)
	served := signedArchive
	if tc.archive != nil {
		served = tc.archive(t, signedArchive)
	}
	var otherHits atomic.Int32
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		otherHits.Add(1)
		_, _ = w.Write(served)
	}))
	defer other.Close()
	var envelope []byte
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/manifest":
			_, _ = w.Write(envelope)
		case r.URL.Path == refusalArtifactPath && tc.redirect:
			http.Redirect(w, r, other.URL+refusalArtifactPath, http.StatusFound)
		case r.URL.Path == refusalArtifactPath:
			_, _ = w.Write(served)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	sum := sha256.Sum256(signedArchive)
	manifest := updatecatalog.Manifest{Schema: updatecatalog.SchemaV2, Channel: "stable", Sequence: 6, ReleaseID: "release-6", Version: "1.0.0", IssuedAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour), MinRunner: "0.1.0", MinUpdater: "0.1.0", Artifacts: []updatecatalog.Artifact{{OS: "linux", Arch: "amd64", Format: "tar.gz", URL: server.URL + refusalArtifactPath, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(signedArchive))}}}
	if tc.manifest != nil {
		tc.manifest(&manifest, server.URL, other.URL)
	}
	sign := primarySigned
	if tc.envelope != nil {
		sign = tc.envelope
	}
	envelope = sign(t, manifest, primary, secondary, impostor)
	trustFor := singleKeyTrust
	if tc.trust != nil {
		trustFor = tc.trust
	}
	allowed := []string{server.URL}
	manifestURL := server.URL + "/manifest"
	if tc.manifestFrom != "" {
		allowed = []string{tc.manifestFrom}
	}

	dir := t.TempDir()
	clock := &fakeClock{now: now}
	service := &fakeService{}
	catalog := &VerifiedCatalog{ManifestURL: manifestURL, AllowedOrigins: allowed, Trust: trustFor(now, primary, secondary), Client: server.Client(), Clock: clock}
	fetcher := &HTTPArtifactFetcher{AllowedOrigins: []string{server.URL}, Client: server.Client(), MaxSize: 1 << 20}
	c := newTestCoordinator(t, dir, catalog, fetcher, service, clock)
	if tc.observed != nil {
		if err := c.saveState(tc.observed(manifest)); err != nil {
			t.Fatal(err)
		}
	}
	currentBefore := mustReadlink(t, filepath.Join(dir, "current"))
	updaterBefore := mustReadlink(t, filepath.Join(dir, "updater-current"))
	slotsBefore := slotNames(t, filepath.Join(dir, "versions"))

	target := tc.target
	if target == "" {
		target = manifest.Version
	}
	_, err := c.Prepare(context.Background(), appUpdateID, target)
	if expectSuccess {
		if err != nil {
			t.Fatalf("genuine release refused: %v", err)
		}
		return
	}
	if err == nil {
		t.Fatal("refusal case accepted")
	}
	if tc.want != nil && !errors.Is(err, tc.want) {
		t.Fatalf("err=%v want %v", err, tc.want)
	}
	if tc.wantText != "" && !strings.Contains(err.Error(), tc.wantText) {
		t.Fatalf("err=%v want text %q", err, tc.wantText)
	}
	if got, want := errorCode(err), refusalErrorCodes[tc.name]; got != want {
		t.Fatalf("errorCode(%v)=%q want %q", err, got, want)
	}
	if got := mustReadlink(t, filepath.Join(dir, "current")); got != currentBefore {
		t.Fatalf("current changed to %q", got)
	}
	if got := mustReadlink(t, filepath.Join(dir, "updater-current")); got != updaterBefore {
		t.Fatalf("updater-current changed to %q", got)
	}
	if calls := service.Calls(); len(calls) != 0 {
		t.Fatalf("running service touched: %v", calls)
	}
	if got := slotNames(t, filepath.Join(dir, "versions")); strings.Join(got, ",") != strings.Join(slotsBefore, ",") {
		t.Fatalf("version slots changed from %v to %v", slotsBefore, got)
	}
	if otherHits.Load() != 0 {
		t.Fatalf("other origin contacted %d times", otherHits.Load())
	}
	state, err := c.loadState()
	if err != nil || state.Phase != PhaseIdle || state.UpdateID != "" {
		t.Fatalf("state=%+v err=%v", state, err)
	}
}

func slotNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}
