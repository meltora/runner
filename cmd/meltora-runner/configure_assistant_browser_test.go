package main

import (
	"context"
	"io"
	"net/http"
	"testing"
)

func TestConfigureKeepsTheLocalAssistantBrowserOption(t *testing.T) {
	h := newConfigureHarness(t)
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	if h.local(t).AssistantBrowser.Enabled {
		t.Fatal("assistant browser is on by default")
	}
	appendToLocalFile(t, h.stateDir, "assistant_browser:\n    enabled: true\n    chromium_path: /usr/bin/chromium\n    max_sessions: 2\n")
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	saved := h.local(t).AssistantBrowser
	if !saved.Enabled || saved.ChromiumPath != "/usr/bin/chromium" || saved.MaxSessions != 2 {
		t.Fatalf("configure dropped the saved assistant browser option: %+v", saved)
	}
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	cfg, err := loadStateDirConfiguration(context.Background(), h.stateDir, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AssistantBrowser.Enabled || cfg.AssistantBrowser.MaxSessions != 2 {
		t.Fatalf("start did not carry the local assistant browser option: %+v", cfg.AssistantBrowser)
	}
}
