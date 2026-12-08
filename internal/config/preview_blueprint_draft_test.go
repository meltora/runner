package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreviewBlueprintDraftIsOffByDefault(t *testing.T) {
	if Default().PreviewBlueprintDraft.Enabled || Normalize(Config{}).PreviewBlueprintDraft.Enabled {
		t.Fatal("preview blueprint draft is enabled by default")
	}
}

func TestLoadReadsThePreviewBlueprintDraftBlock(t *testing.T) {
	for _, tc := range []struct {
		block   string
		enabled bool
		valid   bool
	}{
		{block: "preview_blueprint_draft:\n  enabled: true\n", enabled: true, valid: true},
		{block: "preview_blueprint_draft:\n  enabled: false\n", valid: true},
		{block: "", valid: true},
		{block: "preview_blueprint_draft:\n  enabled: true\n  max_files: 5\n"},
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
				t.Fatalf("unknown preview_blueprint_draft key accepted: %q", tc.block)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if cfg.PreviewBlueprintDraft.Enabled != tc.enabled {
			t.Fatalf("block %q loaded %+v", tc.block, cfg.PreviewBlueprintDraft)
		}
	}
}
