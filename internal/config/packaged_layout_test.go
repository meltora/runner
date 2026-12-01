package config

import (
	"os"
	"path/filepath"
	"testing"
)

const packagedRunnerHome = "/var/lib/meltora-runner"

func TestPackagedExampleConfigLoadsForTheSystemRunnerUser(t *testing.T) {
	t.Setenv("HOME", packagedRunnerHome)
	example, err := os.ReadFile(filepath.Join("..", "..", "config.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, example, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("the packaged config.example.yaml does not load for the system runner user: %v", err)
	}
	if cfg.StateDir != packagedRunnerHome+"/state" {
		t.Fatalf("state_dir = %q, want the dedicated subdirectory %s/state", cfg.StateDir, packagedRunnerHome)
	}
}

func TestStateDirEqualToTheRunnerHomeIsStillRefused(t *testing.T) {
	t.Setenv("HOME", packagedRunnerHome)
	cfg := Default()
	cfg.ControlPlaneURL = "wss://control-plane.example.com/v1/runners/stream"
	cfg.StateDir = packagedRunnerHome
	if err := cfg.Validate(); err == nil {
		t.Fatal("state_dir equal to the runner home was accepted")
	}
}
