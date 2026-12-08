package remoteconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/config"
)

func TestLocalPreviewBlueprintDraftIsSavedLoadedAndMerged(t *testing.T) {
	local := testLocal(t)
	local.PreviewBlueprintDraft = config.PreviewBlueprintDraftConfig{Enabled: true}
	if err := SaveFiles(local.StateDir, local, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(local.StateDir, LocalFileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "preview_blueprint_draft:\n    enabled: true\n") {
		t.Fatalf("local file = %s", raw)
	}
	loaded, err := LoadLocal(local.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.PreviewBlueprintDraft.Enabled {
		t.Fatalf("loaded = %+v", loaded.PreviewBlueprintDraft)
	}
	merged, err := Merge(loaded, parsed(t, deliveryBody(dockerConfig())))
	if err != nil {
		t.Fatal(err)
	}
	if !merged.Config.PreviewBlueprintDraft.Enabled {
		t.Fatal("merge dropped the local preview blueprint draft option")
	}
	local.PreviewBlueprintDraft = config.PreviewBlueprintDraftConfig{}
	if err := SaveFiles(local.StateDir, local, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if raw, err = os.ReadFile(filepath.Join(local.StateDir, LocalFileName)); err != nil || strings.Contains(string(raw), "preview_blueprint_draft") {
		t.Fatalf("disabled option was written: %s %v", raw, err)
	}
	merged, err = Merge(local, parsed(t, deliveryBody(dockerConfig())))
	if err != nil || merged.Config.PreviewBlueprintDraft.Enabled {
		t.Fatalf("option on without the local file: %v", err)
	}
}
