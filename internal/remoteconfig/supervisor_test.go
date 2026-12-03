package remoteconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/apikey"
)

func TestMergeCarriesTheLocalSupervisor(t *testing.T) {
	for local, want := range map[string]string{"": "auto", "auto": "auto", "herdr": "herdr", "tmux": "tmux", "direct": "direct"} {
		l := testLocal(t)
		l.Supervisor = local
		merged, err := Merge(l, parsed(t, deliveryBody(dockerConfig())))
		if err != nil {
			t.Fatalf("%q: %v", local, err)
		}
		if merged.Config.Supervisor != want {
			t.Fatalf("%q: supervisor = %q", local, merged.Config.Supervisor)
		}
	}
}

func TestLocalRefusesAnUnknownSupervisor(t *testing.T) {
	l := testLocal(t)
	l.Supervisor = "screen"
	if err := l.Validate(); err == nil || !strings.Contains(err.Error(), "supervisor") {
		t.Fatalf("err = %v", err)
	}
}

func TestMergeRefusesHerdrWithAProviderAPIKey(t *testing.T) {
	l := testLocal(t)
	l.Supervisor = "herdr"
	l.ProviderAPIKeys = map[string]apikey.Source{"claude": {File: filepath.Join(l.StateDir, "claude.key")}}
	if _, err := Merge(l, parsed(t, deliveryBody(dockerConfig()))); err == nil || !strings.Contains(err.Error(), "direct supervisor") {
		t.Fatalf("err = %v", err)
	}
}

func TestLocalFileKeepsTheSupervisorAndOmitsItWhenUnset(t *testing.T) {
	l := testLocal(t)
	if err := SaveFiles(l.StateDir, l, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(l.StateDir, LocalFileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "supervisor") {
		t.Fatalf("an unset supervisor was written:\n%s", raw)
	}
	l.Supervisor = "herdr"
	if err := SaveFiles(l.StateDir, l, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadLocal(l.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Supervisor != "herdr" {
		t.Fatalf("supervisor = %q", loaded.Supervisor)
	}
}
