package assistantbrowser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func profileRoots(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	temp := filepath.Join(base, "t")
	if err := os.Mkdir(temp, 0o700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(base, "assistant-browser"), temp
}

func TestCreateProfileMakesAFreshPrivateDirectoryWithPreferences(t *testing.T) {
	root, temp := profileRoots(t)
	first, err := CreateProfile(root, temp)
	if err != nil {
		t.Fatal(err)
	}
	second, err := CreateProfile(root, temp)
	if err != nil {
		t.Fatal(err)
	}
	if first.Dir == second.Dir || filepath.Dir(first.Dir) != root {
		t.Fatalf("dirs %q %q", first.Dir, second.Dir)
	}
	for _, dir := range []string{root, first.Dir, first.Temp, filepath.Join(first.Dir, "home"), filepath.Join(first.Dir, "run"), filepath.Join(first.Dir, "chrome")} {
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o700 {
			t.Fatalf("%s mode %v", dir, info.Mode().Perm())
		}
	}
	raw, err := os.ReadFile(filepath.Join(first.Dir, "chrome", "Default", "Preferences"))
	if err != nil {
		t.Fatal(err)
	}
	var preferences map[string]any
	if err := json.Unmarshal(raw, &preferences); err != nil {
		t.Fatal(err)
	}
	if preferences["credentials_enable_service"] != false || preferences["credentials_enable_autosignin"] != false {
		t.Fatalf("credential services %v", preferences)
	}
	profile := preferences["profile"].(map[string]any)
	if profile["password_manager_enabled"] != false {
		t.Fatalf("password manager %v", profile)
	}
	autofill := preferences["autofill"].(map[string]any)
	if autofill["enabled"] != false || autofill["profile_enabled"] != false || autofill["credit_card_enabled"] != false {
		t.Fatalf("autofill %v", autofill)
	}
	if !first.Fresh {
		t.Fatal("profile not fresh")
	}
}

func TestProfileTempDirectoryIsShortAndNamedAfterTheProfile(t *testing.T) {
	root, temp := profileRoots(t)
	profile, err := CreateProfile(root, temp)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Temp != filepath.Join(temp, profileTempPrefix+filepath.Base(profile.Dir)) {
		t.Fatalf("temp %q for %q", profile.Temp, profile.Dir)
	}
	if len(profile.Temp)-len(temp) > 44 {
		t.Fatalf("temp suffix too long: %q", profile.Temp)
	}
}

func TestCreateProfileRefusesAnExistingTempDirectory(t *testing.T) {
	root, temp := profileRoots(t)
	profile, err := CreateProfile(root, temp)
	if err != nil {
		t.Fatal(err)
	}
	if err := createProfileTemp(profile.Temp); err == nil {
		t.Fatal("existing temp directory reused")
	}
}

func TestRemoveProfileDeletesTheDirectoryAndTemp(t *testing.T) {
	root, temp := profileRoots(t)
	profile, err := CreateProfile(root, temp)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profile.Dir, "chrome", "Cookies"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profile.Temp, "socket"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := profile.Remove(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{profile.Dir, profile.Temp} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s remains: %v", path, err)
		}
	}
	if err := profile.Remove(); err != nil {
		t.Fatalf("second remove: %v", err)
	}
}

func TestSweepProfilesRemovesEveryLeftoverAndItsTemp(t *testing.T) {
	root, temp := profileRoots(t)
	var temps []string
	for range 3 {
		profile, err := CreateProfile(root, temp)
		if err != nil {
			t.Fatal(err)
		}
		temps = append(temps, profile.Temp)
	}
	if err := os.WriteFile(filepath.Join(root, "stray"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(temp, profileTempPrefix+"unrelated")
	if err := os.Mkdir(unrelated, 0o700); err != nil {
		t.Fatal(err)
	}
	removed, err := SweepProfiles(root, temp)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 4 {
		t.Fatalf("removed %d", removed)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("entries %v %v", entries, err)
	}
	for _, path := range temps {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("temp %s remains", path)
		}
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("unrelated temp touched: %v", err)
	}
}

func TestSweepProfilesOnAMissingRootIsANoop(t *testing.T) {
	removed, err := SweepProfiles(filepath.Join(t.TempDir(), "absent"), t.TempDir())
	if err != nil || removed != 0 {
		t.Fatalf("removed %d err %v", removed, err)
	}
}

func TestSweepProfilesRefusesASymlinkedRoot(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(target, "keep")
	if err := os.WriteFile(keep, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "assistant-browser")
	if err := os.Symlink(target, root); err != nil {
		t.Fatal(err)
	}
	if _, err := SweepProfiles(root, base); err == nil {
		t.Fatal("symlinked root swept")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("symlink target touched: %v", err)
	}
	if _, err := CreateProfile(root, base); err == nil {
		t.Fatal("profile created under a symlinked root")
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), profileTempPrefix) {
			t.Fatalf("temp created for a refused profile: %s", entry.Name())
		}
	}
}
