package main

import (
	"fmt"
	"time"

	"github.com/example/app-runner/internal/claudelogin"
	"github.com/example/app-runner/internal/remoteconfig"
)

const claudeLoginRenewalWarning = 30 * 24 * time.Hour

func claudeLoginStatusLine(stateDir string, local remoteconfig.Local, now time.Time) string {
	if _, apiKey := local.ProviderAPIKeys["claude"]; apiKey {
		return ""
	}
	dir := local.ProviderEnvironment["claude"]["CLAUDE_CONFIG_DIR"]
	if dir == "" {
		return ""
	}
	_, login, err := claudelogin.ReadLogin(dir)
	if err != nil {
		return ""
	}
	hint := stateDirSignInHint(stateDir)
	if claudelogin.Kind(login) == claudelogin.LoginKindRefreshing {
		return "Claude login: refreshing; a long-lived login avoids refresh problems and allows parallel jobs; switch with: " + hint
	}
	expires := time.UnixMilli(login.ExpiresAt).UTC()
	date := expires.Format(time.DateOnly)
	remaining := expires.Sub(now)
	switch {
	case remaining <= 0:
		return "Claude login: long-lived, expired on " + date + "; renew it with: " + hint
	case remaining <= claudeLoginRenewalWarning:
		return fmt.Sprintf("Claude login: long-lived, expires on %s (in %d days); renew it with: %s", date, int(remaining/(24*time.Hour)), hint)
	}
	return fmt.Sprintf("Claude login: long-lived, expires on %s (in %d days)", date, int(remaining/(24*time.Hour)))
}

func claudeLoginStatus(stateDir string, now time.Time) []string {
	local, err := remoteconfig.LoadLocal(stateDir)
	if err != nil {
		return nil
	}
	if line := claudeLoginStatusLine(stateDir, local, now); line != "" {
		return []string{line}
	}
	return nil
}
