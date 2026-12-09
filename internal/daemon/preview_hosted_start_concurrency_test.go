package daemon

import (
	"context"
	"slices"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
)

func blockedStartFixture(t *testing.T) (runStateFixture, <-chan error) {
	t.Helper()
	f := newRunStateFixture(t, func(host *journal.PreviewHost) { host.RunState = journal.PreviewHostStopped })
	f.controller.blockStart = true
	done := f.runInBackground(hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1"), "1")
	f.awaitStartEntered(t)
	return f, done
}

func assertCancelledStartPublishedNoSuccess(t *testing.T, f runStateFixture, startKey string) {
	t.Helper()
	for _, event := range f.lifecycleEvents() {
		if event.IdempotencyKey != startKey {
			continue
		}
		if event.Outcome.Kind != v1.PreviewLifecycleUncertain || event.Outcome.Code != v1.PreviewLifecycleControllerTimeout {
			t.Fatalf("cancelled start published %+v", event.Outcome)
		}
		return
	}
	t.Fatal("cancelled start published no result")
}

func startKey(f runStateFixture) string {
	return hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1").PreviewLifecycle.IdempotencyKey
}

func assertOrder(t *testing.T, log []string, ordered ...string) {
	t.Helper()
	last := -1
	for _, entry := range ordered {
		index := slices.Index(log, entry)
		if index <= last {
			t.Fatalf("log %v does not hold %v in order", log, ordered)
		}
		last = index
	}
}

func TestEmergencyStopCancelsAnInFlightStartAndDestroys(t *testing.T) {
	f, done := blockedStartFixture(t)
	began := time.Now()
	if err := f.d.emergencyStopPreviewHosts(context.Background()); err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(began); waited > time.Second {
		t.Fatalf("emergency stop waited %s for the start", waited)
	}
	if err := awaitCommandResult(t, done); err != nil {
		t.Fatal(err)
	}
	if host := f.host(t); host.State != journal.PreviewHostDestroying || host.DestroyReason != v1.PreviewHostedDestroyEmergencyStop {
		t.Fatalf("cancelled start overwrote the destroying host: %+v", host)
	}
	if err := f.d.reapPreviewHosts(context.Background()); err != nil {
		t.Fatal(err)
	}
	if host := f.host(t); host.State != journal.PreviewHostDestroyed {
		t.Fatalf("host = %+v", host)
	}
	id := f.deploy.PreviewID
	assertOrder(t, f.controller.entries(), "apply start "+id, "start cancelled "+id, "recover "+id)
	assertCancelledStartPublishedNoSuccess(t, f, startKey(f))
	destroyed, _, _ := f.events.snapshot()
	if len(destroyed) != 1 || destroyed[0].Reason != v1.PreviewHostedDestroyEmergencyStop {
		t.Fatalf("destroyed = %+v", destroyed)
	}
}

func TestExpiryCancelsAnInFlightStartAndWaitsBeforeTeardown(t *testing.T) {
	f, done := blockedStartFixture(t)
	hold := make(chan struct{})
	f.controller.runMu.Lock()
	f.controller.holdCancelled = hold
	f.controller.runMu.Unlock()
	later := time.Now().Add(365 * 24 * time.Hour)
	f.d.now = func() time.Time { return later }
	expired := make(chan error, 1)
	go func() { expired <- f.d.expirePreviewHosts(context.Background(), v1.PreviewHostedDestroyExpired) }()
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Contains(f.controller.entries(), "start cancelled "+f.deploy.PreviewID) {
		if time.Now().After(deadline) {
			t.Fatalf("expiry did not cancel the start: %v", f.controller.entries())
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	if slices.Contains(f.controller.entries(), "recover "+f.deploy.PreviewID) {
		t.Fatalf("teardown ran while the start was still settling: %v", f.controller.entries())
	}
	close(hold)
	if err := awaitCommandResult(t, expired); err != nil {
		t.Fatal(err)
	}
	if err := awaitCommandResult(t, done); err != nil {
		t.Fatal(err)
	}
	if host := f.host(t); host.State != journal.PreviewHostDestroyed {
		t.Fatalf("host = %+v", host)
	}
	id := f.deploy.PreviewID
	assertOrder(t, f.controller.entries(), "apply start "+id, "start cancelled "+id, "recover "+id)
	assertCancelledStartPublishedNoSuccess(t, f, startKey(f))
	destroyed, _, _ := f.events.snapshot()
	if len(destroyed) != 1 || destroyed[0].Reason != v1.PreviewHostedDestroyExpired {
		t.Fatalf("destroyed = %+v", destroyed)
	}
}

func TestHostedDestroyCancelsAnInFlightStartAndProceeds(t *testing.T) {
	f, done := blockedStartFixture(t)
	if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleDestroy, f.deploy, "2"), "2"); err != nil {
		t.Fatal(err)
	}
	if err := awaitCommandResult(t, done); err != nil {
		t.Fatal(err)
	}
	if host := f.host(t); host.State != journal.PreviewHostDestroyed {
		t.Fatalf("host = %+v", host)
	}
	id := f.deploy.PreviewID
	assertOrder(t, f.controller.entries(), "apply start "+id, "start cancelled "+id, "apply destroy "+id)
	assertCancelledStartPublishedNoSuccess(t, f, startKey(f))
	destroyKey := hostedRunStateCommand(v1.PreviewLifecycleDestroy, f.deploy, "2").PreviewLifecycle.IdempotencyKey
	for _, event := range f.lifecycleEvents() {
		if event.IdempotencyKey == destroyKey && event.Outcome.Kind != v1.PreviewLifecycleSucceeded {
			t.Fatalf("destroy outcome = %+v", event.Outcome)
		}
	}
}

func TestStopAndExtendConflictWithAnInFlightStart(t *testing.T) {
	f, done := blockedStartFixture(t)
	for suffix, action := range map[string]v1.PreviewLifecycleAction{"2": v1.PreviewLifecycleStop, "3": v1.PreviewLifecycleExtend} {
		if err := f.run(t, hostedRunStateCommand(action, f.deploy, suffix), suffix); err != nil {
			t.Fatal(err)
		}
		if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleRetryable || outcome.Code != v1.PreviewLifecycleTransientResourceConflict {
			t.Fatalf("%s outcome = %+v", action, outcome)
		}
	}
	if f.controller.applied() != 1 {
		t.Fatalf("conflicting actions reached the controller: %v", f.controller.entries())
	}
	close(f.controller.releaseStart)
	if err := awaitCommandResult(t, done); err != nil {
		t.Fatal(err)
	}
	if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded {
		t.Fatalf("released start outcome = %+v", outcome)
	}
	if host := f.host(t); host.State != journal.PreviewHostDeployed || host.RunState != journal.PreviewHostRunning {
		t.Fatalf("host = %+v", host)
	}
}

func TestAnInFlightStartDoesNotBlockAnotherPreview(t *testing.T) {
	f, done := blockedStartFixture(t)
	other := *previewDeployCommandFor("preview-2", "e").PreviewDeploy
	insertHostedPreviewHost(t, f.d, other, func(host *journal.PreviewHost) { host.RestartPlan = testRestartPlan })
	finished := make(chan error, 1)
	go func() {
		finished <- f.d.executeCommand(context.Background(), v1.Envelope{ID: hostedLifecycleCommandID("2")},
			hostedRunStateCommand(v1.PreviewLifecycleStop, other, "2"))
	}()
	if err := awaitCommandResult(t, finished); err != nil {
		t.Fatal(err)
	}
	if host := previewHostState(t, f.d, other.IdempotencyKey); host.RunState != journal.PreviewHostStopped {
		t.Fatalf("other preview = %+v", host)
	}
	close(f.controller.releaseStart)
	if err := awaitCommandResult(t, done); err != nil {
		t.Fatal(err)
	}
	if host := f.host(t); host.RunState != journal.PreviewHostRunning {
		t.Fatalf("host = %+v", host)
	}
}
