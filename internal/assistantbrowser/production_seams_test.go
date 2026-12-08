package assistantbrowser

import (
	"context"
	"log/slog"
	"reflect"
	"slices"
	"testing"
)

func productionShapedConfig(t *testing.T) Config {
	t.Helper()
	root, temp := testProfileRoots(t)
	return Config{
		ChromiumPath:  "/opt/chromium/chrome",
		MaxSessions:   1,
		ProfileRoot:   root,
		TempRoot:      temp,
		Emit:          func(any) {},
		Logger:        slog.New(slog.DiscardHandler),
		ExecuteAction: ExecuteAction,
	}
}

func isLaunchChromium(launch Launcher) bool {
	return launch != nil && reflect.ValueOf(launch).Pointer() == reflect.ValueOf(LaunchChromium).Pointer()
}

func TestProductionConfigLaunchesChromiumWithOnlyThePolicyFlags(t *testing.T) {
	manager := NewManager(productionShapedConfig(t))
	t.Cleanup(manager.Shutdown)
	if !isLaunchChromium(manager.cfg.launch) {
		t.Fatal("a production-shaped config does not launch the real Chromium launcher")
	}
	if manager.cfg.network.resolve != nil || manager.cfg.network.dial != nil {
		t.Fatal("a production-shaped config carries a proxy network seam")
	}
	profile := Profile{Dir: "/state/assistant-browser/abc"}
	spec := manager.cfg.launchSpec(profile, "127.0.0.1:40123")
	if spec.ChromiumPath != "/opt/chromium/chrome" || spec.Profile != profile || spec.ProxyAddr != "127.0.0.1:40123" || spec.testCertificatePin != "" {
		t.Fatalf("spec %+v", spec)
	}
	if got, want := launchArgs(spec), policyLaunchArgs(profile.Dir, "127.0.0.1:40123"); !slices.Equal(got, want) {
		t.Fatalf("args\n got %q\nwant %q", got, want)
	}
}

func TestProductionProbeLaunchesChromium(t *testing.T) {
	if !isLaunchChromium(ProbeConfig{ChromiumPath: "/opt/chromium/chrome"}.withDefaults().launch) {
		t.Fatal("a production-shaped probe config does not launch the real Chromium launcher")
	}
}

func TestTheProbeLaunchesWithOnlyThePolicyFlags(t *testing.T) {
	engine := newFakeEngine(t)
	if _, err := Probe(context.Background(), probeConfig(t, engine)); err != nil {
		t.Fatalf("probe: %v", err)
	}
	spec := engine.spec(0)
	if got, want := launchArgs(spec), policyLaunchArgs(spec.Profile.Dir, spec.ProxyAddr); !slices.Equal(got, want) {
		t.Fatalf("args\n got %q\nwant %q", got, want)
	}
}
