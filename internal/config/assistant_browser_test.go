package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssistantBrowserIsOffByDefaultWithOneSession(t *testing.T) {
	normalized := Normalize(Config{})
	if Default().AssistantBrowser.Enabled || normalized.AssistantBrowser.Enabled {
		t.Fatal("assistant browser enabled by default")
	}
	if normalized.AssistantBrowser.MaxSessions != 1 || normalized.AssistantBrowser.ChromiumPath != "" {
		t.Fatalf("defaults %+v", normalized.AssistantBrowser)
	}
}

func TestValidateAssistantBrowser(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value AssistantBrowserConfig
		valid bool
	}{
		{name: "off", value: AssistantBrowserConfig{MaxSessions: 1}, valid: true},
		{name: "off with a path", value: AssistantBrowserConfig{ChromiumPath: "/usr/bin/chromium", MaxSessions: 1}, valid: true},
		{name: "on", value: AssistantBrowserConfig{Enabled: true, ChromiumPath: "/usr/bin/chromium", MaxSessions: 4}, valid: true},
		{name: "on without a path", value: AssistantBrowserConfig{Enabled: true, MaxSessions: 1}},
		{name: "relative path", value: AssistantBrowserConfig{Enabled: true, ChromiumPath: "bin/chromium", MaxSessions: 1}},
		{name: "unclean path", value: AssistantBrowserConfig{Enabled: true, ChromiumPath: "/usr/../usr/bin/chromium", MaxSessions: 1}},
		{name: "nul in path", value: AssistantBrowserConfig{ChromiumPath: "/usr/bin/chro\x00mium", MaxSessions: 1}},
		{name: "unset sessions take the default", value: AssistantBrowserConfig{Enabled: true, ChromiumPath: "/usr/bin/chromium"}, valid: true},
		{name: "negative sessions", value: AssistantBrowserConfig{Enabled: true, ChromiumPath: "/usr/bin/chromium", MaxSessions: -1}},
		{name: "too many sessions", value: AssistantBrowserConfig{Enabled: true, ChromiumPath: "/usr/bin/chromium", MaxSessions: 5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateAssistantBrowser(tc.value)
			if tc.valid != (err == nil) {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}

func TestLoadReadsTheAssistantBrowserBlock(t *testing.T) {
	for _, tc := range []struct {
		block    string
		enabled  bool
		sessions int
		valid    bool
	}{
		{block: "", sessions: 1, valid: true},
		{block: "assistant_browser:\n  enabled: true\n  chromium_path: /usr/bin/chromium\n", enabled: true, sessions: 1, valid: true},
		{block: "assistant_browser:\n  enabled: true\n  chromium_path: /usr/bin/chromium\n  max_sessions: 3\n", enabled: true, sessions: 3, valid: true},
		{block: "assistant_browser:\n  enabled: true\n"},
		{block: "assistant_browser:\n  enabled: true\n  chromium_path: /usr/bin/chromium\n  max_sessions: 9\n"},
		{block: "assistant_browser:\n  enabled: true\n  chromium_path: /usr/bin/chromium\n  sandbox: false\n"},
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.yaml")
		body := "control_plane_url: wss://cp.example.com/stream\njob_image: registry.example.com/runner/job@sha256:" + strings.Repeat("a", 64) + "\n" + tc.block
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(path)
		if !tc.valid {
			if err == nil {
				t.Fatalf("block accepted: %q", tc.block)
			}
			continue
		}
		if err != nil {
			t.Fatalf("block %q: %v", tc.block, err)
		}
		if cfg.AssistantBrowser.Enabled != tc.enabled || cfg.AssistantBrowser.MaxSessions != tc.sessions {
			t.Fatalf("block %q loaded %+v", tc.block, cfg.AssistantBrowser)
		}
	}
}
