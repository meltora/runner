package daemon

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
)

const runStateCommandBound = time.Second

type blockedObservation struct {
	entered chan struct{}
	release chan struct{}
}

func (f reconcileFixture) blockObservation(previewID string) blockedObservation {
	block := blockedObservation{entered: make(chan struct{}, 1), release: make(chan struct{})}
	f.observer.setHook(func(_ context.Context, host journal.PreviewHost) {
		if host.PreviewID != previewID {
			return
		}
		select {
		case block.entered <- struct{}{}:
		default:
		}
		<-block.release
	})
	return block
}

func (b blockedObservation) awaitEntered(t *testing.T) {
	t.Helper()
	select {
	case <-b.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the pass did not reach the observation")
	}
}

func (b blockedObservation) finish(t *testing.T, done <-chan error) error {
	t.Helper()
	close(b.release)
	return awaitCommandResult(t, done)
}

func timed(t *testing.T, what string, run func() error) {
	t.Helper()
	started := time.Now()
	if err := run(); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if elapsed := time.Since(started); elapsed >= runStateCommandBound {
		t.Fatalf("%s took %s while the pass observed", what, elapsed)
	}
}

func TestRunStateReconcileYieldsToAnEmergencyStop(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	block := f.blockObservation(f.deploy.PreviewID)
	done := f.passInBackground()
	block.awaitEntered(t)
	timed(t, "emergency stop", func() error { return f.d.emergencyStopPreviewHosts(context.Background()) })
	marked := f.host(t)
	if marked.State != journal.PreviewHostDestroying {
		t.Fatalf("emergency stop left %+v", marked)
	}
	if err := block.finish(t, done); err != nil {
		t.Fatal(err)
	}
	if after := f.host(t); !hostsEqual(marked, after) {
		t.Fatalf("the pass wrote after the emergency stop: %+v", after)
	}
}

func TestRunStateLoopNeverHoldsUpTheExpiryLoopOrAnEmergencyStop(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	ticks := make(chan time.Time)
	f.d.previewHostRunStateTick = ticks
	f.d.previewHostWake = make(chan struct{}, 1)
	startPreviewHostLoopsForTest(t, f.d)
	awaitRunStatePasses(t, f.d, f.observer, 1)
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	block := f.blockObservation(f.deploy.PreviewID)
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(block.release) }) }
	t.Cleanup(release)
	ticks <- time.Now()
	block.awaitEntered(t)

	expired := insertPreviewHostRow(t, f.d, "preview-expired", "e", journal.PreviewHostDeployed, time.Now().Add(-time.Minute), "")
	f.d.wakePreviewHostReaper()
	waitUntil(t, "the expiry loop to destroy the expired preview", func() bool {
		return previewHostState(t, f.d, expired.IdempotencyKey).State == journal.PreviewHostDestroyed
	})

	live := insertPreviewHostRow(t, f.d, "preview-live", "c", journal.PreviewHostDeployed, time.Now().Add(time.Hour), "")
	timed(t, "emergency stop", func() error { return f.d.emergencyStopPreviewHosts(context.Background()) })
	waitUntil(t, "the reaper to destroy the emergency-stopped previews", func() bool {
		return previewHostState(t, f.d, live.IdempotencyKey).State == journal.PreviewHostDestroyed &&
			f.host(t).State == journal.PreviewHostDestroyed
	}, func() string {
		return fmt.Sprintf("live %s, A %s, controller %v", previewHostState(t, f.d, live.IdempotencyKey).State,
			f.host(t).State, f.controller.entries())
	})
	for _, want := range []string{"recover preview-expired", "recover preview-live", "recover " + f.deploy.PreviewID} {
		if !slices.Contains(f.controller.entries(), want) {
			t.Fatalf("controller log %v lacks %q", f.controller.entries(), want)
		}
	}
	select {
	case <-block.entered:
		t.Fatal("the observation was entered twice")
	default:
	}

	destroyed := f.host(t)
	resets := f.tunnel.resetIDs()
	release()
	awaitRunStatePasses(t, f.d, f.observer, 2)
	if after := f.host(t); !hostsEqual(destroyed, after) {
		t.Fatalf("the pass wrote after the emergency stop: %+v", after)
	}
	if infos := f.logs.messages(t, "INFO", "hosted preview run state reconciled"); len(infos) != 0 {
		t.Fatalf("the pass committed a transition: %v", infos)
	}
	if after := f.tunnel.resetIDs(); !slices.Equal(resets, after) {
		t.Fatalf("the pass reset the tunnel: %v -> %v", resets, after)
	}
}

func TestRunStateReconcileStopsObservingAfterAnEmergencyStop(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	second := *previewDeployCommandFor("preview-second", "s").PreviewDeploy
	insertHostedPreviewHost(t, f.d, second, func(host *journal.PreviewHost) { host.RestartPlan = testRestartPlan })
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	f.observer.setObservation(second.PreviewID, allObserved(obsStopped))
	entered := make(chan struct{}, 1)
	aborted := make(chan error, 1)
	f.observer.setHook(func(ctx context.Context, _ journal.PreviewHost) {
		select {
		case entered <- struct{}{}:
		default:
			return
		}
		select {
		case <-ctx.Done():
			aborted <- ctx.Err()
		case <-time.After(5 * time.Second):
			aborted <- nil
		}
	})
	done := f.passInBackground()
	<-entered
	timed(t, "emergency stop", func() error { return f.d.emergencyStopPreviewHosts(context.Background()) })
	if err := <-aborted; !errors.Is(err, context.Canceled) {
		t.Fatalf("the observation was not cancelled by the emergency stop: %v", err)
	}
	if err := awaitCommandResult(t, done); err != nil {
		t.Fatalf("an aborted pass returned %v", err)
	}
	if observed := f.observer.observed(); len(observed) != 1 {
		t.Fatalf("the pass kept observing after the emergency stop: %v", observed)
	}
	if infos := f.logs.messages(t, "INFO", "hosted preview run state reconciled"); len(infos) != 0 {
		t.Fatalf("the pass committed a transition: %v", infos)
	}
	f.d.previewHostMu.Lock()
	abort := f.d.previewHostRunStateAbort
	f.d.previewHostMu.Unlock()
	if abort != nil {
		t.Fatal("the pass left its abort registered")
	}
}

func TestRunStateLoopStopsCleanlyOnShutdown(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	ticks := make(chan time.Time)
	f.d.previewHostRunStateTick = ticks
	f.d.previewHostWake = make(chan struct{}, 1)
	cancel := startPreviewHostLoopsForTest(t, f.d)
	awaitRunStatePasses(t, f.d, f.observer, 1)
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	entered := make(chan struct{}, 1)
	f.observer.setHook(func(ctx context.Context, _ journal.PreviewHost) {
		entered <- struct{}{}
		<-ctx.Done()
	})
	ticks <- time.Now()
	<-entered
	before := f.host(t)
	cancel()
	stopped := make(chan struct{})
	go func() {
		f.d.previewHostLoops.Wait()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the preview host loops did not stop on shutdown")
	}
	if after := f.host(t); !hostsEqual(before, after) {
		t.Fatalf("a cancelled pass wrote %+v", after)
	}
}

func TestRunStateReconcileKeepsAStopFinishedDuringObservation(t *testing.T) {
	cases := []struct {
		name       string
		journalled journal.PreviewHostRunState
		observed   journal.PreviewHostRunState
		applied    int
	}{
		{"a stop that reached the controller", journal.PreviewHostRunning, journal.PreviewHostStopped, 1},
		{"a stop answered by the precheck", journal.PreviewHostStopped, journal.PreviewHostRunning, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newReconcileFixture(t, withRunState(tc.journalled))
			status := obsStopped
			if tc.observed == journal.PreviewHostRunning {
				status = obsRunning
			}
			f.observer.setObservation(f.deploy.PreviewID, allObserved(status))
			block := f.blockObservation(f.deploy.PreviewID)
			done := f.passInBackground()
			block.awaitEntered(t)
			timed(t, "stop", func() error { return f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStop, f.deploy, "1"), "1") })
			if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded {
				t.Fatalf("stop = %+v", outcome)
			}
			stopped := f.host(t)
			if stopped.RunState != journal.PreviewHostStopped || f.controller.applied() != tc.applied {
				t.Fatalf("stop left %+v log %v", stopped, f.controller.entries())
			}
			if err := block.finish(t, done); err != nil {
				t.Fatal(err)
			}
			if after := f.host(t); !hostsEqual(stopped, after) {
				t.Fatalf("the pass overwrote the stop: %+v", after)
			}
		})
	}
}

func TestRunStateReconcileSkipsAStartInFlight(t *testing.T) {
	t.Run("admitted while the pass observes", func(t *testing.T) {
		f := newReconcileFixture(t, withRunState(journal.PreviewHostStopped))
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
		f.controller.blockStart = true
		block := f.blockObservation(f.deploy.PreviewID)
		done := f.passInBackground()
		block.awaitEntered(t)
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsRunning))
		started := f.runInBackground(hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1"), "1")
		f.awaitStartEntered(t)
		admitted := f.host(t)
		if err := block.finish(t, done); err != nil {
			t.Fatal(err)
		}
		if after := f.host(t); !hostsEqual(admitted, after) {
			t.Fatalf("the pass wrote during a start: %+v", after)
		}
		f.controller.releaseStart <- struct{}{}
		if err := awaitCommandResult(t, started); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("in flight before the pass", func(t *testing.T) {
		f := newReconcileFixture(t, withRunState(journal.PreviewHostStopped))
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
		f.controller.blockStart = true
		started := f.runInBackground(hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1"), "1")
		f.awaitStartEntered(t)
		admitted := f.host(t)
		f.pass(t)
		if observed := f.observer.observed(); len(observed) != 0 {
			t.Fatalf("the pass observed a starting preview: %v", observed)
		}
		if after := f.host(t); !hostsEqual(admitted, after) {
			t.Fatalf("the pass wrote during a start: %+v", after)
		}
		f.controller.releaseStart <- struct{}{}
		if err := awaitCommandResult(t, started); err != nil {
			t.Fatal(err)
		}
	})
}

func TestRunStateReconcileGenerationCatchesAStartFinishedDuringObservation(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	block := f.blockObservation(f.deploy.PreviewID)
	done := f.passInBackground()
	block.awaitEntered(t)
	timed(t, "start", func() error { return f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1"), "1") })
	started := f.host(t)
	if started.RunState != journal.PreviewHostRunning || f.controller.applied() != 1 {
		t.Fatalf("start of a running row = %+v log %v", started, f.controller.entries())
	}
	if err := block.finish(t, done); err != nil {
		t.Fatal(err)
	}
	if after := f.host(t); !hostsEqual(started, after) {
		t.Fatalf("the pass recorded stopped over a finished start: %+v", after)
	}
}

func TestRunStateReconcileNeverDelaysALifecycleCommand(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	block := f.blockObservation(f.deploy.PreviewID)
	done := f.passInBackground()
	block.awaitEntered(t)
	steps := []struct {
		action v1.PreviewLifecycleAction
		key    string
	}{
		{v1.PreviewLifecycleStop, "1"}, {v1.PreviewLifecycleStart, "2"}, {v1.PreviewLifecycleExtend, "3"}, {v1.PreviewLifecycleDestroy, "4"},
	}
	for _, step := range steps {
		timed(t, string(step.action), func() error {
			return f.run(t, hostedRunStateCommand(step.action, f.deploy, step.key), step.key)
		})
		if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded {
			t.Fatalf("%s = %+v", step.action, outcome)
		}
	}
	destroyed := f.host(t)
	if destroyed.State != journal.PreviewHostDestroyed {
		t.Fatalf("destroy left %+v", destroyed)
	}
	if err := block.finish(t, done); err != nil {
		t.Fatal(err)
	}
	if after := f.host(t); !hostsEqual(destroyed, after) {
		t.Fatalf("the pass wrote a destroyed row: %+v", after)
	}
}

func TestRunStateReconcileWritesOnceForTheSameObservation(t *testing.T) {
	t.Run("in a row", func(t *testing.T) {
		f := newReconcileFixture(t, keepHost)
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
		f.pass(t)
		first := f.host(t)
		f.pass(t)
		if after := f.host(t); !hostsEqual(first, after) || after.RunState != journal.PreviewHostStopped {
			t.Fatalf("the second pass wrote %+v", after)
		}
		if infos := f.logs.messages(t, "INFO", "hosted preview run state reconciled"); len(infos) != 1 {
			t.Fatalf("writes logged = %v", infos)
		}
	})
	t.Run("concurrently", func(t *testing.T) {
		f := newReconcileFixture(t, keepHost)
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
		block := f.blockObservation(f.deploy.PreviewID)
		first := f.passInBackground()
		block.awaitEntered(t)
		second := f.passInBackground()
		if err := block.finish(t, first); err != nil {
			t.Fatal(err)
		}
		if err := awaitCommandResult(t, second); err != nil {
			t.Fatal(err)
		}
		if infos := f.logs.messages(t, "INFO", "hosted preview run state reconciled"); len(infos) != 1 {
			t.Fatalf("writes logged = %v", infos)
		}
		if host := f.host(t); host.RunState != journal.PreviewHostStopped {
			t.Fatalf("host = %+v", host)
		}
	})
}
