package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/example/app-runner/internal/apikey"
	"github.com/example/app-runner/internal/remoteconfig"
)

func saveClaudeStatusLocal(t *testing.T, stateDir string, local remoteconfig.Local) {
	t.Helper()
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	local.ControlPlaneURL = "wss://gateway.example.test/v1/runners/connect"
	local.StateDir = stateDir
	if err := remoteconfig.SaveFiles(stateDir, local, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
}

func statusLoginFile(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func statusLongLived(expires time.Time) string {
	return `{"claudeAiOauth":{"accessToken":"` + fakeSignInToken + `","expiresAt":` + strconv.FormatInt(expires.UnixMilli(), 10) + `,"scopes":["user:inference"],"subscriptionType":null}}`
}

func claudeStatusLines(lines []string) []string {
	var found []string
	for _, line := range lines {
		if strings.HasPrefix(line, "Claude login") {
			found = append(found, line)
		}
	}
	return found
}

func TestStatusReportShowsTheClaudeLogin(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	packagedHint := "renew it with: meltora-runner configure --sign-in --state-dir "
	for name, test := range map[string]struct {
		content string
		want    string
	}{
		"long-lived": {
			statusLongLived(now.Add(365 * 24 * time.Hour)),
			"Claude login: long-lived, expires on 2027-12-02 (in 365 days)",
		},
		"long-lived within 30 days": {
			statusLongLived(now.Add(30 * 24 * time.Hour)),
			"Claude login: long-lived, expires on 2027-01-01 (in 30 days); " + packagedHint,
		},
		"long-lived expired": {
			statusLongLived(now.Add(-time.Hour)),
			"Claude login: long-lived, expired on 2026-12-02; " + packagedHint,
		},
		"long-lived expires exactly now": {
			statusLongLived(now),
			"Claude login: long-lived, expired on 2026-12-02; " + packagedHint,
		},
		"refreshing": {
			fakeClaudeCredentials,
			"Claude login: refreshing; a long-lived login avoids refresh problems and allows parallel jobs; switch with: meltora-runner configure --sign-in --state-dir ",
		},
	} {
		t.Run(name, func(t *testing.T) {
			stateDir := filepath.Join(t.TempDir(), "state")
			loginDir := providerLoginDir(stateDir, "claude")
			saveClaudeStatusLocal(t, stateDir, remoteconfig.Local{ProviderEnvironment: map[string]map[string]string{"claude": {"CLAUDE_CONFIG_DIR": loginDir}}})
			statusLoginFile(t, loginDir, test.content)
			lines, err := statusReport(stateDir, now)
			if err != nil {
				t.Fatal(err)
			}
			found := claudeStatusLines(lines)
			if len(found) != 1 || !strings.HasPrefix(found[0], test.want) {
				t.Fatalf("Claude lines = %q, want prefix %q", found, test.want)
			}
			if strings.Contains(strings.Join(lines, "\n"), "sk-ant-") || strings.Contains(strings.Join(lines, "\n"), "fake-refresh") || strings.Contains(strings.Join(lines, "\n"), "subscription") {
				t.Fatalf("status leaked a value: %q", lines)
			}
		})
	}
}

func TestStatusReportHasNoClaudeLoginLineWithoutAFileLogin(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	keyFile := filepath.Join(t.TempDir(), "anthropic.key")
	for name, local := range map[string]func(loginDir string) remoteconfig.Local{
		"api key": func(loginDir string) remoteconfig.Local {
			return remoteconfig.Local{
				ProviderEnvironment: map[string]map[string]string{"claude": {"CLAUDE_CONFIG_DIR": loginDir}},
				ProviderAPIKeys:     map[string]apikey.Source{"claude": {File: keyFile}},
			}
		},
		"no login folder": func(string) remoteconfig.Local { return remoteconfig.Local{} },
		"keychain or no file": func(string) remoteconfig.Local {
			return remoteconfig.Local{ProviderEnvironment: map[string]map[string]string{"claude": {"CLAUDE_CONFIG_DIR": t.TempDir()}}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			stateDir := filepath.Join(t.TempDir(), "state")
			loginDir := providerLoginDir(stateDir, "claude")
			saveClaudeStatusLocal(t, stateDir, local(loginDir))
			statusLoginFile(t, loginDir, statusLongLived(now.Add(time.Hour)))
			lines, err := statusReport(stateDir, now)
			if err != nil {
				t.Fatal(err)
			}
			if found := claudeStatusLines(lines); len(found) != 0 {
				t.Fatalf("unexpected %q", found)
			}
		})
	}
}
