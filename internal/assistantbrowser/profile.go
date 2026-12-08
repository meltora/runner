package assistantbrowser

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

const ProfileRootName = "assistant-browser"

var profileID = regexp.MustCompile(`^[0-9a-f]{32}$`)

var errProfileRoot = errors.New("assistant browser: profile root is not a private directory")

const profileTempPrefix = "meltora-ab-"

type Profile struct {
	Dir   string
	Temp  string
	Fresh bool
}

func profilePreferences() map[string]any {
	return map[string]any{
		"credentials_enable_service":    false,
		"credentials_enable_autosignin": false,
		"profile": map[string]any{
			"password_manager_enabled": false,
			"default_content_setting_values": map[string]any{
				"automatic_downloads": 2,
				"geolocation":         2,
				"media_stream_camera": 2,
				"media_stream_mic":    2,
				"notifications":       2,
			},
		},
		"autofill": map[string]any{
			"enabled":             false,
			"profile_enabled":     false,
			"credit_card_enabled": false,
		},
		"download":        map[string]any{"prompt_for_download": false},
		"safebrowsing":    map[string]any{"enabled": false},
		"translate":       map[string]any{"enabled": false},
		"search":          map[string]any{"suggest_enabled": false},
		"signin":          map[string]any{"allowed": false},
		"browser":         map[string]any{"check_default_browser": false},
		"dns_prefetching": map[string]any{"enabled": false},
	}
}

func ensureProfileRoot(root string) error {
	if err := os.Mkdir(root, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errProfileRoot
	}
	return restrictDirectory(root, info)
}

func restrictDirectory(path string, expected os.FileInfo) error {
	dir, err := os.Open(filepath.Clean(path))
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	opened, err := dir.Stat()
	if err != nil {
		return err
	}
	if !opened.IsDir() || !os.SameFile(opened, expected) {
		return errProfileRoot
	}
	return dir.Chmod(0o700)
}

func profileTempPath(tempRoot, id string) string {
	return filepath.Join(tempRoot, profileTempPrefix+id)
}

func createProfileTemp(path string) error {
	if err := os.Mkdir(path, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	return restrictDirectory(path, info)
}

func CreateProfile(root, tempRoot string) (Profile, error) {
	if err := ensureProfileRoot(root); err != nil {
		return Profile{}, err
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return Profile{}, err
	}
	id := hex.EncodeToString(random)
	dir := filepath.Join(root, id)
	if err := os.Mkdir(dir, 0o700); err != nil {
		return Profile{}, err
	}
	profile := Profile{Dir: dir, Fresh: true}
	if err := createProfileTemp(profileTempPath(tempRoot, id)); err != nil {
		_ = profile.Remove()
		return Profile{}, err
	}
	profile.Temp = profileTempPath(tempRoot, id)
	if err := profile.populate(); err != nil {
		_ = profile.Remove()
		return Profile{}, err
	}
	return profile, nil
}

func (p Profile) populate() error {
	for _, sub := range []string{"home", "run", "chrome", filepath.Join("chrome", "Default")} {
		if err := os.Mkdir(filepath.Join(p.Dir, sub), 0o700); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(profilePreferences())
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(p.Dir, "chrome", "Default", "Preferences"), raw, 0o600)
}

func (p Profile) Remove() error {
	var failures error
	for _, path := range []string{p.Temp, p.Dir} {
		if path != "" {
			failures = errors.Join(failures, os.RemoveAll(path))
		}
	}
	return failures
}

func SweepProfiles(root, tempRoot string) (int, error) {
	info, err := os.Lstat(root)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return 0, errProfileRoot
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, err
	}
	removed := 0
	var failures error
	for _, entry := range entries {
		if profileID.MatchString(entry.Name()) {
			if err := os.RemoveAll(profileTempPath(tempRoot, entry.Name())); err != nil {
				failures = errors.Join(failures, fmt.Errorf("assistant browser: sweep profile temp: %w", err))
			}
		}
		if err := os.RemoveAll(filepath.Join(root, entry.Name())); err != nil {
			failures = errors.Join(failures, fmt.Errorf("assistant browser: sweep profile: %w", err))
			continue
		}
		removed++
	}
	return removed, failures
}
