package doctor

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/example/app-runner/internal/updatecatalog"
	"github.com/example/app-runner/internal/updateipc"
)

var autoUpdateNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

type autoUpdateScenario struct {
	key      *ecdsa.PrivateKey
	manifest updatecatalog.Manifest
	signer   *ecdsa.PrivateKey
	status   int
	hits     atomic.Int32
	server   *httptest.Server
	inspect  updateipc.Response
	ipcErr   error
	enabled  bool
	config   string
	readErr  error
	channel  string
}

func newAutoUpdateScenario(t *testing.T) *autoUpdateScenario {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s := &autoUpdateScenario{key: key, signer: key, status: http.StatusOK, enabled: true, channel: "production"}
	s.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		s.hits.Add(1)
		if s.status != http.StatusOK {
			w.WriteHeader(s.status)
			return
		}
		manifest := s.manifest
		manifest.Artifacts = append([]updatecatalog.Artifact(nil), s.manifest.Artifacts...)
		manifest.Artifacts[0].URL = s.server.URL + "/" + manifest.ReleaseID + "/archive.tgz"
		envelope, signErr := updatecatalog.Sign(manifest, []updatecatalog.Signer{{KeyID: "meltora-update-2026", PrivateKey: s.signer}})
		if signErr != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(envelope)
	}))
	t.Cleanup(s.server.Close)
	sum := sha256.Sum256([]byte("archive"))
	s.manifest = updatecatalog.Manifest{Schema: updatecatalog.SchemaV2, Channel: "production", Sequence: 5, ReleaseID: "release-5", Version: "0.5.0", IssuedAt: autoUpdateNow.Add(-time.Hour), ExpiresAt: autoUpdateNow.Add(45 * time.Hour), MinRunner: "0.4.0", MinUpdater: "0.4.0", Artifacts: []updatecatalog.Artifact{{OS: runtime.GOOS, Arch: runtime.GOARCH, Format: "tar.gz", URL: s.server.URL + "/artifacts/release-5.tar.gz", SHA256: hex.EncodeToString(sum[:]), Size: 7}}}
	s.inspect = updateipc.Response{SchemaVersion: updateipc.SchemaVersion, OK: true, Phase: "idle", Version: "0.5.0", ReleaseID: "release-5", Sequence: 5}
	return s
}

func (s *autoUpdateScenario) configText() string {
	if s.config != "" {
		return s.config
	}
	enabled := "false"
	if s.enabled {
		enabled = "true"
	}
	return "enabled: " + enabled + "\nmanifest_url: " + s.server.URL + "/updates/production/manifest.json\nchannel: production\ntrust_file: /etc/meltora-runner/update-trust.json\nallowed_origins:\n  - " + s.server.URL + "\nexpected_runner_user: meltora-runner\nprepare_timeout: 2m\npreflight_timeout: 1m\nhealth_timeout: 2m\nservice_timeout: 1m\nmax_archive_bytes: 536870912\nmax_file_bytes: 268435456\nretain_versions: 3\n"
}

func (s *autoUpdateScenario) probe() *AutoUpdateProbe {
	return &AutoUpdateProbe{
		ConfigPath:    "/etc/meltora-runner/updater.yaml",
		TrustPath:     "/etc/meltora-runner/update-trust.json",
		BuildChannel:  s.channel,
		RunnerVersion: "0.5.0",
		Now:           func() time.Time { return autoUpdateNow },
		ReadConfig: func(string) ([]byte, error) {
			if s.readErr != nil {
				return nil, s.readErr
			}
			return []byte(s.configText()), nil
		},
		LoadTrust: func(string) (updatecatalog.TrustPolicy, error) {
			return updatecatalog.TrustPolicy{Threshold: 1, Keys: []updatecatalog.TrustedKey{{KeyID: "meltora-update-2026", PublicKey: &s.key.PublicKey, NotBefore: autoUpdateNow.Add(-24 * time.Hour), NotAfter: autoUpdateNow.Add(365 * 24 * time.Hour)}}}, nil
		},
		HTTPClient: s.server.Client(),
		Inspect: func(context.Context) (updateipc.Response, error) {
			return s.inspect, s.ipcErr
		},
	}
}

func (s *autoUpdateScenario) rows(t *testing.T) map[string]Check {
	t.Helper()
	rows := map[string]Check{}
	for _, check := range autoUpdateChecks(context.Background(), s.probe()) {
		if _, duplicate := rows[check.Name]; duplicate {
			t.Fatalf("duplicate row %s", check.Name)
		}
		rows[check.Name] = check
	}
	return rows
}

func expectRow(t *testing.T, rows map[string]Check, name string, status Status, detail string) {
	t.Helper()
	row, ok := rows[name]
	if !ok {
		t.Fatalf("row %s missing from %+v", name, rows)
	}
	if row.Status != status || !strings.Contains(row.Detail, detail) {
		t.Fatalf("%s = %s, want %s containing %q", name, strings.TrimSpace(Format(Report{Checks: []Check{row}})), Format(Report{Checks: []Check{{Name: name, Status: status, Detail: detail}}}), detail)
	}
}

func TestAutoUpdateDoctorReportsAHealthyProductionHost(t *testing.T) {
	s := newAutoUpdateScenario(t)
	rows := s.rows(t)
	expectRow(t, rows, "auto-update", OK, "on (production, "+s.server.URL+")")
	expectRow(t, rows, "update-manifest", OK, "v0.5.0 current, signed by meltora-update-2026, valid until 2026-12-03T09:00:00Z")
	expectRow(t, rows, "updater", OK, "idle, v0.5.0 installed")
	formatted := Format(Report{Checks: []Check{rows["auto-update"]}})
	if !strings.HasPrefix(formatted, "[OK  ] auto-update: on (production, ") {
		t.Fatalf("formatted row %q", formatted)
	}
}

func TestAutoUpdateDoctorReportsANewerRelease(t *testing.T) {
	s := newAutoUpdateScenario(t)
	s.manifest.Sequence, s.manifest.ReleaseID, s.manifest.Version = 6, "release-6", "0.5.1"
	expectRow(t, s.rows(t), "update-manifest", OK, "v0.5.1 available, signed by meltora-update-2026")
}

func TestAutoUpdateDoctorOffOrMissingMakesNoNetworkRequest(t *testing.T) {
	off := newAutoUpdateScenario(t)
	off.enabled = false
	off.ipcErr = errors.New("must not be called")
	rows := off.rows(t)
	expectRow(t, rows, "auto-update", Warn, "off on this host; turn on with: sudo meltora-runner auto-update on")
	if len(rows) != 1 || off.hits.Load() != 0 {
		t.Fatalf("off host rows=%v hits=%d", rows, off.hits.Load())
	}
	missing := newAutoUpdateScenario(t)
	missing.readErr = fs.ErrNotExist
	rows = missing.rows(t)
	expectRow(t, rows, "auto-update", Warn, "not available for this install (no system updater); upgrade by rerunning the installer")
	if len(rows) != 1 || missing.hits.Load() != 0 {
		t.Fatalf("missing install rows=%v hits=%d", rows, missing.hits.Load())
	}
	unreadable := newAutoUpdateScenario(t)
	unreadable.readErr = fs.ErrPermission
	expectRow(t, unreadable.rows(t), "auto-update", Warn, "run doctor as root or meltora-runner")
}

func TestAutoUpdateDoctorFailsAnInvalidConfig(t *testing.T) {
	s := newAutoUpdateScenario(t)
	s.channel = "staging"
	rows := s.rows(t)
	expectRow(t, rows, "auto-update", Fail, "config invalid: ")
	if len(rows) != 1 || s.hits.Load() != 0 {
		t.Fatalf("invalid config rows=%v hits=%d", rows, s.hits.Load())
	}
	garbled := newAutoUpdateScenario(t)
	garbled.config = "enabled: maybe\n"
	expectRow(t, garbled.rows(t), "auto-update", Fail, "config invalid: ")
}

func TestAutoUpdateDoctorWarnsOnAnExpiredOrUnreachableManifest(t *testing.T) {
	expired := newAutoUpdateScenario(t)
	expired.manifest.IssuedAt = autoUpdateNow.Add(-47 * time.Hour)
	expired.manifest.ExpiresAt = autoUpdateNow.Add(-time.Hour)
	expectRow(t, expired.rows(t), "update-manifest", Warn, "expired at 2026-12-01T11:00:00Z; updates pause until the platform re-signs it")

	unreachable := newAutoUpdateScenario(t)
	unreachable.status = http.StatusServiceUnavailable
	expectRow(t, unreachable.rows(t), "update-manifest", Warn, "unreachable: http status 503")

	closed := newAutoUpdateScenario(t)
	closed.server.Close()
	expectRow(t, closed.rows(t), "update-manifest", Warn, "unreachable: ")
}

func TestAutoUpdateDoctorFailsARefusedManifest(t *testing.T) {
	untrusted := newAutoUpdateScenario(t)
	impostor, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	untrusted.signer = impostor
	expectRow(t, untrusted.rows(t), "update-manifest", Fail, "untrusted signature")

	wrongChannel := newAutoUpdateScenario(t)
	wrongChannel.manifest.Channel = "staging"
	expectRow(t, wrongChannel.rows(t), "update-manifest", Fail, "channel")

	downgrade := newAutoUpdateScenario(t)
	downgrade.manifest.Version = "0.4.9"
	expectRow(t, downgrade.rows(t), "update-manifest", Fail, "downgrade")

	replay := newAutoUpdateScenario(t)
	replay.inspect.Sequence = 9
	expectRow(t, replay.rows(t), "update-manifest", Fail, "below the installed sequence 9")

	equivocation := newAutoUpdateScenario(t)
	equivocation.inspect.ReleaseID = "release-other"
	expectRow(t, equivocation.rows(t), "update-manifest", Fail, "sequence 5 names a different release")
}

func TestAutoUpdateDoctorReportsTheUpdaterState(t *testing.T) {
	rolledBack := newAutoUpdateScenario(t)
	rolledBack.inspect.FailedReleaseID = "release-6"
	rolledBack.inspect.FailedVersion = "0.5.1"
	rolledBack.inspect.FailedAt = "2026-12-01T10:00:00Z"
	rolledBack.inspect.FailedReason = "health deadline expired"
	expectRow(t, rolledBack.rows(t), "updater", Warn, "v0.5.1 rolled back at 2026-12-01T10:00:00Z: health deadline expired")

	busy := newAutoUpdateScenario(t)
	busy.inspect.Phase = "awaiting_health"
	expectRow(t, busy.rows(t), "updater", OK, "update in progress (phase awaiting_health)")

	silent := newAutoUpdateScenario(t)
	silent.ipcErr = errors.New("connect updater: connection refused")
	rows := silent.rows(t)
	expectRow(t, rows, "updater", Fail, "not answering")
	expectRow(t, rows, "update-manifest", OK, "v0.5.0 current")

	failing := newAutoUpdateScenario(t)
	failing.inspect = updateipc.Response{SchemaVersion: updateipc.SchemaVersion, OK: false, ErrorCode: "update_failed"}
	expectRow(t, failing.rows(t), "updater", Fail, "update_failed")
}

func TestDoctorRunAppendsTheAutoUpdateRowsInEveryMode(t *testing.T) {
	s := newAutoUpdateScenario(t)
	s.enabled = false
	for _, loaded := range []bool{false, true} {
		report := RunWithDependencies(context.Background(), Options{ConfigurationLoaded: loaded, Provider: "codex", AutoUpdate: s.probe()}, setupDependencies())
		expectRow(t, map[string]Check{"auto-update": findCheck(t, report, "auto-update")}, "auto-update", Warn, "off on this host")
	}
	without := RunWithDependencies(context.Background(), Options{}, setupDependencies())
	for _, check := range without.Checks {
		if check.Name == "auto-update" {
			t.Fatal("auto-update row without a probe")
		}
	}
}
