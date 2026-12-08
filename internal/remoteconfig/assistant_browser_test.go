package remoteconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/config"
)

func TestLocalAssistantBrowserIsSavedLoadedAndMerged(t *testing.T) {
	local := testLocal(t)
	local.AssistantBrowser = config.AssistantBrowserConfig{Enabled: true, ChromiumPath: "/usr/bin/chromium", MaxSessions: 2}
	if err := SaveFiles(local.StateDir, local, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(local.StateDir, LocalFileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "assistant_browser:\n    enabled: true\n    chromium_path: /usr/bin/chromium\n    max_sessions: 2\n") {
		t.Fatalf("local file = %s", raw)
	}
	loaded, err := LoadLocal(local.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AssistantBrowser != local.AssistantBrowser {
		t.Fatalf("loaded = %+v", loaded.AssistantBrowser)
	}
	merged, err := Merge(loaded, parsed(t, deliveryBody(dockerConfig())))
	if err != nil {
		t.Fatal(err)
	}
	if merged.Config.AssistantBrowser != local.AssistantBrowser {
		t.Fatalf("merged = %+v", merged.Config.AssistantBrowser)
	}
	local.AssistantBrowser = config.AssistantBrowserConfig{}
	if err := SaveFiles(local.StateDir, local, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if raw, err = os.ReadFile(filepath.Join(local.StateDir, LocalFileName)); err != nil || strings.Contains(string(raw), "assistant_browser") {
		t.Fatalf("disabled option was written: %s %v", raw, err)
	}
	merged, err = Merge(local, parsed(t, deliveryBody(dockerConfig())))
	if err != nil || merged.Config.AssistantBrowser.Enabled || merged.Config.AssistantBrowser.MaxSessions != 1 {
		t.Fatalf("merged without the local option = %+v %v", merged.Config.AssistantBrowser, err)
	}
}

func TestMergeRefusesAnEnabledAssistantBrowserWithoutAPath(t *testing.T) {
	local := testLocal(t)
	local.AssistantBrowser = config.AssistantBrowserConfig{Enabled: true}
	if _, err := Merge(local, parsed(t, deliveryBody(dockerConfig()))); err == nil {
		t.Fatal("enabled assistant browser without a chromium path merged")
	}
}
