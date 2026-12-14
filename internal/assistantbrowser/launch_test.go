package assistantbrowser

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func policyLaunchArgs(profileDir, proxyAddr string) []string {
	return []string{
		"--headless",
		"--remote-debugging-pipe",
		"--user-data-dir=" + profileDir + "/chrome",
		"--proxy-server=http://" + proxyAddr,
		"--proxy-bypass-list=<-loopback>",
		"--disable-quic",
		"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--dns-prefetch-disable",
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-sync",
		"--disable-extensions",
		"--disable-default-apps",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-breakpad",
		"--password-store=basic",
		"--disable-popup-blocking",
		"--window-size=1280,800",
		"--js-flags=--jitless",
		"about:blank",
	}
}

func TestLaunchArgumentsAreTheExactFlagSet(t *testing.T) {
	spec := LaunchSpec{ChromiumPath: "/opt/chromium/chrome", Profile: Profile{Dir: "/state/assistant-browser/abc"}, ProxyAddr: "127.0.0.1:40123"}
	want := policyLaunchArgs("/state/assistant-browser/abc", "127.0.0.1:40123")
	got := launchArgs(spec)
	if !slices.Equal(got, want) {
		t.Fatalf("args\n got %q\nwant %q", got, want)
	}
	for _, arg := range got {
		if strings.HasPrefix(arg, "--no-sandbox") || strings.HasPrefix(arg, "--remote-debugging-port") || strings.HasPrefix(arg, "--disable-setuid-sandbox") || strings.HasPrefix(arg, "--single-process") || strings.HasPrefix(arg, "--no-zygote") {
			t.Fatalf("forbidden flag %q", arg)
		}
	}
}

func TestTheTestCertificatePinIsTheOnlyLaunchArgumentBeyondThePolicy(t *testing.T) {
	pin := "abc --proxy-server=direct:// --host-resolver-rules=MAP * 127.0.0.1"
	spec := LaunchSpec{ChromiumPath: "/c", Profile: Profile{Dir: "/p"}, ProxyAddr: "127.0.0.1:1", testCertificatePin: pin}
	policy := policyLaunchArgs("/p", "127.0.0.1:1")
	want := slices.Insert(slices.Clone(policy), len(policy)-1, "--ignore-certificate-errors-spki-list="+pin)
	if got := launchArgs(spec); !slices.Equal(got, want) {
		t.Fatalf("args\n got %q\nwant %q", got, want)
	}
}

func TestLaunchEnvironmentPointsOnlyIntoTheProfile(t *testing.T) {
	t.Setenv("SECRET_TOKEN_SENTINEL", "value")
	env := launchEnv(Profile{Dir: "/p", Temp: "/tmp/meltora-ab-x"})
	want := []string{
		"HOME=/p/home",
		"XDG_CONFIG_HOME=/p/home/.config",
		"XDG_CACHE_HOME=/p/home/.cache",
		"XDG_DATA_HOME=/p/home/.local/share",
		"XDG_RUNTIME_DIR=/p/run",
		"TMPDIR=/tmp/meltora-ab-x",
		"LANG=C.UTF-8",
		"PATH=/usr/local/bin:/usr/bin:/bin",
	}
	if !slices.Equal(env, want) {
		t.Fatalf("env\n got %q\nwant %q", env, want)
	}
}

func TestValidateChromiumPath(t *testing.T) {
	dir := t.TempDir()
	runnerOwned := filepath.Join(dir, "chrome")
	writeFile(t, runnerOwned, 0o555)
	notExecutable := filepath.Join(dir, "plain")
	writeFile(t, notExecutable, 0o444)
	writable := filepath.Join(dir, "writable")
	writeFile(t, writable, 0o755)
	if err := ValidateChromiumPath(systemExecutable(t)); err != nil {
		t.Fatalf("good path: %v", err)
	}
	for name, path := range map[string]string{
		"relative":       "chrome",
		"empty":          "",
		"missing":        filepath.Join(dir, "missing"),
		"directory":      dir,
		"not executable": notExecutable,
		"writable":       writable,
		"runner-owned":   runnerOwned,
	} {
		if err := ValidateChromiumPath(path); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func writeFile(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}
