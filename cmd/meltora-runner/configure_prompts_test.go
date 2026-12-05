package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/example/app-runner/internal/claudelogin"
)

const savedEnvironmentValue = "/home/runner/.claude-private-account"

const fakeClaudeCredentials = `{"claudeAiOauth":{"accessToken":"access","refreshToken":"refresh","expiresAt":100}}`

func configureDeliveryForProvider(t *testing.T, runnerID, provider, isolation string) []byte {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal(configureDelivery(t, runnerID, isolation), &document); err != nil {
		t.Fatal(err)
	}
	document["config"].(map[string]any)["provider"] = provider
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func executableFile(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeFakeLogin(t *testing.T, provider, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	name, content := ".credentials.json", longLivedLogin(t, time.Now().Add(claudelogin.LongLivedLifetime), []string{claudelogin.InferenceScope})
	if provider == "codex" {
		name, content = "auth.json", `{"tokens":{"refresh_token":"refresh"}}`
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

type fakeSignIn struct {
	t        *testing.T
	requests []providerSignInRequest
	err      error
	noLogin  bool
}

func (f *fakeSignIn) run(request providerSignInRequest) error {
	f.requests = append(f.requests, request)
	if f.err != nil {
		return f.err
	}
	if !f.noLogin {
		writeFakeLogin(f.t, request.provider, request.loginDir)
	}
	return nil
}

func TestProviderDisplayNamesFallBackToTheID(t *testing.T) {
	for id, want := range map[string]string{"codex": "Codex", "claude": "Claude Code", "opencode": "OpenCode", "hermes": "hermes"} {
		if got := providerDisplayName(id); got != want {
			t.Fatalf("%s = %q, want %q", id, got, want)
		}
	}
}

func TestConfigureNamesTheProviderInSummaryAndPrompts(t *testing.T) {
	for _, tc := range []struct {
		provider string
		want     []string
	}{
		{"claude", []string{"Provider: Claude Code", "Where is Claude Code installed? Press Enter to find it automatically (recommended): "}},
		{"codex", []string{"Provider: Codex", "Where is Codex installed? Press Enter to find it automatically (recommended): "}},
		{"opencode", []string{"Provider: OpenCode", "Where is OpenCode installed? Press Enter to find it automatically (recommended): "}},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			h := newConfigureHarness(t)
			h.respond(http.StatusOK, configureDeliveryForProvider(t, h.runnerID, tc.provider, "direct"))
			if err := h.run("\ndirect\n", true); err != nil {
				t.Fatal(err)
			}
			out := h.output.String()
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Fatalf("output missing %q:\n%s", want, out)
				}
			}
			if strings.Contains(out, "Provider: "+tc.provider+"\n") {
				t.Fatalf("output used the raw provider id:\n%s", out)
			}
		})
	}
}

func TestConfigureDockerIsolationAsksForNoProgramPath(t *testing.T) {
	h := newConfigureHarness(t)
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", true); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(h.output.String(), "Where is") {
		t.Fatalf("asked for a program path under docker isolation:\n%s", h.output.String())
	}
}

func TestConfigureBinaryPromptKeepsClearsAndReplacesTheSavedPath(t *testing.T) {
	saved := executableFile(t, "claude")
	replacement := executableFile(t, "claude-next")
	for _, tc := range []struct {
		name, answer, want string
		fails              bool
	}{
		{name: "keep", answer: "", want: saved},
		{name: "clear", answer: "-", want: ""},
		{name: "replace", answer: replacement, want: replacement},
		{name: "invalid", answer: "relative/claude", fails: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newConfigureHarness(t)
			h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "direct"))
			if err := h.run("", false, "--non-interactive", "--acknowledge-direct", "--provider-binary", saved); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(filepath.Join(h.stateDir, "runner.local.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			h.output.Reset()
			err = h.run(tc.answer+"\n", true)
			if !strings.Contains(h.output.String(), "Where is Claude Code installed? [current: "+saved+"] Press Enter to keep it, or type - to find it automatically: ") {
				t.Fatalf("prompt:\n%s", h.output.String())
			}
			if strings.Contains(h.output.String(), "not an executable file") {
				t.Fatalf("valid binary reported missing:\n%s", h.output.String())
			}
			if tc.fails {
				if err == nil || !strings.Contains(err.Error(), "the Claude Code program path must start with /") {
					t.Fatalf("err = %v", err)
				}
				after, readErr := os.ReadFile(filepath.Join(h.stateDir, "runner.local.yaml"))
				if readErr != nil || string(after) != string(before) {
					t.Fatalf("local settings changed after a failed configure: %v", readErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			binary, ok := h.local(t).ProviderBinaries["claude"]
			if binary != tc.want || ok != (tc.want != "") {
				t.Fatalf("binary = %q present=%v, want %q", binary, ok, tc.want)
			}
		})
	}
}

func TestConfigureBinaryPromptReportsAMissingSavedBinaryBeforeAsking(t *testing.T) {
	h := newConfigureHarness(t)
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "direct"))
	missing := filepath.Join(t.TempDir(), "removed-claude")
	if err := h.run("", false, "--non-interactive", "--acknowledge-direct", "--provider-binary", missing); err != nil {
		t.Fatal(err)
	}
	h.output.Reset()
	if err := h.run("\n", true); err != nil {
		t.Fatal(err)
	}
	out := h.output.String()
	notice := "The saved Claude Code program " + missing + " is not an executable file."
	prompt := "Where is Claude Code installed? [current: " + missing + "]"
	if !strings.Contains(out, notice) || strings.Index(out, notice) > strings.Index(out, prompt) {
		t.Fatalf("output:\n%s", out)
	}
	directory := t.TempDir()
	if err := h.run("", false, "--non-interactive", "--provider-binary", directory); err != nil {
		t.Fatal(err)
	}
	h.output.Reset()
	if err := h.run("\n", true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.output.String(), "The saved Claude Code program "+directory+" is not an executable file.") {
		t.Fatalf("directory accepted as binary:\n%s", h.output.String())
	}
}

func TestConfigureDefaultsTheLoginFolderToTheStateDir(t *testing.T) {
	for _, tc := range []struct{ provider, variable string }{{"claude", "CLAUDE_CONFIG_DIR"}, {"codex", "CODEX_HOME"}} {
		t.Run(tc.provider, func(t *testing.T) {
			h := newConfigureHarness(t)
			h.respond(http.StatusOK, configureDeliveryForProvider(t, h.runnerID, tc.provider, "docker"))
			if err := h.run("", false, "--non-interactive"); err != nil {
				t.Fatal(err)
			}
			if got := h.local(t).ProviderEnvironment[tc.provider][tc.variable]; got != filepath.Join(h.stateDir, "providers", tc.provider) {
				t.Fatalf("%s = %q", tc.variable, got)
			}
		})
	}
}

func TestConfigureOpenCodeGetsNoLoginFolder(t *testing.T) {
	h := newConfigureHarness(t)
	h.respond(http.StatusOK, configureDeliveryForProvider(t, h.runnerID, "opencode", "docker"))
	if err := h.run("", false, "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	if _, ok := h.local(t).ProviderEnvironment["opencode"]; ok {
		t.Fatal("opencode received a login folder")
	}
	if strings.Contains(h.output.String(), "Sign in") {
		t.Fatalf("offered a sign-in for opencode:\n%s", h.output.String())
	}
}

func TestConfigureKeepsASavedProviderEnvironment(t *testing.T) {
	h := newConfigureHarness(t)
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive", "--provider-env", "CLAUDE_CONFIG_DIR="+savedEnvironmentValue); err != nil {
		t.Fatal(err)
	}
	h.output.Reset()
	if err := h.run("", true); err != nil {
		t.Fatal(err)
	}
	if got := h.local(t).ProviderEnvironment["claude"]["CLAUDE_CONFIG_DIR"]; got != savedEnvironmentValue {
		t.Fatalf("CLAUDE_CONFIG_DIR = %q", got)
	}
	if strings.Contains(h.output.String(), "CLAUDE_CONFIG_DIR for") {
		t.Fatalf("asked for the provider environment:\n%s", h.output.String())
	}
}

func TestConfigureFlagsOverrideSavedLocalValuesWithoutPrompting(t *testing.T) {
	h := newConfigureHarness(t)
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "direct"))
	saved := executableFile(t, "claude")
	if err := h.run("", false, "--non-interactive", "--acknowledge-direct", "--provider-binary", saved, "--provider-env", "CLAUDE_CONFIG_DIR="+savedEnvironmentValue); err != nil {
		t.Fatal(err)
	}
	replacement := executableFile(t, "claude-next")
	h.output.Reset()
	if err := h.run("", true, "--provider-binary", replacement, "--provider-env", "CLAUDE_CONFIG_DIR=/home/runner/.claude-flag"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(h.output.String(), "Where is") {
		t.Fatalf("prompted despite flags:\n%s", h.output.String())
	}
	local := h.local(t)
	if local.ProviderBinaries["claude"] != replacement || local.ProviderEnvironment["claude"]["CLAUDE_CONFIG_DIR"] != "/home/runner/.claude-flag" {
		t.Fatalf("local = %+v", local)
	}
}

func TestConfigureOffersTheSignInAndStoresTheLoginInTheStateDir(t *testing.T) {
	h := newConfigureHarness(t)
	fake := &fakeSignIn{t: t}
	h.signIn = fake.run
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("\n", true); err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 1 {
		t.Fatalf("sign-in ran %d times", len(fake.requests))
	}
	request := fake.requests[0]
	if request.provider != "claude" || request.image != configureJobImage || request.loginDir != providerLoginDir(h.stateDir, "claude") {
		t.Fatalf("request = %+v", request)
	}
	out := h.output.String()
	for _, want := range []string{
		"The runner uses its own Claude Code login. Sign in with the Claude account whose subscription should pay for this runner's jobs; this does not touch your own Claude Code login on this computer.",
		"Sign in to Claude Code now? [Y/n] (Enter means yes): ",
		"Starting a short-lived container from the job image",
		"paste the code you get back here",
		"Signed in to Claude Code. The login is stored in " + request.loginDir,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "refresh") || strings.Contains(out, "access\"") {
		t.Fatalf("output leaked the login:\n%s", out)
	}
}

func TestConfigureSignInCanBeSkipped(t *testing.T) {
	h := newConfigureHarness(t)
	fake := &fakeSignIn{t: t}
	h.signIn = fake.run
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("n\n", true); err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 0 {
		t.Fatal("sign-in ran after the user said no")
	}
	if !strings.Contains(h.output.String(), "Skipped. Jobs cannot use Claude Code until you sign in with: meltora-runner configure --sign-in --state-dir") {
		t.Fatalf("output:\n%s", h.output.String())
	}
}

func TestConfigureSkipsTheSignInWhenTheRunnerIsAlreadySignedIn(t *testing.T) {
	h := newConfigureHarness(t)
	fake := &fakeSignIn{t: t}
	h.signIn = fake.run
	writeFakeLogin(t, "claude", providerLoginDir(h.stateDir, "claude"))
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", true); err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 0 {
		t.Fatal("sign-in ran for a runner that is signed in")
	}
	if !strings.Contains(h.output.String(), "Claude Code: signed in with the runner's own login.") {
		t.Fatalf("output:\n%s", h.output.String())
	}
	if err := h.run("", true, "--sign-in"); err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 1 {
		t.Fatal("--sign-in did not run the sign-in again")
	}
}

func TestStateDirSignInHintForDoctor(t *testing.T) {
	t.Parallel()
	for stateDir, want := range map[string]string{
		packagedStateDir:     "sudo meltora-runner configure --sign-in",
		"/srv/runner state":  "meltora-runner configure --sign-in --state-dir '/srv/runner state'",
		"/home/o/it's-state": `meltora-runner configure --sign-in --state-dir '/home/o/it'\''s-state'`,
		"":                   "meltora-runner configure --sign-in",
	} {
		if got := stateDirSignInHint(stateDir); got != want {
			t.Fatalf("stateDirSignInHint(%q) = %q, want %q", stateDir, got, want)
		}
	}
}

func writeRefreshingLogin(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".credentials.json")
	if err := os.WriteFile(path, []byte(fakeClaudeCredentials), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConfigureOffersALongLivedLoginOverARefreshingLogin(t *testing.T) {
	h := newConfigureHarness(t)
	fake := &fakeSignIn{t: t}
	h.signIn = fake.run
	loginDir := providerLoginDir(h.stateDir, "claude")
	path := writeRefreshingLogin(t, loginDir)
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))

	if err := h.run("", false, "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 0 {
		t.Fatal("a non-interactive configure ran the sign-in")
	}
	if !strings.Contains(h.output.String(), "Claude Code: signed in with a refreshing login. A long-lived login avoids refresh problems and allows parallel jobs; switch with: meltora-runner configure --sign-in --state-dir") {
		t.Fatalf("output:\n%s", h.output.String())
	}

	h.output.Reset()
	if err := h.run("n\n", true); err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 0 {
		t.Fatal("the sign-in ran after the user said no")
	}
	for _, want := range []string{"Switch to a long-lived login now? [Y/n] (Enter means yes): ", "Kept the refreshing login. Switch later with: meltora-runner configure --sign-in --state-dir"} {
		if !strings.Contains(h.output.String(), want) {
			t.Fatalf("output missing %q:\n%s", want, h.output.String())
		}
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != fakeClaudeCredentials {
		t.Fatalf("the refreshing login changed: %q %v", got, err)
	}

	h.output.Reset()
	if err := h.run("\n", true); err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 1 || fake.requests[0].provider != "claude" {
		t.Fatalf("requests = %+v", fake.requests)
	}
	if !claudeLoginLongLived(loginDir) || claudeLoginRefreshing(loginDir) {
		t.Fatal("the sign-in did not leave a long-lived login")
	}
	if !strings.Contains(h.output.String(), "Signed in to Claude Code.") {
		t.Fatalf("output:\n%s", h.output.String())
	}
}

func TestConfigureReportsASignInThatLeftTheRefreshingLogin(t *testing.T) {
	h := newConfigureHarness(t)
	fake := &fakeSignIn{t: t, noLogin: true}
	h.signIn = fake.run
	writeRefreshingLogin(t, providerLoginDir(h.stateDir, "claude"))
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	err := h.run("", true, "--sign-in")
	if err == nil || !strings.Contains(err.Error(), "finished without a usable login; try again with: meltora-runner configure --sign-in --state-dir") {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigureSignInRejectsNonInteractive(t *testing.T) {
	h := newConfigureHarness(t)
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive", "--sign-in"); err == nil || !strings.Contains(err.Error(), "--sign-in needs a terminal") {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigureReportsAFailedSignInAfterSaving(t *testing.T) {
	for name, fake := range map[string]*fakeSignIn{
		"error":    {err: errors.New("the Claude Code sign-in did not finish: exit status 1")},
		"no login": {noLogin: true},
	} {
		t.Run(name, func(t *testing.T) {
			h := newConfigureHarness(t)
			fake.t = t
			h.signIn = fake.run
			h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
			err := h.run("\n", true)
			if err == nil || !strings.Contains(err.Error(), "try again with: meltora-runner configure --sign-in --state-dir") {
				t.Fatalf("err = %v", err)
			}
			if h.local(t).ProviderEnvironment["claude"]["CLAUDE_CONFIG_DIR"] == "" {
				t.Fatal("configuration was not saved before the sign-in")
			}
		})
	}
}

func TestConfigureRunsDoctorBeforeTheStartHint(t *testing.T) {
	h := newConfigureHarness(t)
	var checked []string
	h.doctor = func(stateDir string) error {
		checked = append(checked, stateDir)
		return nil
	}
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	out := h.output.String()
	if len(checked) != 1 || checked[0] != h.stateDir || strings.Index(out, "Checking this host") > strings.Index(out, "Start the runner with") {
		t.Fatalf("checked=%v output:\n%s", checked, out)
	}
	h.doctor = func(string) error { return errors.New("exit status 1") }
	h.output.Reset()
	err := h.run("", false, "--non-interactive")
	if err == nil || !strings.Contains(err.Error(), "the configuration is saved, but a check failed; fix it, then run meltora-runner doctor --state-dir") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(h.output.String(), "Start the runner with") {
		t.Fatalf("start hint after a failed check:\n%s", h.output.String())
	}
}

func TestConfigureNoDoctorSavesWithoutCheckingTheHost(t *testing.T) {
	h := newConfigureHarness(t)
	checked := 0
	h.doctor = func(string) error {
		checked++
		return errors.New("exit status 1")
	}
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive", "--no-doctor"); err != nil {
		t.Fatal(err)
	}
	out := h.output.String()
	if checked != 0 || strings.Contains(out, "Checking this host") {
		t.Fatalf("checked=%d output:\n%s", checked, out)
	}
	if !strings.Contains(out, "Host checks skipped (--no-doctor); run meltora-runner doctor --state-dir") || !strings.Contains(out, "Start the runner with") {
		t.Fatalf("output:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(h.stateDir, "runner.local.yaml")); err != nil {
		t.Fatalf("configuration was not saved: %v", err)
	}
	h.output.Reset()
	if err := h.run("", false, "--non-interactive"); err == nil || checked != 1 {
		t.Fatalf("default path err=%v checked=%d", err, checked)
	}
}

func TestConfigureParsesNoDoctor(t *testing.T) {
	opts, err := parseConfigureFlags([]string{"--no-doctor"})
	if err != nil || !opts.noDoctor {
		t.Fatalf("opts=%+v err=%v", opts, err)
	}
}

func TestConfigureHintsUseSudoForThePackagedStateDir(t *testing.T) {
	opts := configureOptions{stateDir: packagedStateDir}
	if startHint(opts) != "sudo meltora-runner start" || doctorHint(opts) != "sudo meltora-runner doctor" || signInHint(opts) != "sudo meltora-runner configure --sign-in" {
		t.Fatalf("hints = %q %q %q", startHint(opts), doctorHint(opts), signInHint(opts))
	}
}
