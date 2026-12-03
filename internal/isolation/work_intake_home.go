package isolation

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/example/app-runner/internal/claudelogin"
)

type WorkIntakeHome struct {
	Path      string
	LongLived bool
}

func WorkIntakeClaudeLongLived(status ClaudeLoginStatus, now time.Time) bool {
	return status.Source == ClaudeLoginFile && !status.HasRefresh && status.HasInferenceScope &&
		status.ExpiresAt.UnixMilli() > now.UnixMilli()
}

func PrepareWorkIntakeHome(stateDir, requestID, attemptID, provider string, environment []string, now time.Time) (WorkIntakeHome, error) {
	if provider != "claude" {
		path, err := PrepareHome(stateDir, requestID, attemptID, provider, environment)
		return WorkIntakeHome{Path: path}, err
	}
	configDir, err := HostClaudeConfigDir(environment)
	if err != nil {
		return WorkIntakeHome{}, err
	}
	credentialPath := filepath.Join(configDir, ".credentials.json")
	credentials, err := readPrivateCredential(credentialPath)
	if errors.Is(err, fs.ErrNotExist) {
		path, err := PrepareHome(stateDir, requestID, attemptID, provider, environment)
		return WorkIntakeHome{Path: path}, err
	}
	if err != nil {
		return WorkIntakeHome{}, fmt.Errorf("read the Claude login %s: %w", credentialPath, err)
	}
	login, err := claudelogin.ParseCredentials(credentials)
	if err != nil {
		return WorkIntakeHome{}, fmt.Errorf("the Claude login %s is unparsable", credentialPath)
	}
	if login.HasRefresh || !claudelogin.LongLivedReady(login, now) {
		path, err := PrepareHome(stateDir, requestID, attemptID, provider, environment)
		return WorkIntakeHome{Path: path}, err
	}
	narrowed, err := claudelogin.JobCredentials(credentials)
	if err != nil {
		return WorkIntakeHome{}, fmt.Errorf("the Claude login %s is unparsable", credentialPath)
	}
	homesRoot := filepath.Join(stateDir, "job-homes")
	if err := os.MkdirAll(homesRoot, 0o700); err != nil {
		return WorkIntakeHome{}, err
	}
	home, err := os.MkdirTemp(homesRoot, "home-*")
	if err != nil {
		return WorkIntakeHome{}, err
	}
	if err := writeJobHomeFile(filepath.Join(home, ".claude", ".credentials.json"), narrowed); err != nil {
		_ = os.RemoveAll(home)
		return WorkIntakeHome{}, fmt.Errorf("write the work intake Claude login: %w", err)
	}
	return WorkIntakeHome{Path: home, LongLived: true}, nil
}
