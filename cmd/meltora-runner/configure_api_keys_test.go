package main

import (
	"net/http"
	"testing"

	"github.com/example/app-runner/internal/apikey"
	"github.com/example/app-runner/internal/remoteconfig"
)

func TestConfigureKeepsSavedProviderAPIKeys(t *testing.T) {
	h := newConfigureHarness(t)
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	local := h.local(t)
	local.ProviderAPIKeys = map[string]apikey.Source{"claude": {Env: "RUNNER_ANTHROPIC_KEY"}}
	remote, err := remoteconfig.LoadCachedDelivery(h.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := remoteconfig.SaveFiles(h.stateDir, local, remote); err != nil {
		t.Fatal(err)
	}
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	got := h.local(t).ProviderAPIKeys
	if len(got) != 1 || got["claude"] != (apikey.Source{Env: "RUNNER_ANTHROPIC_KEY"}) {
		t.Fatalf("a later configure changed the saved API keys: %v", got)
	}
}
