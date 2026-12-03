package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/apikey"
	"github.com/example/app-runner/internal/config"
)

func TestConfigureSupervisorFlagSavesKeepsAndResetsTheSupervisor(t *testing.T) {
	h := newConfigureHarness(t)
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive", "--supervisor", "herdr"); err != nil {
		t.Fatal(err)
	}
	if got := h.local(t).Supervisor; got != "herdr" {
		t.Fatalf("supervisor = %q", got)
	}
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive", "--no-herdr"); err != nil {
		t.Fatal(err)
	}
	if got := h.local(t).Supervisor; got != "herdr" {
		t.Fatalf("a later configure dropped the saved supervisor: %q", got)
	}
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive", "--remove-herdr"); err != nil {
		t.Fatal(err)
	}
	if got := h.local(t).Supervisor; got != "" {
		t.Fatalf("--remove-herdr left supervisor %q", got)
	}
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive", "--supervisor", "tmux"); err != nil {
		t.Fatal(err)
	}
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive", "--supervisor", "auto"); err != nil {
		t.Fatal(err)
	}
	if got := h.local(t).Supervisor; got != "" {
		t.Fatalf("--supervisor auto saved %q", got)
	}
}

func TestConfigureRemoveHerdrKeepsAnotherSupervisor(t *testing.T) {
	h := newConfigureHarness(t)
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive", "--supervisor", "tmux"); err != nil {
		t.Fatal(err)
	}
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive", "--remove-herdr"); err != nil {
		t.Fatal(err)
	}
	if got := h.local(t).Supervisor; got != "tmux" {
		t.Fatalf("supervisor = %q", got)
	}
}

func TestConfigureSupervisorFlagValidation(t *testing.T) {
	for name, args := range map[string][]string{
		"unknown value":       {"--supervisor", "screen"},
		"empty value":         {"--supervisor", ""},
		"twice":               {"--supervisor", "herdr", "--supervisor", "tmux"},
		"remove and select":   {"--remove-herdr", "--supervisor", "herdr"},
		"remove and no-herdr": {"--remove-herdr", "--no-herdr"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseConfigureFlags(args); err == nil {
				t.Fatal("flags were accepted")
			}
		})
	}
	opts, err := parseConfigureFlags([]string{"--no-herdr", "--supervisor", "direct"})
	if err != nil || !opts.noHerdr || opts.supervisor != "direct" {
		t.Fatalf("opts = %+v, %v", opts, err)
	}
}

func TestDoctorOptionsCarryTheSupervisor(t *testing.T) {
	cfg := config.Default()
	cfg.Supervisor = "herdr"
	if opts := loadedConfigurationDoctorOptions(cfg); opts.Supervisor != "herdr" || opts.ProviderAPIKeys {
		t.Fatalf("supervisor = %q, api keys = %v", opts.Supervisor, opts.ProviderAPIKeys)
	}
	cfg.ProviderAPIKeys = map[string]apikey.Source{"codex": {Env: "RUNNER_OPENAI_KEY"}}
	if opts := loadedConfigurationDoctorOptions(cfg); !opts.ProviderAPIKeys {
		t.Fatal("the doctor was not told about the API key")
	}
}

func TestConfigureHelpNamesTheSupervisorFlags(t *testing.T) {
	var usage strings.Builder
	writeUsage(&usage)
	for _, flag := range []string{"--supervisor auto|herdr|tmux|direct", "--no-herdr", "--remove-herdr"} {
		if !strings.Contains(usage.String(), flag) {
			t.Fatalf("usage lacks %s:\n%s", flag, usage.String())
		}
	}
}
