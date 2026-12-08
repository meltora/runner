package assistantbrowser

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/example/app-runner/internal/cdp"
)

func probeChromium(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "chrome")
	writeFile(t, path, 0o555)
	return path
}

func probeConfig(t *testing.T, engine *fakeEngine) ProbeConfig {
	t.Helper()
	return ProbeConfig{ChromiumPath: probeChromium(t), ProfileRoot: filepath.Join(t.TempDir(), "profiles"), TempRoot: t.TempDir(), CloseLimit: 200 * time.Millisecond, launch: engine.launch}
}

func TestProbeLaunchesReadsTheVersionClosesAndRemovesTheProfile(t *testing.T) {
	engine := newFakeEngine(t)
	cfg := probeConfig(t, engine)
	version, err := Probe(context.Background(), cfg)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if version != "153.0.8010.36" {
		t.Fatalf("version %q", version)
	}
	browser := engine.waitLaunch(t)
	if len(browser.callsTo("Browser.getVersion")) != 1 || len(browser.callsTo("Browser.close")) != 1 {
		t.Fatalf("calls %+v", browser.calls)
	}
	if browser.wasKilled() {
		t.Fatal("a clean close must not kill")
	}
	spec := engine.spec(0)
	if spec.ChromiumPath != cfg.ChromiumPath || spec.ProxyAddr == "" {
		t.Fatalf("spec %+v", spec)
	}
	if _, err := os.Stat(spec.Profile.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("profile left behind: %v", err)
	}
	entries, _ := os.ReadDir(cfg.ProfileRoot)
	if len(entries) != 0 {
		t.Fatalf("profile root not empty: %v", entries)
	}
}

func TestProbeNamesTheFailingStepWithoutPaths(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, cfg *ProbeConfig, engine *fakeEngine)
		step  string
	}{
		{"missing chromium", func(t *testing.T, cfg *ProbeConfig, _ *fakeEngine) {
			cfg.ChromiumPath = filepath.Join(t.TempDir(), "absent")
		}, ProbeStepChromiumPath},
		{"relative chromium", func(_ *testing.T, cfg *ProbeConfig, _ *fakeEngine) { cfg.ChromiumPath = "chrome" }, ProbeStepChromiumPath},
		{"writable chromium", func(t *testing.T, cfg *ProbeConfig, _ *fakeEngine) {
			path := filepath.Join(t.TempDir(), "chrome")
			writeFile(t, path, 0o755)
			cfg.ChromiumPath = path
		}, ProbeStepChromiumPath},
		{"profile root is a file", func(t *testing.T, cfg *ProbeConfig, _ *fakeEngine) {
			path := filepath.Join(t.TempDir(), "file")
			writeFile(t, path, 0o600)
			cfg.ProfileRoot = path
		}, ProbeStepProfile},
		{"launch fails", func(_ *testing.T, _ *ProbeConfig, engine *fakeEngine) {
			engine.launchErr = errors.New("exec /secret/path/chrome: sandbox")
		}, ProbeStepLaunch},
		{"unsupported host", func(_ *testing.T, _ *ProbeConfig, engine *fakeEngine) { engine.launchErr = ErrUnsupportedHost }, ProbeStepLaunch},
		{"sandbox refuses", func(_ *testing.T, _ *ProbeConfig, engine *fakeEngine) {
			engine.configure = func(b *fakeBrowser) { b.getVersionErr = cdp.ErrClosed }
		}, ProbeStepVersion},
		{"close hangs", func(_ *testing.T, _ *ProbeConfig, engine *fakeEngine) {
			engine.configure = func(b *fakeBrowser) { b.closeHangs = true }
		}, ProbeStepClose},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine := newFakeEngine(t)
			cfg := probeConfig(t, engine)
			tc.setup(t, &cfg, engine)
			_, err := Probe(context.Background(), cfg)
			var probeErr *ProbeError
			if !errors.As(err, &probeErr) || probeErr.Step != tc.step {
				t.Fatalf("err %v, want step %s", err, tc.step)
			}
			text := err.Error()
			if strings.Contains(text, "/") || strings.Contains(text, cfg.ChromiumPath) || strings.Contains(text, "secret") {
				t.Fatalf("error discloses detail: %q", text)
			}
			for index := range engine.count() {
				if _, statErr := os.Stat(engine.spec(index).Profile.Dir); !errors.Is(statErr, os.ErrNotExist) {
					t.Fatalf("profile left behind")
				}
				if tc.step == ProbeStepClose && !engine.browsers[index].wasKilled() {
					t.Fatal("hung close must kill")
				}
			}
		})
	}
}

func TestProbeProxyRefusesEveryDestination(t *testing.T) {
	engine := newFakeEngine(t)
	cfg := probeConfig(t, engine)
	answers := make(chan string, 1)
	engine.configure = func(b *fakeBrowser) {
		b.handle("Browser.getVersion", func(json.RawMessage) (any, error) {
			answers <- probeProxyAnswer(t, engine.specs[0].ProxyAddr)
			return map[string]string{"product": "HeadlessChrome/1.2"}, nil
		})
	}
	if _, err := Probe(context.Background(), cfg); err != nil {
		t.Fatalf("probe: %v", err)
	}
	if answer := <-answers; !strings.HasPrefix(answer, "HTTP/1.1 403") {
		t.Fatalf("probe proxy answered %q", answer)
	}
}

func probeProxyAnswer(t *testing.T, addr string) string {
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Errorf("dial proxy: %v", err)
		return ""
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte(connectRequest("example.com"))); err != nil {
		return ""
	}
	line, _ := bufio.NewReader(conn).ReadString('\n')
	return line
}
