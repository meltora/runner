package main

import (
	"context"
	"io"
	"net/http"
	"testing"
)

func TestConfigureKeepsTheLocalPreviewBlueprintDraftOption(t *testing.T) {
	h := newConfigureHarness(t)
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	if h.local(t).PreviewBlueprintDraft.Enabled {
		t.Fatal("preview blueprint draft is on by default")
	}
	appendToLocalFile(t, h.stateDir, "preview_blueprint_draft:\n    enabled: true\n")
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	if !h.local(t).PreviewBlueprintDraft.Enabled {
		t.Fatal("configure dropped the saved preview blueprint draft option")
	}
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	cfg, err := loadStateDirConfiguration(context.Background(), h.stateDir, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.PreviewBlueprintDraft.Enabled {
		t.Fatal("start did not carry the local preview blueprint draft option")
	}
}
