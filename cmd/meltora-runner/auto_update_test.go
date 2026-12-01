package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/example/app-runner/internal/updateipc"
)

const autoUpdateTestConfig = `enabled: false
manifest_url: https://updates.meltora.dev/updates/production/manifest.json
channel: production
trust_file: /etc/meltora-runner/update-trust.json
allowed_origins:
  - https://updates.meltora.dev
expected_runner_user: meltora-runner
prepare_timeout: 2m
preflight_timeout: 1m
health_timeout: 2m
service_timeout: 1m
max_archive_bytes: 536870912
max_file_bytes: 268435456
retain_versions: 3
`

type fakeAutoUpdateSystem struct {
	calls     [][]string
	activeErr error
	failVerb  string
}

func (f *fakeAutoUpdateSystem) systemctl(_ context.Context, args ...string) error {
	f.calls = append(f.calls, append([]string(nil), args...))
	if len(args) > 0 && args[0] == "is-active" {
		return f.activeErr
	}
	if len(args) > 0 && args[0] == f.failVerb {
		return errors.New("unit failed")
	}
	return nil
}

type autoUpdateFixture struct {
	host   autoUpdateHost
	system *fakeAutoUpdateSystem
	out    *bytes.Buffer
	config string
	trust  string
}

func writeAutoUpdateTrust(t *testing.T, path string, notBefore, notAfter time.Time) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"schema_version": 1, "signature_threshold": 1, "keys": []map[string]any{{"key_id": "meltora-update-2026", "public_key_b64": base64.StdEncoding.EncodeToString(der), "not_before": notBefore, "not_after": notAfter}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o640); err != nil {
		t.Fatal(err)
	}
}

func newAutoUpdateFixture(t *testing.T, config string) *autoUpdateFixture {
	t.Helper()
	dir := t.TempDir()
	f := &autoUpdateFixture{system: &fakeAutoUpdateSystem{activeErr: errors.New("inactive")}, out: &bytes.Buffer{}, config: filepath.Join(dir, "updater.yaml"), trust: filepath.Join(dir, "update-trust.json")}
	if config != "" {
		if err := os.WriteFile(f.config, []byte(config), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	writeAutoUpdateTrust(t, f.trust, now.Add(-time.Hour), now.Add(365*24*time.Hour))
	f.host = autoUpdateHost{
		ConfigPath:   f.config,
		TrustPath:    f.trust,
		BuildChannel: "production",
		Geteuid:      func() int { return 0 },
		Systemctl:    f.system.systemctl,
		Inspect: func(context.Context) (updateipc.Response, error) {
			return updateipc.Response{SchemaVersion: updateipc.SchemaVersion, OK: true, Phase: "idle", Version: "0.5.0"}, nil
		},
		Now:       time.Now,
		Stdout:    f.out,
		RootOwned: func(os.FileInfo) bool { return true },
	}
	return f
}

func (f *autoUpdateFixture) run(args ...string) error {
	return runAutoUpdate(context.Background(), f.host, args)
}

func (f *autoUpdateFixture) configBytes(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(f.config)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func exitMessage(t *testing.T, err error, code int, want string) {
	t.Helper()
	var exit *commandExitError
	if !errors.As(err, &exit) || exit.code != code || !strings.Contains(exit.message, want) {
		t.Fatalf("want exit %d containing %q, got %v", code, want, err)
	}
}

func TestAutoUpdateWithoutTheSystemInstallExplainsHowToGetIt(t *testing.T) {
	for _, command := range []string{"status", "on", "off"} {
		f := newAutoUpdateFixture(t, "")
		exitMessage(t, f.run(command), 1, "automatic updates need the Linux system service install; upgrade by rerunning the installer")
		if len(f.system.calls) != 0 {
			t.Fatalf("%s called systemctl %v", command, f.system.calls)
		}
	}
}

func TestAutoUpdateOnRewritesOnlyTheEnabledValueAndRestartsTheUpdater(t *testing.T) {
	f := newAutoUpdateFixture(t, autoUpdateTestConfig)
	if err := f.run("on"); err != nil {
		t.Fatalf("on: %v", err)
	}
	want := strings.Replace(autoUpdateTestConfig, "enabled: false", "enabled: true", 1)
	if got := f.configBytes(t); got != want {
		t.Fatalf("config after on:\n%s", got)
	}
	info, err := os.Stat(f.config)
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("mode after on: %v %v", info.Mode(), err)
	}
	if len(f.system.calls) != 1 || strings.Join(f.system.calls[0], " ") != "restart meltora-runner-updater.service" {
		t.Fatalf("systemctl calls %v", f.system.calls)
	}
	if !strings.Contains(f.out.String(), "automatic updates turned on (production)") {
		t.Fatalf("output %q", f.out.String())
	}
	entries, _ := os.ReadDir(filepath.Dir(f.config))
	if len(entries) != 2 {
		t.Fatalf("temporary files left behind: %v", entries)
	}
	f.out.Reset()
	if err := f.run("on"); err != nil || !strings.Contains(f.out.String(), "automatic updates are already on") || len(f.system.calls) != 1 {
		t.Fatalf("second on: err=%v out=%q calls=%v", err, f.out.String(), f.system.calls)
	}
}

func TestAutoUpdateOnRefusesAnInvalidResultAndLeavesTheFileAlone(t *testing.T) {
	cases := map[string]func(*autoUpdateFixture){
		"expired trust": func(f *autoUpdateFixture) {
			now := time.Now().UTC()
			writeAutoUpdateTrust(t, f.trust, now.Add(-48*time.Hour), now.Add(-time.Hour))
		},
		"empty trust": func(f *autoUpdateFixture) {
			if err := os.WriteFile(f.trust, []byte(`{"schema_version":1,"signature_threshold":1,"keys":[]}`), 0o640); err != nil {
				t.Fatal(err)
			}
		},
		"channel mismatch": func(f *autoUpdateFixture) { f.host.BuildChannel = "staging" },
		"source build":     func(f *autoUpdateFixture) { f.host.BuildChannel = "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			f := newAutoUpdateFixture(t, autoUpdateTestConfig)
			mutate(f)
			exitMessage(t, f.run("on"), 1, "")
			if f.configBytes(t) != autoUpdateTestConfig || len(f.system.calls) != 0 {
				t.Fatalf("refused on changed state: calls=%v", f.system.calls)
			}
		})
	}
	f := newAutoUpdateFixture(t, strings.Replace(autoUpdateTestConfig, "https://updates.meltora.dev\n", "https://updates.example.com\n", 1))
	exitMessage(t, f.run("on"), 1, "placeholder")
}

func TestAutoUpdateOnRefusesAConfigThatIsNotRootOwned(t *testing.T) {
	f := newAutoUpdateFixture(t, autoUpdateTestConfig)
	f.host.RootOwned = func(os.FileInfo) bool { return false }
	exitMessage(t, f.run("on"), 1, "root")
	if f.configBytes(t) != autoUpdateTestConfig || len(f.system.calls) != 0 {
		t.Fatalf("non-root-owned config changed state: calls=%v", f.system.calls)
	}
}

func TestSystemAutoUpdateHostRequiresRootOwnership(t *testing.T) {
	if systemAutoUpdateHost().RootOwned == nil {
		t.Fatal("system host has no root ownership check")
	}
}

func TestAutoUpdateOnAndOffNeedRoot(t *testing.T) {
	for _, command := range []string{"on", "off"} {
		config := autoUpdateTestConfig
		if command == "off" {
			config = strings.Replace(config, "enabled: false", "enabled: true", 1)
		}
		f := newAutoUpdateFixture(t, config)
		f.host.Geteuid = func() int { return 1000 }
		exitMessage(t, f.run(command), 1, "run with sudo")
		if f.configBytes(t) != config || len(f.system.calls) != 0 {
			t.Fatalf("%s without root changed state: calls=%v", command, f.system.calls)
		}
	}
}

func TestAutoUpdateOffStopsTheUpdaterUnlessAnUpdateIsInProgress(t *testing.T) {
	enabled := strings.Replace(autoUpdateTestConfig, "enabled: false", "enabled: true", 1)
	busy := newAutoUpdateFixture(t, enabled)
	busy.host.Inspect = func(context.Context) (updateipc.Response, error) {
		return updateipc.Response{SchemaVersion: updateipc.SchemaVersion, OK: true, Phase: "awaiting_health"}, nil
	}
	exitMessage(t, busy.run("off"), 1, "an update is in progress (phase awaiting_health); try again when it finishes")
	if busy.configBytes(t) != enabled || len(busy.system.calls) != 0 {
		t.Fatalf("busy off changed state: %v", busy.system.calls)
	}

	silent := newAutoUpdateFixture(t, enabled)
	silent.host.Inspect = func(context.Context) (updateipc.Response, error) { return updateipc.Response{}, errors.New("timeout") }
	silent.system.activeErr = nil
	exitMessage(t, silent.run("off"), 1, "try again when it finishes")
	if silent.configBytes(t) != enabled {
		t.Fatal("off changed the file while a running updater did not answer")
	}

	stopped := newAutoUpdateFixture(t, enabled)
	stopped.host.Inspect = func(context.Context) (updateipc.Response, error) { return updateipc.Response{}, errors.New("refused") }
	if err := stopped.run("off"); err != nil {
		t.Fatalf("off with a stopped updater: %v", err)
	}
	if stopped.configBytes(t) != autoUpdateTestConfig {
		t.Fatalf("config after off:\n%s", stopped.configBytes(t))
	}

	f := newAutoUpdateFixture(t, enabled)
	if err := f.run("off"); err != nil {
		t.Fatalf("off: %v", err)
	}
	if f.configBytes(t) != autoUpdateTestConfig {
		t.Fatalf("config after off:\n%s", f.configBytes(t))
	}
	if len(f.system.calls) != 1 || strings.Join(f.system.calls[0], " ") != "stop meltora-runner-updater.service" {
		t.Fatalf("systemctl calls %v", f.system.calls)
	}
	if !strings.Contains(f.out.String(), "turn on again with: sudo meltora-runner auto-update on") {
		t.Fatalf("output %q", f.out.String())
	}
	f.out.Reset()
	if err := f.run("off"); err != nil || !strings.Contains(f.out.String(), "automatic updates are already off") || len(f.system.calls) != 1 {
		t.Fatalf("second off: err=%v out=%q calls=%v", err, f.out.String(), f.system.calls)
	}
}

func TestAutoUpdateReportsAFailedServiceCommandAfterTheSwitch(t *testing.T) {
	f := newAutoUpdateFixture(t, autoUpdateTestConfig)
	f.system.failVerb = "restart"
	exitMessage(t, f.run("on"), 1, "restart the updater")
}

func TestAutoUpdateStatusShowsTheHostAndUpdaterState(t *testing.T) {
	enabled := strings.Replace(autoUpdateTestConfig, "enabled: false", "enabled: true", 1)
	f := newAutoUpdateFixture(t, enabled)
	f.host.Geteuid = func() int { return 1000 }
	f.host.Inspect = func(context.Context) (updateipc.Response, error) {
		return updateipc.Response{SchemaVersion: updateipc.SchemaVersion, OK: true, Phase: "idle", Version: "0.5.0", FailedReleaseID: "rel-1", FailedVersion: "0.5.1", FailedAt: "2026-12-01T10:00:00Z", FailedReason: "health deadline expired"}, nil
	}
	if err := f.run("status"); err != nil {
		t.Fatalf("status: %v", err)
	}
	for _, line := range []string{
		"automatic updates: on\n",
		"channel: production\n",
		"manifest: https://updates.meltora.dev/updates/production/manifest.json\n",
		"updater: idle, installed version 0.5.0\n",
		"last failed release: v0.5.1 (rel-1) at 2026-12-01T10:00:00Z: health deadline expired\n",
	} {
		if !strings.Contains(f.out.String(), line) {
			t.Fatalf("status output %q lacks %q", f.out.String(), line)
		}
	}
	if len(f.system.calls) != 0 {
		t.Fatalf("status called systemctl %v", f.system.calls)
	}

	silent := newAutoUpdateFixture(t, enabled)
	silent.host.Inspect = func(context.Context) (updateipc.Response, error) { return updateipc.Response{}, errors.New("refused") }
	if err := silent.run("status"); err != nil || !strings.Contains(silent.out.String(), "updater: not answering") {
		t.Fatalf("status with a silent updater: err=%v out=%q", err, silent.out.String())
	}

	off := newAutoUpdateFixture(t, autoUpdateTestConfig)
	off.host.Inspect = func(context.Context) (updateipc.Response, error) {
		t.Fatal("status contacted the updater while updates are off")
		return updateipc.Response{}, nil
	}
	if err := off.run("status"); err != nil || !strings.HasPrefix(off.out.String(), "automatic updates: off\n") {
		t.Fatalf("status off: err=%v out=%q", err, off.out.String())
	}
}

func TestAutoUpdateStatusExplainsSudoWhenTheFileIsUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read any file")
	}
	f := newAutoUpdateFixture(t, autoUpdateTestConfig)
	if err := os.Chmod(f.config, 0); err != nil {
		t.Fatal(err)
	}
	f.host.Geteuid = func() int { return 1000 }
	exitMessage(t, f.run("status"), 1, "run with sudo")
}

func TestAutoUpdateRejectsUnknownUsage(t *testing.T) {
	f := newAutoUpdateFixture(t, autoUpdateTestConfig)
	for _, args := range [][]string{{}, {"enable"}, {"on", "now"}} {
		exitMessage(t, f.run(args...), 2, "usage: meltora-runner auto-update status|on|off")
	}
}

func TestHelpListsAutoUpdate(t *testing.T) {
	var out bytes.Buffer
	writeUsage(&out)
	if !strings.Contains(out.String(), "auto-update status|on|off") {
		t.Fatalf("usage lacks auto-update:\n%s", out.String())
	}
}
