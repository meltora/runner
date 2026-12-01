package updater

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/example/app-runner/internal/updatecatalog"
)

func TestVerifiedCatalogInspectReportsSignerAndExpiry(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	key := throwawayTrustKey(t)
	manifest := releaseManifestAt(now)
	envelope := signWith(t, manifest, updatecatalog.Signer{KeyID: "release-key", PrivateKey: key})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(envelope) }))
	defer server.Close()
	catalog := &VerifiedCatalog{ManifestURL: server.URL, AllowedOrigins: []string{server.URL}, Trust: singleKeyTrust(now, key, nil), Client: server.Client(), Clock: &fakeClock{now: now}}
	query := CatalogQuery{Channel: "stable", OS: "linux", Arch: "amd64", RunnerVersion: "0.1.0", UpdaterVersion: "0.1.0"}
	inspection, err := catalog.Inspect(context.Background(), query)
	if err != nil {
		t.Fatal(err)
	}
	if inspection.Release.Version != "1.0.0" || inspection.Release.ReleaseID != "release-1" || !inspection.ExpiresAt.Equal(manifest.ExpiresAt) || len(inspection.SignerKeyIDs) != 1 || inspection.SignerKeyIDs[0] != "release-key" {
		t.Fatalf("inspection=%+v", inspection)
	}
	latest, err := catalog.Latest(context.Background(), query)
	if err != nil || latest != inspection.Release {
		t.Fatalf("Latest diverged from Inspect: %+v %v", latest, err)
	}
}

func TestVerifiedCatalogMarksTransportFailuresAsUnreachable(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	key := throwawayTrustKey(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	catalog := &VerifiedCatalog{ManifestURL: server.URL, AllowedOrigins: []string{server.URL}, Trust: singleKeyTrust(now, key, nil), Client: server.Client(), Clock: &fakeClock{now: now}}
	query := CatalogQuery{Channel: "stable", OS: "linux", Arch: "amd64", RunnerVersion: "0.1.0", UpdaterVersion: "0.1.0"}
	if _, err := catalog.Inspect(context.Background(), query); !errors.Is(err, ErrCatalogUnreachable) {
		t.Fatalf("status 503 got %v", err)
	}
	server.Close()
	if _, err := catalog.Inspect(context.Background(), query); !errors.Is(err, ErrCatalogUnreachable) {
		t.Fatalf("closed server got %v", err)
	}
	bad := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) }))
	defer bad.Close()
	catalog = &VerifiedCatalog{ManifestURL: bad.URL, AllowedOrigins: []string{bad.URL}, Trust: singleKeyTrust(now, key, nil), Client: bad.Client(), Clock: &fakeClock{now: now}}
	if _, err := catalog.Inspect(context.Background(), query); err == nil || errors.Is(err, ErrCatalogUnreachable) {
		t.Fatalf("malformed manifest got %v", err)
	}
}
