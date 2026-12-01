package main

import (
	"os"
	"path/filepath"
	"testing"
)

func legacyStateHome(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("HOME", base)
	configDir, err := os.UserConfigDir()
	if err != nil {
		t.Skip(err)
	}
	return configDir
}

func TestCommandsUseTheLegacyStateDirOnlyWithoutAnExplicitOne(t *testing.T) {
	configDir := legacyStateHome(t)
	fresh, err := parseFlags(nil)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.stateDir != filepath.Join(configDir, "meltora-runner") {
		t.Fatalf("fresh home state dir = %q", fresh.stateDir)
	}
	legacy := filepath.Join(configDir, "our-runner")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := parseFlags(nil)
	if err != nil {
		t.Fatal(err)
	}
	if f.stateDir != legacy {
		t.Fatalf("legacy home state dir = %q", f.stateDir)
	}
	configure, err := parseConfigureFlags(nil)
	if err != nil {
		t.Fatal(err)
	}
	if configure.stateDir != legacy {
		t.Fatalf("configure state dir = %q", configure.stateDir)
	}
	explicit := filepath.Join(t.TempDir(), "explicit")
	f, err = parseFlags([]string{"--state-dir", explicit})
	if err != nil || f.stateDir != explicit {
		t.Fatalf("explicit state dir = %q, %v", f.stateDir, err)
	}
	if err := os.MkdirAll(filepath.Join(configDir, "meltora-runner"), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err = parseFlags(nil)
	if err != nil || f.stateDir != filepath.Join(configDir, "meltora-runner") {
		t.Fatalf("both dirs: state dir = %q, %v", f.stateDir, err)
	}
}
