package config

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveDefaultStateDirCases(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		setup      func(t *testing.T, base string)
		wantName   string
		wantLegacy bool
	}{
		"neither": {setup: func(*testing.T, string) {}, wantName: StateDirName},
		"new only": {setup: func(t *testing.T, base string) {
			mkdir(t, filepath.Join(base, StateDirName))
		}, wantName: StateDirName},
		"legacy only": {setup: func(t *testing.T, base string) {
			mkdir(t, filepath.Join(base, LegacyStateDirName))
		}, wantName: LegacyStateDirName, wantLegacy: true},
		"both": {setup: func(t *testing.T, base string) {
			mkdir(t, filepath.Join(base, StateDirName))
			mkdir(t, filepath.Join(base, LegacyStateDirName))
		}, wantName: StateDirName},
		"legacy is a symlink": {setup: func(t *testing.T, base string) {
			target := filepath.Join(base, "elsewhere")
			mkdir(t, target)
			if err := os.Symlink(target, filepath.Join(base, LegacyStateDirName)); err != nil {
				t.Fatal(err)
			}
		}, wantName: StateDirName},
		"legacy is a file": {setup: func(t *testing.T, base string) {
			if err := os.WriteFile(filepath.Join(base, LegacyStateDirName), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}, wantName: StateDirName},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base := t.TempDir()
			tc.setup(t, base)
			choice := ResolveDefaultStateDir(func() (string, error) { return base, nil })
			if choice.Path != filepath.Join(base, tc.wantName) || choice.Legacy != tc.wantLegacy {
				t.Fatalf("choice = %+v, want %s legacy=%v", choice, tc.wantName, tc.wantLegacy)
			}
			if choice.Preferred != filepath.Join(base, StateDirName) {
				t.Fatalf("preferred = %q", choice.Preferred)
			}
			if _, err := os.Lstat(filepath.Join(base, StateDirName)); tc.wantName == StateDirName && name == "neither" && !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("resolving created the state dir: %v", err)
			}
		})
	}
}

func TestResolveDefaultStateDirWithoutAUserConfigDir(t *testing.T) {
	t.Parallel()
	choice := ResolveDefaultStateDir(func() (string, error) { return "", errors.New("no home") })
	if choice.Path != filepath.Join(os.TempDir(), StateDirName) || choice.Legacy {
		t.Fatalf("choice = %+v", choice)
	}
}

func legacyHome(t *testing.T) (configDir string, warnings *bytes.Buffer) {
	t.Helper()
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("HOME", base)
	configDir, err := os.UserConfigDir()
	if err != nil {
		t.Skip(err)
	}
	mkdir(t, filepath.Join(configDir, LegacyStateDirName))
	warnings = &bytes.Buffer{}
	t.Cleanup(swapLegacyStateDirWarnings(warnings))
	return configDir, warnings
}

func TestDefaultUsesTheLegacyStateDirAndWarnsOnceWhenAsked(t *testing.T) {
	configDir, warnings := legacyHome(t)
	legacy := filepath.Join(configDir, LegacyStateDirName)
	if got := Default().StateDir; got != legacy {
		t.Fatalf("Default().StateDir = %q, want %q", got, legacy)
	}
	if warnings.Len() != 0 {
		t.Fatalf("Default() warned by itself: %q", warnings.String())
	}
	for range 3 {
		WarnIfLegacyDefaultStateDir(legacy)
	}
	want := "using legacy state directory " + legacy + "; stop the runner and rename it to " + filepath.Join(configDir, StateDirName) + "\n"
	if warnings.String() != want {
		t.Fatalf("warnings = %q, want %q", warnings.String(), want)
	}
	if !LegacyStateDirInUse(legacy) || LegacyStateDirInUse(filepath.Join(configDir, StateDirName)) {
		t.Fatal("LegacyStateDirInUse misreports")
	}
}

func TestLoadWarnsOnlyWhenTheConfigurationOmitsStateDir(t *testing.T) {
	configDir, warnings := legacyHome(t)
	base := t.TempDir()
	explicit := filepath.Join(base, "explicit")
	write := func(name, body string) string {
		path := filepath.Join(base, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	header := "control_plane_url: wss://control.example.test/runner\n"
	explicitCfg, explicitErr := Load(write("explicit.yaml", header+"state_dir: "+explicit+"\n"))
	if explicitErr == nil && explicitCfg.StateDir != explicit {
		t.Fatalf("explicit state_dir = %q", explicitCfg.StateDir)
	}
	legacyPath := filepath.Join(configDir, LegacyStateDirName)
	pinnedCfg, pinnedErr := Load(write("pinned.yaml", header+"state_dir: "+legacyPath+"\n"))
	if pinnedErr == nil && pinnedCfg.StateDir != legacyPath {
		t.Fatalf("pinned state_dir = %q", pinnedCfg.StateDir)
	}
	if warnings.Len() != 0 {
		t.Fatalf("an explicit state_dir warned: %q", warnings.String())
	}
	defaulted, err := Load(write("defaulted.yaml", header))
	if err != nil && defaulted.StateDir == "" {
		t.Fatalf("load without state_dir: %v", err)
	}
	if defaulted.StateDir != legacyPath || !strings.Contains(warnings.String(), "using legacy state directory "+legacyPath) {
		t.Fatalf("defaulted state dir = %q, warnings = %q", defaulted.StateDir, warnings.String())
	}
}

func swapLegacyStateDirWarnings(output io.Writer) func() {
	legacyStateDirWarning.mu.Lock()
	defer legacyStateDirWarning.mu.Unlock()
	previous, previousWarned := legacyStateDirWarning.output, legacyStateDirWarning.warned
	legacyStateDirWarning.output, legacyStateDirWarning.warned = output, false
	return func() {
		legacyStateDirWarning.mu.Lock()
		defer legacyStateDirWarning.mu.Unlock()
		legacyStateDirWarning.output, legacyStateDirWarning.warned = previous, previousWarned
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
}
