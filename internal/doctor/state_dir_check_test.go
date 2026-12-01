package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStateDirCheckWarnsOnlyForTheLegacyDefault(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("HOME", base)
	configDir, err := os.UserConfigDir()
	if err != nil {
		t.Skip(err)
	}
	legacy := filepath.Join(configDir, "our-runner")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	check, ok := checkLegacyStateDir(legacy)
	if !ok || check.Name != "state-dir" || check.Status != Warn ||
		!strings.Contains(check.Detail, "using legacy state directory "+legacy) ||
		!strings.Contains(check.Detail, filepath.Join(configDir, "meltora-runner")) {
		t.Fatalf("legacy check = %+v, %v", check, ok)
	}
	if _, ok := checkLegacyStateDir(filepath.Join(base, "explicit")); ok {
		t.Fatal("an unrelated state dir was reported")
	}
	if err := os.MkdirAll(filepath.Join(configDir, "meltora-runner"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, ok := checkLegacyStateDir(legacy); ok {
		t.Fatal("the legacy dir was reported although the new dir exists")
	}
}
