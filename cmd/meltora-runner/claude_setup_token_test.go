//go:build linux

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/example/app-runner/internal/claudelogin"
)

const fakeSetupTokenValue = "sk-ant-oat01-FAKE0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJ_-0123456789KLMNOPQRSTUVWXYZ0123456789abcdef"

var fakeSetupTokenNow = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

func fakeSetupTokenScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\n" +
		"test \"$1\" = setup-token || exit 7\n" +
		"test -t 0 || { echo not-a-terminal; exit 9; }\n" +
		"printf 'home=%s config=%s\\r\\n' \"$HOME\" \"$CLAUDE_CONFIG_DIR\"\n" +
		"printf 'Paste code here if prompted > '\n" +
		"read code\n" +
		"printf 'code-length=%s\\r\\n' \"${#code}\"\n" +
		body
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func fakeTokenFrame(token string) string {
	return "printf '\\033[32m\\342\\234\\223 Long-lived authentication token created\\033[39m\\r\\n\\r\\n'\n" +
		"printf 'Your OAuth token (valid for 1 year):\\r\\n\\r\\n'\n" +
		"printf '\\033[33m%s\\033[39m\\r\\n' '" + token[:min(60, len(token))] + "'\n" +
		"printf '\\033[33m%s\\033[39m\\r\\n\\r\\n' '" + token[min(60, len(token)):] + "'\n" +
		"printf 'Store this token securely. You won'\\''t be able to see it again.\\r\\n'\n" +
		"printf 'Use this token by setting: export CLAUDE_CODE_OAUTH_TOKEN=<token>\\r\\n'\n"
}

type setupTokenHarness struct {
	loginDir string
	scratch  string
	stdout   bytes.Buffer
	stderr   bytes.Buffer
	signals  chan os.Signal
}

func newSetupTokenHarness(t *testing.T) *setupTokenHarness {
	t.Helper()
	loginDir := filepath.Join(t.TempDir(), "login")
	if err := os.Mkdir(loginDir, 0o700); err != nil {
		t.Fatal(err)
	}
	return &setupTokenHarness{loginDir: loginDir, scratch: t.TempDir(), signals: make(chan os.Signal, 1)}
}

func (h *setupTokenHarness) run(t *testing.T, script string, deadline time.Duration, args ...string) int {
	t.Helper()
	command := []string{"/bin/sh", script, "setup-token"}
	if filepath.Base(script) == "missing-claude" {
		command = []string{script, "setup-token"}
	}
	return runClaudeSetupToken(args, setupTokenDependencies{
		command:    command,
		loginDir:   h.loginDir,
		scratchDir: h.scratch,
		stdin:      strings.NewReader("fake-authorization-code\n"),
		stdout:     &h.stdout,
		stderr:     &h.stderr,
		now:        func() time.Time { return fakeSetupTokenNow },
		deadline:   deadline,
		signals:    h.signals,
	})
}

func (h *setupTokenHarness) assertNothingLeaked(t *testing.T) {
	t.Helper()
	for name, output := range map[string]string{"stdout": h.stdout.String(), "stderr": h.stderr.String()} {
		if strings.Contains(output, "sk-ant-") || strings.Contains(output, "FAKE0123") {
			t.Fatalf("%s carries secret material: %q", name, output)
		}
	}
}

func (h *setupTokenHarness) assertNoLogin(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(h.loginDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() == ".credentials.json" || strings.HasPrefix(entry.Name(), ".tmp-") {
			t.Fatalf("the failed sign-in left %s", entry.Name())
		}
	}
}

func TestClaudeSetupTokenWritesTheLongLivedLogin(t *testing.T) {
	t.Parallel()
	h := newSetupTokenHarness(t)
	if err := os.WriteFile(filepath.Join(h.loginDir, ".credentials.json"), []byte(fakeClaudeCredentials), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.loginDir, ".claude.json"), []byte(`{"kept":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	script := fakeSetupTokenScript(t, fakeTokenFrame(fakeSetupTokenValue)+"sleep 30\n")
	started := time.Now()
	if code := h.run(t, script, time.Minute); code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, h.stdout.String(), h.stderr.String())
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Fatalf("the helper waited %s for Claude Code to exit", elapsed)
	}
	h.assertNothingLeaked(t)
	if !strings.Contains(h.stdout.String(), "Paste code here") || !strings.Contains(h.stdout.String(), "code-length=23") {
		t.Fatalf("stdout %q does not show the sign-in screen or the pasted code did not arrive", h.stdout.String())
	}
	if !strings.Contains(h.stdout.String(), "home="+h.scratch+" config="+filepath.Join(h.scratch, "claude-setup")) {
		t.Fatalf("Claude Code did not run with the scratch home: %q", h.stdout.String())
	}
	if !strings.Contains(h.stdout.String(), "Long-lived Claude login saved") {
		t.Fatalf("stdout %q has no success line", h.stdout.String())
	}
	info, err := os.Stat(filepath.Join(h.loginDir, ".credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", info.Mode().Perm())
	}
	got, err := os.ReadFile(filepath.Join(h.loginDir, ".credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := claudelogin.LongLivedCredentials(fakeSetupTokenValue, fakeSetupTokenNow)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("credentials = %q, want %q", got, want)
	}
	kept, err := os.ReadFile(filepath.Join(h.loginDir, ".claude.json"))
	if err != nil || string(kept) != `{"kept":true}` {
		t.Fatalf(".claude.json = %q, %v", kept, err)
	}
}

func fakeColumnMovesTokenFrame(token string) string {
	return "printf '\\033[?2026h\\033[2K\\r\\n\\033[2K\\033[1G\\342\\234\\223\\033[3GLong-lived\\033[14Gauthentication\\033[29Gtoken\\033[35Gcreated\\r\\n'\n" +
		"printf '\\033[2K\\r\\n\\033[2K\\033[1GYour\\033[6GOAuth\\033[12Gtoken\\033[18G(valid\\033[25Gfor\\033[29G1\\033[31Gyear):\\r\\n\\033[2K\\r\\n'\n" +
		"printf '\\033[2K\\033[41G%s\\033[1G%s\\r\\n' '" + token[40:80] + "' '" + token[:40] + "'\n" +
		"printf '\\033[2K%s\\r\\n\\033[2K\\r\\n' '" + token[80:] + "'\n" +
		"printf '\\033[2K\\033[1GStore\\033[7Gthis\\033[12Gtoken\\033[18Gsecurely.\\r\\n\\033[?2026l'\n"
}

func TestClaudeSetupTokenReadsAFrameDrawnWithColumnMoves(t *testing.T) {
	t.Parallel()
	h := newSetupTokenHarness(t)
	script := fakeSetupTokenScript(t, fakeColumnMovesTokenFrame(fakeSetupTokenValue)+"sleep 30\n")
	if code := h.run(t, script, time.Minute); code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, h.stdout.String(), h.stderr.String())
	}
	h.assertNothingLeaked(t)
	got, err := os.ReadFile(filepath.Join(h.loginDir, ".credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := claudelogin.LongLivedCredentials(fakeSetupTokenValue, fakeSetupTokenNow)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("the saved login does not hold the token the frame showed")
	}
}

func TestClaudeSetupTokenResetsTheTerminalColourBeforeItsFinalLine(t *testing.T) {
	t.Parallel()
	h := newSetupTokenHarness(t)
	script := fakeSetupTokenScript(t, fakeTokenFrame(fakeSetupTokenValue)+"sleep 30\n")
	if code := h.run(t, script, time.Minute); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, h.stderr.String())
	}
	h.assertNothingLeaked(t)
	output := h.stdout.String()
	colour := strings.LastIndex(output, "\x1b[32m")
	reset := strings.LastIndex(output, "\x1b[0m")
	success := strings.Index(output, claudeSetupTokenSuccess)
	if colour < 0 || reset < colour || success < reset {
		t.Fatalf("stdout %q does not reset the forwarded colour before the success line", output)
	}
}

func TestClaudeSetupTokenResetsTheTerminalColourBeforeAFailureLine(t *testing.T) {
	t.Parallel()
	h := newSetupTokenHarness(t)
	script := fakeSetupTokenScript(t, "printf '\\033[33mworking\\r\\n'\nexit 3\n")
	if code := h.run(t, script, time.Minute); code != 1 {
		t.Fatalf("exit %d, stderr %q", code, h.stderr.String())
	}
	h.assertNothingLeaked(t)
	output := h.stdout.String()
	if colour, reset := strings.LastIndex(output, "\x1b[33m"), strings.LastIndex(output, "\x1b[0m"); colour < 0 || reset < colour {
		t.Fatalf("stdout %q does not reset the forwarded colour", output)
	}
}

func TestClaudeSetupTokenAcceptsATokenShownJustBeforeClaudeExits(t *testing.T) {
	t.Parallel()
	h := newSetupTokenHarness(t)
	script := fakeSetupTokenScript(t, fakeTokenFrame(fakeSetupTokenValue)+"exit 0\n")
	if code := h.run(t, script, time.Minute); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, h.stderr.String())
	}
	h.assertNothingLeaked(t)
	if _, err := os.Stat(filepath.Join(h.loginDir, ".credentials.json")); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeSetupTokenFailuresWriteNothing(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		body     string
		deadline time.Duration
		args     []string
		signal   bool
		reason   string
	}{
		"arguments":            {body: "exit 0\n", deadline: time.Minute, args: []string{"--extra"}, reason: "takes no arguments"},
		"claude exits early":   {body: "printf 'OAuth error: request failed\\r\\n'\nexit 1\n", deadline: time.Minute, reason: "ended without a long-lived token"},
		"no store line":        {body: "printf 'Long-lived authentication token created\\r\\nYour OAuth token (valid for 1 year):\\r\\n'\nexit 0\n", deadline: time.Minute, reason: "ended without a long-lived token"},
		"token in a bad form":  {body: fakeTokenFrame("sk-ant-oat01-FAKE012345 6789abcdefghijklmnopqrstuvwxyz0123456789abcdefghijklmnop") + "exit 0\n", deadline: time.Minute, reason: "unexpected form"},
		"deadline passes":      {body: "sleep 30\n", deadline: 500 * time.Millisecond, reason: "took too long"},
		"signal cancels it":    {body: "sleep 30\n", deadline: time.Minute, signal: true, reason: "cancelled"},
		"claude not installed": {deadline: time.Minute, reason: "could not start"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newSetupTokenHarness(t)
			script := filepath.Join(t.TempDir(), "missing-claude")
			if test.body != "" {
				script = fakeSetupTokenScript(t, test.body)
			}
			if test.signal {
				go func() {
					time.Sleep(300 * time.Millisecond)
					h.signals <- os.Interrupt
				}()
			}
			started := time.Now()
			if code := h.run(t, script, test.deadline, test.args...); code == 0 {
				t.Fatalf("exit 0, stdout %q", h.stdout.String())
			}
			if elapsed := time.Since(started); elapsed > 15*time.Second {
				t.Fatalf("the failure took %s", elapsed)
			}
			if !strings.Contains(h.stderr.String(), test.reason) {
				t.Fatalf("stderr %q, want %q", h.stderr.String(), test.reason)
			}
			h.assertNothingLeaked(t)
			h.assertNoLogin(t)
		})
	}
}

func TestClaudeSetupTokenKeepsAnExistingLoginOnFailure(t *testing.T) {
	t.Parallel()
	h := newSetupTokenHarness(t)
	path := filepath.Join(h.loginDir, ".credentials.json")
	if err := os.WriteFile(path, []byte(fakeClaudeCredentials), 0o600); err != nil {
		t.Fatal(err)
	}
	script := fakeSetupTokenScript(t, "exit 1\n")
	if code := h.run(t, script, time.Minute); code == 0 {
		t.Fatal("exit 0")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != fakeClaudeCredentials {
		t.Fatalf("existing login = %q, %v", got, err)
	}
}
