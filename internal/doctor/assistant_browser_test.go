package doctor

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/assistantbrowser"
)

func assistantBrowserOptions(stateDir, chromium string) Options {
	return Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "docker", StateDir: stateDir,
		AssistantBrowserEnabled: true, AssistantBrowserChromiumPath: chromium, AssistantBrowserMaxSessions: 2}
}

func TestAssistantBrowserCheckIsSkippedWhenDisabled(t *testing.T) {
	deps := setupDependencies()
	deps.AssistantBrowserProbe = func(context.Context, Options) (string, error) {
		t.Fatal("a disabled browser was probed")
		return "", nil
	}
	report := RunWithDependencies(context.Background(), Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "docker"}, deps)
	check := findCheck(t, report, "assistant-browser")
	if check.Status != Skip || check.Detail != "disabled: assistant_browser.enabled is not set" {
		t.Fatalf("check %+v", check)
	}
}

func TestAssistantBrowserCheckReportsTheEngineVersion(t *testing.T) {
	deps := setupDependencies()
	deps.AssistantBrowserProbe = func(_ context.Context, opts Options) (string, error) {
		if opts.AssistantBrowserChromiumPath != "/opt/chromium/chrome" {
			t.Fatalf("probe options %+v", opts)
		}
		return "153.0.8010.36", nil
	}
	report := RunWithDependencies(context.Background(), assistantBrowserOptions(t.TempDir(), "/opt/chromium/chrome"), deps)
	check := findCheck(t, report, "assistant-browser")
	if check.Status != OK || check.Detail != "Chromium 153.0.8010.36 launched with the sandbox on; at most 2 sessions at once; offered to the app" {
		t.Fatalf("check %+v", check)
	}
}

func TestAssistantBrowserCheckNamesTheFailingStepWithoutPaths(t *testing.T) {
	deps := setupDependencies()
	deps.AssistantBrowserProbe = func(context.Context, Options) (string, error) {
		return "", &assistantbrowser.ProbeError{Step: assistantbrowser.ProbeStepLaunch}
	}
	report := RunWithDependencies(context.Background(), assistantBrowserOptions(t.TempDir(), "/opt/private-dir/chrome"), deps)
	check := findCheck(t, report, "assistant-browser")
	if check.Status != Fail || check.Detail != "probe failed at step launch; the browser is not offered to the app" {
		t.Fatalf("check %+v", check)
	}
	if report.ExitCode() == 0 {
		t.Fatal("a failed probe must fail doctor")
	}
}

func TestAssistantBrowserCheckFailsWhenTheRunnerServiceBlocksTheSandboxNamespaces(t *testing.T) {
	cases := []struct {
		name   string
		value  string
		loaded bool
		want   Status
	}{
		{"all namespaces blocked", "yes", true, Fail},
		{"user namespace missing", "net pid", true, Fail},
		{"pid namespace missing", "net user", true, Fail},
		{"the three sandbox namespaces", "net pid user", true, OK},
		{"no restriction", "no", true, OK},
		{"no runner service", "", false, OK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			deps := setupDependencies()
			deps.AssistantBrowserProbe = func(context.Context, Options) (string, error) { return "153.0.8010.36", nil }
			deps.RunnerServiceNamespaces = func() (string, bool) { return tc.value, tc.loaded }
			report := RunWithDependencies(context.Background(), assistantBrowserOptions(t.TempDir(), "/opt/chromium/chrome"), deps)
			check := findCheck(t, report, "assistant-browser")
			if check.Status != tc.want {
				t.Fatalf("check %+v", check)
			}
			if tc.want == Fail && check.Detail != "the meltora-runner service blocks the user, pid and net namespaces the Chromium sandbox needs (RestrictNamespaces), so the browser is not offered to the app; reinstall this runner version to update its unit, then restart it" {
				t.Fatalf("detail %q", check.Detail)
			}
		})
	}
}

func TestAssistantBrowserCheckRunsTheRealProbeAgainstAFakeBinary(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the assistant browser is Linux only")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "fake-chromium")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexit 0\n"), 0o555); err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	opts := assistantBrowserOptions(stateDir, binary)
	check := assistantBrowserCheck(context.Background(), opts, probeAssistantBrowser, nil)
	if check.Status != Fail || !strings.HasPrefix(check.Detail, "probe failed at step ") {
		t.Fatalf("check %+v", check)
	}
	if strings.Contains(check.Detail, dir) || strings.Contains(check.Detail, stateDir) || strings.Contains(check.Detail, "/") {
		t.Fatalf("check discloses a path: %q", check.Detail)
	}
	entries, _ := os.ReadDir(filepath.Join(stateDir, assistantbrowser.ProfileRootName))
	if len(entries) != 0 {
		t.Fatalf("probe left profiles: %v", entries)
	}
	missing := assistantBrowserCheck(context.Background(), assistantBrowserOptions(stateDir, filepath.Join(dir, "absent")), probeAssistantBrowser, nil)
	if missing.Status != Fail || missing.Detail != "probe failed at step chromium_path; the browser is not offered to the app" {
		t.Fatalf("missing %+v", missing)
	}
}
