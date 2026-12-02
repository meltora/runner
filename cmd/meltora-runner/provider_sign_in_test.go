package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/example/app-runner/internal/claudelogin"
	"github.com/example/app-runner/internal/isolation"
)

const fakeSignInToken = "sk-ant-oat01-FAKEsignin0123456789abcdefghijklmnopqrstuvwxyz"

func longLivedLogin(t *testing.T, expiresAt time.Time, scopes []string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"claudeAiOauth": map[string]any{
		"accessToken": fakeSignInToken,
		"expiresAt":   expiresAt.UnixMilli(),
		"scopes":      scopes,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestProviderSignInArgumentsRunTheSetupTokenHelperForClaude(t *testing.T) {
	t.Parallel()
	got := providerSignInArguments(providerSignIns["claude"], "job-image@sha256:abc", "/state/providers/claude", "1000:1000", "/usr/bin/meltora-runner")
	want := []string{
		"run", "--rm", "-it",
		"--network", "bridge",
		"--user", "1000:1000",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--read-only",
		"--tmpfs", "/tmp:rw,nosuid,nodev,size=64m",
		"--pids-limit", "256",
		"--memory", "1g",
		"--log-driver", "none",
		"--env", "HOME=/tmp",
		"--volume", "/state/providers/claude:/login",
		"--volume", "/usr/bin/meltora-runner:" + isolation.RunnerHelperBinary + ":ro",
		"--entrypoint", isolation.RunnerHelperBinary,
		"job-image@sha256:abc",
		"claude-setup-token",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("argv = %q\nwant %q", got, want)
	}
	for index, arg := range got {
		if (arg == "--env" || arg == "-e") && got[index+1] != "HOME=/tmp" {
			t.Fatalf("the sign-in passes %q into the container", got[index+1])
		}
		if strings.Contains(arg, "auth") && strings.Contains(arg, "login") {
			t.Fatalf("the Claude sign-in still runs claude auth login: %q", got)
		}
	}
	if !slices.Equal(claudeSetupTokenCommand, []string{"claude", "setup-token"}) {
		t.Fatalf("the helper runs %q", claudeSetupTokenCommand)
	}
}

func TestProviderSignInArgumentsKeepTheCodexDeviceLogin(t *testing.T) {
	t.Parallel()
	got := providerSignInArguments(providerSignIns["codex"], "job-image", "/state/providers/codex", "0:0", "/usr/bin/meltora-runner")
	want := []string{
		"run", "--rm", "-it",
		"--network", "bridge",
		"--user", "0:0",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--read-only",
		"--tmpfs", "/tmp:rw,nosuid,nodev,size=64m",
		"--pids-limit", "256",
		"--memory", "1g",
		"--env", "HOME=/tmp",
		"--env", "CODEX_HOME=/login",
		"--volume", "/state/providers/codex:/login",
		"--entrypoint", "codex",
		"job-image",
		"login", "--device-auth",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("argv = %q\nwant %q", got, want)
	}
}

func TestProviderLoginReadyForClaude(t *testing.T) {
	t.Parallel()
	now := time.Now()
	for name, test := range map[string]struct {
		content string
		want    bool
	}{
		"refreshing login":         {fakeClaudeCredentials, true},
		"long-lived login":         {longLivedLogin(t, now.Add(365*24*time.Hour), []string{claudelogin.InferenceScope}), true},
		"long-lived expired":       {longLivedLogin(t, now.Add(-time.Second), []string{claudelogin.InferenceScope}), false},
		"long-lived without scope": {longLivedLogin(t, now.Add(time.Hour), []string{"user:profile"}), false},
		"long-lived no scopes":     {`{"claudeAiOauth":{"accessToken":"` + fakeSignInToken + `","expiresAt":` + jsonMillis(now.Add(time.Hour)) + `}}`, false},
		"no access token":          {`{"claudeAiOauth":{"expiresAt":` + jsonMillis(now.Add(time.Hour)) + `,"scopes":["user:inference"]}}`, false},
		"not json":                 {`not json`, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(test.content), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := providerLoginReady("claude", dir); got != test.want {
				t.Fatalf("providerLoginReady = %v, want %v", got, test.want)
			}
		})
	}
	if providerLoginReady("claude", t.TempDir()) || providerLoginReady("claude", "") {
		t.Fatal("an empty login folder is ready")
	}
}

func jsonMillis(at time.Time) string {
	raw, _ := json.Marshal(at.UnixMilli())
	return string(raw)
}
