package daemon

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/previewhost"
)

func deployPreviewWithOutcome(t *testing.T, outcome v1.PreviewDeployOutcome) (*Daemon, v1.PreviewDeployOperation) {
	t.Helper()
	jr, _ := testJobRunner(t)
	command := validPreviewDeployCommand()
	trustPreviewDeployCommits(t, jr.d, *command.PreviewDeploy)
	jr.d.previewHostController = &fakePreviewHostController{deployOutcome: outcome}
	capturePreviewDeployEvents(t, jr.d)
	if err := jr.d.executeCommand(context.Background(), v1.Envelope{ID: previewDeployCommandID("1")}, command); err != nil {
		t.Fatal(err)
	}
	return jr.d, *command.PreviewDeploy
}

func TestPreviewDeployThatReachesDeployedPersistsTheRestartPlan(t *testing.T) {
	d, operation := deployPreviewWithOutcome(t, deployedPreviewOutcome())
	host, found, err := d.journal.PreviewHostByIdempotencyKey(context.Background(), operation.IdempotencyKey)
	if err != nil || !found || host.State != journal.PreviewHostDeployed || host.RunState != journal.PreviewHostRunning {
		t.Fatalf("host=%+v found=%v err=%v", host, found, err)
	}
	plan, err := previewhost.ParseRestartPlan(host.RestartPlan)
	if err != nil {
		t.Fatalf("stored plan %q: %v", host.RestartPlan, err)
	}
	var content v1.PreviewBlueprintContentV1
	if err := json.Unmarshal(operation.Blueprint.Content, &content); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plan, previewhost.NewRestartPlan(content)) {
		t.Fatalf("plan=%+v", plan)
	}
	text := string(host.RestartPlan)
	for _, forbidden := range []string{`"env"`, "image", "sha256", "generated", "secret"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("stored plan contains %q: %s", forbidden, text)
		}
	}
	for _, entries := range append([]map[string]v1.PreviewBlueprintEnvEntryV1{content.App.Env}, serviceEnvs(content)...) {
		for key, entry := range entries {
			if strings.Contains(text, key) || (entry.Value != "" && strings.Contains(text, entry.Value)) {
				t.Fatalf("stored plan contains env %q: %s", key, text)
			}
		}
	}
}

func serviceEnvs(content v1.PreviewBlueprintContentV1) []map[string]v1.PreviewBlueprintEnvEntryV1 {
	envs := make([]map[string]v1.PreviewBlueprintEnvEntryV1, 0, len(content.Services))
	for _, service := range content.Services {
		envs = append(envs, service.Env)
	}
	return envs
}

func TestPreviewDeployThatDoesNotReachDeployedStoresNoRestartPlan(t *testing.T) {
	outcomes := map[string]v1.PreviewDeployOutcome{
		"failed":    {Kind: v1.PreviewDeployFailed, Phase: v1.PreviewDeployPhaseBuild},
		"uncertain": {Kind: v1.PreviewDeployUncertain},
	}
	for name, outcome := range outcomes {
		t.Run(name, func(t *testing.T) {
			d, operation := deployPreviewWithOutcome(t, outcome)
			host, found, err := d.journal.PreviewHostByIdempotencyKey(context.Background(), operation.IdempotencyKey)
			if err != nil || !found || host.State == journal.PreviewHostDeployed || host.RestartPlan != nil {
				t.Fatalf("host=%+v found=%v err=%v", host, found, err)
			}
		})
	}
}

func TestPreviewDeployFinishedAfterEmergencyStopStoresNoRestartPlan(t *testing.T) {
	jr, _ := testJobRunner(t)
	d := jr.d
	d.cfg.PreviewHosting.MemoryBudgetMB = 1 << 20
	allowPreviewHostingPause(t, d)
	controller := &fakePreviewHostController{
		deployOutcome: deployedPreviewOutcome(), started: make(chan struct{}, 1), release: make(chan struct{}),
	}
	d.previewHostController = controller
	capturePreviewHostingEvents(d)
	command := validPreviewDeployCommand()
	trustPreviewDeployCommits(t, d, *command.PreviewDeploy)
	done := make(chan error, 1)
	go func() {
		done <- d.executeCommand(context.Background(), v1.Envelope{ID: previewDeployCommandID("1")}, command)
	}()
	<-controller.started
	if err := d.executeCommand(context.Background(), v1.Envelope{}, v1.CommandPayload{Command: v1.CmdEmergencyStop}); err != nil {
		t.Fatal(err)
	}
	close(controller.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	host := previewHostState(t, d, command.PreviewDeploy.IdempotencyKey)
	if host.State != journal.PreviewHostDestroying || host.RestartPlan != nil {
		t.Fatalf("host=%+v", host)
	}
}
