package daemon

import (
	"context"
	"slices"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/lease"
	"github.com/example/app-runner/internal/previewhost"
)

func restartedRunStateDaemon(f runStateFixture) *Daemon {
	return &Daemon{
		cfg:                   f.d.cfg,
		logger:                f.d.logger,
		commandOwner:          "process-restarted",
		leases:                lease.NewManager(),
		collectors:            f.d.collectors,
		uploader:              f.d.uploader,
		eventSink:             f.d.eventSink,
		journal:               f.d.journal,
		previewHostController: f.controller,
		previewTunnel:         f.tunnel,
	}
}

func TestStartMarksRunningBeforeTheControllerTouchesAContainer(t *testing.T) {
	f, done := blockedStartFixture(t)
	if host := f.host(t); host.State != journal.PreviewHostDeployed || host.RunState != journal.PreviewHostRunning {
		t.Fatalf("row during the start = %+v", host)
	}
	restarted := restartedRunStateDaemon(f)
	if err := restarted.reconcilePreviewHostsAtStartup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if host := f.host(t); host.State != journal.PreviewHostDeployed || host.RunState != journal.PreviewHostRunning {
		t.Fatalf("row after the restart reconcile = %+v", host)
	}
	if err := restarted.executeCommand(context.Background(), v1.Envelope{ID: hostedLifecycleCommandID("2")},
		hostedRunStateCommand(v1.PreviewLifecycleStop, f.deploy, "2")); err != nil {
		t.Fatal(err)
	}
	id := f.deploy.PreviewID
	if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded ||
		!slices.Contains(f.controller.entries(), "apply stop "+id) || f.host(t).RunState != journal.PreviewHostStopped {
		t.Fatalf("stop after the restart outcome = %+v log = %v host = %+v", outcome, f.controller.entries(), f.host(t))
	}
	f.controller.runMu.Lock()
	f.controller.blockStart = false
	f.controller.runMu.Unlock()
	applied := f.controller.applied()
	if err := restarted.executeCommand(context.Background(), v1.Envelope{ID: hostedLifecycleCommandID("3")},
		hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "3")); err != nil {
		t.Fatal(err)
	}
	if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded || f.controller.applied() != applied+1 ||
		f.host(t).RunState != journal.PreviewHostRunning {
		t.Fatalf("start after the restart outcome = %+v log = %v host = %+v", outcome, f.controller.entries(), f.host(t))
	}
	close(f.controller.releaseStart)
	if err := awaitCommandResult(t, done); err != nil {
		t.Fatal(err)
	}
}

func TestStartRestoresTheRunStateOnlyWhenNoDockerStartWasIssued(t *testing.T) {
	outcome := func(kind v1.PreviewLifecycleOutcomeKind, code v1.PreviewLifecycleErrorCode) v1.PreviewLifecycleResultOutcome {
		return v1.PreviewLifecycleResultOutcome{Kind: kind, Code: code}
	}
	succeededWithFlag := startedRunStateResult()
	succeededWithFlag.NoStartIssued = true
	for name, tc := range map[string]struct {
		result    previewhost.LifecycleResult
		state     journal.PreviewHostState
		runState  journal.PreviewHostRunState
		journaled bool
	}{
		"inspect failure is retryable and restores stopped": {
			result:   previewhost.LifecycleResult{Outcome: outcome(v1.PreviewLifecycleRetryable, v1.PreviewLifecycleControllerUnavailable), NoStartIssued: true},
			state:    journal.PreviewHostDeployed,
			runState: journal.PreviewHostStopped,
		},
		"missing plan restores stopped": {
			result: previewhost.LifecycleResult{Outcome: outcome(v1.PreviewLifecyclePermanent, v1.PreviewLifecycleRedeployRequired), NoStartIssued: true},
			state:  journal.PreviewHostDeployed, runState: journal.PreviewHostStopped, journaled: true,
		},
		"foreign or missing container marks uncertain and restores stopped": {
			result: previewhost.LifecycleResult{Outcome: outcome(v1.PreviewLifecyclePermanent, v1.PreviewLifecycleResourceNotFound), NoStartIssued: true},
			state:  journal.PreviewHostUncertain, runState: journal.PreviewHostStopped, journaled: true,
		},
		"retryable after a docker start stays running": {
			result: previewhost.LifecycleResult{
				Outcome: outcome(v1.PreviewLifecycleRetryable, v1.PreviewLifecycleControllerUnavailable), RunState: journal.PreviewHostRunning,
			},
			state: journal.PreviewHostDeployed, runState: journal.PreviewHostRunning,
		},
		"uncertain after a docker start stays running": {
			result: previewhost.LifecycleResult{
				Outcome: outcome(v1.PreviewLifecycleUncertain, v1.PreviewLifecycleControllerTimeout), RunState: journal.PreviewHostRunning,
			},
			state: journal.PreviewHostDeployed, runState: journal.PreviewHostRunning, journaled: true,
		},
		"a succeeded start stays running whatever it reports": {
			result: succeededWithFlag, state: journal.PreviewHostDeployed, runState: journal.PreviewHostRunning, journaled: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newRunStateFixture(t, func(host *journal.PreviewHost) { host.RunState = journal.PreviewHostStopped })
			f.controller.setResult(v1.PreviewLifecycleStart, tc.result)
			start := hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1")
			if err := f.run(t, start, "1"); err != nil {
				t.Fatal(err)
			}
			if host := f.host(t); host.State != tc.state || host.RunState != tc.runState {
				t.Fatalf("host = %+v", host)
			}
			_, found, err := f.d.journal.PreviewHostedLifecycleResultByKey(context.Background(), start.PreviewLifecycle.IdempotencyKey)
			if err != nil || found != tc.journaled {
				t.Fatalf("journaled = %v err = %v", found, err)
			}
		})
	}
}

func TestStopAfterARetryableStartReachesTheController(t *testing.T) {
	f := newRunStateFixture(t, func(host *journal.PreviewHost) { host.RunState = journal.PreviewHostStopped })
	f.controller.setResult(v1.PreviewLifecycleStart, previewhost.LifecycleResult{
		Outcome: v1.PreviewLifecycleResultOutcome{
			Kind: v1.PreviewLifecycleRetryable, Code: v1.PreviewLifecycleControllerUnavailable,
		},
		RunState: journal.PreviewHostRunning,
	})
	if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1"), "1"); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStop, f.deploy, "2"), "2"); err != nil {
		t.Fatal(err)
	}
	if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded ||
		!slices.Contains(f.controller.entries(), "apply stop "+f.deploy.PreviewID) || f.host(t).RunState != journal.PreviewHostStopped {
		t.Fatalf("outcome = %+v log = %v host = %+v", outcome, f.controller.entries(), f.host(t))
	}
}
