package config

import (
	"os"
	"path/filepath"
	"testing"
)

const loadTestImage = "registry.example.com/runner/job@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func loadJobNetworkConfig(t *testing.T, body string) (Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	raw := "control_plane_url: wss://cp.example.com/stream\njob_image: " + loadTestImage + "\n" + body
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestLoadDerivesJobNetworkWhenOmitted(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		body string
		want string
	}{
		{"direct opencode", "isolation: direct\nallow_unsafe_direct: true\nprovider: opencode\nprovider_binaries:\n  opencode: /usr/local/bin/opencode\n", "none"},
		{"direct claude", "isolation: direct\nallow_unsafe_direct: true\nprovider: claude\n", "none"},
		{"docker claude", "provider: claude\n", "provider_proxy"},
		{"docker codex", "", "provider_proxy"},
		{"docker opencode", "provider: opencode\nprovider_binaries:\n  opencode: /usr/local/bin/opencode\n", "none"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := loadJobNetworkConfig(t, tc.body)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.JobNetwork != tc.want {
				t.Fatalf("job_network = %q, want %q", cfg.JobNetwork, tc.want)
			}
		})
	}
}

func TestLoadKeepsExplicitJobNetwork(t *testing.T) {
	t.Parallel()
	cfg, err := loadJobNetworkConfig(t, "isolation: direct\nallow_unsafe_direct: true\nprovider: claude\njob_network: provider_proxy\n")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.JobNetwork != "provider_proxy" {
		t.Fatalf("job_network = %q, want provider_proxy", cfg.JobNetwork)
	}
	if _, err := loadJobNetworkConfig(t, "isolation: direct\nallow_unsafe_direct: true\nprovider: opencode\nprovider_binaries:\n  opencode: /usr/local/bin/opencode\njob_network: provider_proxy\n"); err == nil {
		t.Fatal("explicit provider_proxy for opencode must still be rejected")
	}
}
