package daemon

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/assistantbrowser"
	"github.com/example/app-runner/internal/config"
	"github.com/example/app-runner/internal/remoteconfig"
)

func useReadyAssistantBrowser(d *Daemon, sessions assistantBrowserSessions) {
	d.assistantBrowser = sessions
	d.assistantBrowserReady.Store(true)
}

func TestAssistantBrowserIsAdvertisedOnlyAfterASuccessfulProbe(t *testing.T) {
	cases := []struct {
		name     string
		sessions assistantBrowserSessions
		probe    error
		want     int
	}{
		{name: "disabled", probe: nil},
		{name: "probe fails", sessions: &fakeBrowserSessions{}, probe: &assistantbrowser.ProbeError{Step: assistantbrowser.ProbeStepVersion}},
		{name: "probe succeeds", sessions: &fakeBrowserSessions{}, want: 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, events, logs := reloadTestDaemon(t)
			d.cfg.AssistantBrowser = config.AssistantBrowserConfig{Enabled: tc.sessions != nil, ChromiumPath: "/opt/secret-dir/chrome", MaxSessions: 3}
			d.assistantBrowser = tc.sessions
			var probes atomic.Int32
			d.assistantBrowserProbe = func(context.Context) error {
				probes.Add(1)
				return tc.probe
			}
			d.refreshAssistantBrowserReadiness(context.Background())
			if err := d.publishCapability(context.Background()); err != nil {
				t.Fatal(err)
			}
			manifest := publishedManifests(t, events)[0]
			if manifest.AssistantBrowserMaxSessions != tc.want {
				t.Fatalf("manifest max sessions %d want %d", manifest.AssistantBrowserMaxSessions, tc.want)
			}
			if tc.want == 0 && (manifest.AssistantBrowserTransportVersion != 0 || manifest.AssistantBrowserEngines != nil) {
				t.Fatalf("advertised %+v", manifest)
			}
			if tc.sessions == nil && probes.Load() != 0 {
				t.Fatal("a disabled browser was probed")
			}
			if strings.Contains(logs.String(), "secret-dir") {
				t.Fatal("logs carry the chromium path")
			}
			if tc.probe != nil && !strings.Contains(logs.String(), assistantbrowser.ProbeStepVersion) {
				t.Fatalf("logs do not name the failing step: %s", logs.String())
			}
		})
	}
}

func TestAssistantBrowserOpenIsRefusedWhileTheProbeFails(t *testing.T) {
	d, _ := browserDaemon(t)
	fake := &fakeBrowserSessions{}
	d.assistantBrowser = fake
	d.assistantBrowserProbe = func(context.Context) error { return errors.New("launch") }
	d.refreshAssistantBrowserReadiness(context.Background())
	if r := sendBrowserCommand(t, d, "open-1", "command--assistant-browser-session-open.json", nil); !r.rejectedFor(v1.CommandAckReasonUnsupportedCommand) {
		t.Fatalf("open receipt=%+v", r)
	}
	if r := sendBrowserCommand(t, d, "close-1", "command--assistant-browser-session-close.json", nil); !r.accepted() {
		t.Fatalf("close receipt=%+v", r)
	}
	if len(fake.opens) != 0 {
		t.Fatalf("opens=%v", fake.opens)
	}
}

func TestReloadProbesTheAssistantBrowserAgainBeforePublishing(t *testing.T) {
	d, events, _ := reloadTestDaemon(t)
	d.cfg.AssistantBrowser = config.AssistantBrowserConfig{Enabled: true, ChromiumPath: "/usr/bin/chromium", MaxSessions: 2}
	d.assistantBrowser = &fakeBrowserSessions{}
	failing := atomic.Bool{}
	var probes atomic.Int32
	d.assistantBrowserProbe = func(context.Context) error {
		probes.Add(1)
		if failing.Load() {
			return errors.New("sandbox")
		}
		return nil
	}
	d.refreshAssistantBrowserReadiness(context.Background())
	failing.Store(true)
	reloader := &fakeConfigurationReloader{reloads: []remoteconfig.Reload{hotReload(d.cfg, strings.Repeat("e", 64), nil)}, errs: []error{nil}}
	d.configurationReloader = reloader
	if !d.reloadConfiguration(context.Background()) {
		t.Fatal("reload reported a failure")
	}
	if probes.Load() != 2 {
		t.Fatalf("probes=%d", probes.Load())
	}
	manifests := publishedManifests(t, events)
	if len(manifests) != 1 || manifests[0].AssistantBrowserMaxSessions != 0 {
		t.Fatalf("manifests=%+v", manifests)
	}
	failing.Store(false)
	reloader.reloads = []remoteconfig.Reload{hotReload(d.cfg, strings.Repeat("f", 64), nil)}
	if !d.reloadConfiguration(context.Background()) {
		t.Fatal("second reload reported a failure")
	}
	manifests = publishedManifests(t, events)
	if len(manifests) != 2 || manifests[1].AssistantBrowserMaxSessions != 2 {
		t.Fatalf("manifests=%+v", manifests)
	}
}

func TestProductionAssistantBrowserConfigComesOnlyFromHostLocalKeys(t *testing.T) {
	stateDir, tempRoot := t.TempDir(), t.TempDir()
	cfg := config.Config{StateDir: stateDir, AssistantBrowser: config.AssistantBrowserConfig{Enabled: true, ChromiumPath: "/usr/bin/chromium", MaxSessions: 3}}
	mc := assistantBrowserManagerConfig(cfg, tempRoot, nil, func(any) {})
	if mc.ChromiumPath != "/usr/bin/chromium" || mc.MaxSessions != 3 || mc.ProfileRoot != filepath.Join(stateDir, assistantbrowser.ProfileRootName) || mc.TempRoot != tempRoot {
		t.Fatalf("manager config %+v", mc)
	}
	if mc.Clock != nil || mc.OpenTimeout != 0 || mc.CloseGrace != 0 || mc.CloseLimit != 0 {
		t.Fatal("production manager config overrides a fixed default")
	}
}
