package daemon

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/previewhost"
	"github.com/example/app-runner/internal/previewtunnel"
)

func tunnelAdmits(f runStateFixture) bool {
	resolver := previewTunnelResolver{
		hosts: f.d.journal, ingress: &recordingIngress{address: "127.0.0.1:41234"}, now: time.Now,
	}
	_, ok := resolver.Resolve(context.Background(), previewtunnel.OpenRequest{
		PreviewID: f.deploy.PreviewID, PreviewKey: f.deploy.PreviewKey,
	})
	return ok
}

func TestHostedStopMarksStoppedClosesStreamsAndStartRoutesAgain(t *testing.T) {
	f := newRunStateFixture(t, keepHost)
	if !tunnelAdmits(f) {
		t.Fatal("running preview is not routed before the stop")
	}
	stop := hostedRunStateCommand(v1.PreviewLifecycleStop, f.deploy, "1")
	if err := f.run(t, stop, "1"); err != nil {
		t.Fatal(err)
	}
	outcome := f.lastOutcome(t)
	if outcome.Kind != v1.PreviewLifecycleSucceeded || outcome.ResourceState == nil ||
		outcome.ResourceState.Kind != v1.PreviewLifecycleResourceStopped ||
		outcome.ResourceBindingDigest != stop.PreviewLifecycle.ResourceBindingDigest ||
		outcome.ControllerReceiptDigest != v1.PreviewHostedLifecycleReceiptDigest(*stop.PreviewLifecycle, *outcome.ResourceState) {
		t.Fatalf("stop outcome = %+v", outcome)
	}
	host := f.host(t)
	if host.State != journal.PreviewHostDeployed || host.RunState != journal.PreviewHostStopped ||
		!host.ExpiresAt.Equal(f.deploy.ExpiresAt) || string(host.RestartPlan) != string(testRestartPlan) {
		t.Fatalf("host after stop = %+v", host)
	}
	if ids := f.tunnel.resetIDs(); !slices.Equal(ids, []string{f.deploy.PreviewID}) {
		t.Fatalf("tunnel resets = %v", ids)
	}
	if tunnelAdmits(f) {
		t.Fatal("stopped preview is still routed")
	}
	start := hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "2")
	if err := f.run(t, start, "2"); err != nil {
		t.Fatal(err)
	}
	outcome = f.lastOutcome(t)
	if outcome.Kind != v1.PreviewLifecycleSucceeded || outcome.ResourceState.Kind != v1.PreviewLifecycleResourceStarted ||
		len(outcome.ResourceState.Checks) != 1 || outcome.ResourceBindingDigest != start.PreviewLifecycle.ResourceBindingDigest {
		t.Fatalf("start outcome = %+v", outcome)
	}
	if host := f.host(t); host.State != journal.PreviewHostDeployed || host.RunState != journal.PreviewHostRunning {
		t.Fatalf("host after start = %+v", host)
	}
	if !tunnelAdmits(f) {
		t.Fatal("started preview is not routed again")
	}
	if ids := f.tunnel.resetIDs(); len(ids) != 1 {
		t.Fatalf("start reset the tunnel: %v", ids)
	}
}

func TestHostedStopRunsWhilePausedAndStartIsRefused(t *testing.T) {
	f := newRunStateFixture(t, keepHost)
	pausePreviewHostingDaemon(t, f.d)
	start := hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1")
	if reason := commandRejectionReason(f.run(t, start, "1")); reason != v1.CommandAckReasonRunnerPaused {
		t.Fatalf("paused start reason = %q", reason)
	}
	if f.controller.applied() != 0 {
		t.Fatalf("paused start touched the controller: %v", f.controller.entries())
	}
	if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStop, f.deploy, "2"), "2"); err != nil {
		t.Fatal(err)
	}
	if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded {
		t.Fatalf("paused stop outcome = %+v", outcome)
	}
	if host := f.host(t); host.RunState != journal.PreviewHostStopped {
		t.Fatalf("host = %+v", host)
	}
}

func TestHostedStopAndStartRefusals(t *testing.T) {
	expired := func(host *journal.PreviewHost) { host.ExpiresAt = time.Now().Add(-time.Second) }
	inState := func(state journal.PreviewHostState) func(*journal.PreviewHost) {
		return func(host *journal.PreviewHost) { host.State = state }
	}
	cases := map[string]struct {
		mutate func(*journal.PreviewHost)
		kind   v1.PreviewLifecycleOutcomeKind
		code   v1.PreviewLifecycleErrorCode
		start  bool
		stop   bool
	}{
		"absent":           {nil, v1.PreviewLifecyclePermanent, v1.PreviewLifecycleResourceNotFound, true, true},
		"destroyed":        {inState(journal.PreviewHostDestroyed), v1.PreviewLifecyclePermanent, v1.PreviewLifecycleResourceNotFound, true, true},
		"failed":           {inState(journal.PreviewHostFailed), v1.PreviewLifecyclePermanent, v1.PreviewLifecycleResourceNotFound, true, true},
		"uncertain":        {inState(journal.PreviewHostUncertain), v1.PreviewLifecyclePermanent, v1.PreviewLifecycleResourceNotFound, true, true},
		"destroying":       {inState(journal.PreviewHostDestroying), v1.PreviewLifecycleRetryable, v1.PreviewLifecycleTransientResourceConflict, true, true},
		"deploying":        {inState(journal.PreviewHostDeploying), v1.PreviewLifecycleRetryable, v1.PreviewLifecycleTransientResourceConflict, true, true},
		"expired":          {expired, v1.PreviewLifecyclePermanent, v1.PreviewLifecyclePolicyDenied, true, false},
		"binding mismatch": {func(host *journal.PreviewHost) { host.CommitSetDigest = strings.Repeat("e", 64) }, v1.PreviewLifecyclePermanent, v1.PreviewLifecycleResourceBindingMismatch, true, true},
		"no restart plan":  {func(host *journal.PreviewHost) { host.RestartPlan = nil }, v1.PreviewLifecyclePermanent, v1.PreviewLifecycleRedeployRequired, true, true},
		"invalid restart plan": {func(host *journal.PreviewHost) { host.RestartPlan = []byte(`{"schema_version":2}`) },
			v1.PreviewLifecyclePermanent, v1.PreviewLifecycleRedeployRequired, true, true},
	}
	for name, tc := range cases {
		for _, action := range []v1.PreviewLifecycleAction{v1.PreviewLifecycleStart, v1.PreviewLifecycleStop} {
			if (action == v1.PreviewLifecycleStart && !tc.start) || (action == v1.PreviewLifecycleStop && !tc.stop) {
				continue
			}
			t.Run(string(action)+" "+name, func(t *testing.T) {
				f := newRunStateFixture(t, tc.mutate)
				var before journal.PreviewHost
				if tc.mutate != nil {
					before = f.host(t)
				}
				if err := f.run(t, hostedRunStateCommand(action, f.deploy, "1"), "1"); err != nil {
					t.Fatal(err)
				}
				if outcome := f.lastOutcome(t); outcome.Kind != tc.kind || outcome.Code != tc.code {
					t.Fatalf("outcome = %+v", outcome)
				}
				if f.controller.applied() != 0 {
					t.Fatalf("refusal touched the controller: %v", f.controller.entries())
				}
				if tc.mutate != nil {
					after := f.host(t)
					if after.State != before.State || after.RunState != before.RunState {
						t.Fatalf("refusal changed the host: before %+v after %+v", before, after)
					}
				}
			})
		}
	}
}

func TestHostedStopOfExpiredPreviewIsApplied(t *testing.T) {
	f := newRunStateFixture(t, func(host *journal.PreviewHost) { host.ExpiresAt = time.Now().Add(-time.Second) })
	if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStop, f.deploy, "1"), "1"); err != nil {
		t.Fatal(err)
	}
	if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded || f.controller.applied() != 1 {
		t.Fatalf("outcome = %+v log = %v", outcome, f.controller.entries())
	}
}

func TestHostedStopAndStartIdempotency(t *testing.T) {
	t.Run("same command twice replays the journalled result", func(t *testing.T) {
		f := newRunStateFixture(t, keepHost)
		start := hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1")
		for _, id := range []string{"1", "2"} {
			if err := f.run(t, start, id); err != nil {
				t.Fatal(err)
			}
		}
		lifecycles := f.lifecycleEvents()
		if f.controller.applied() != 1 || len(lifecycles) != 1 {
			t.Fatalf("applied = %d events = %d", f.controller.applied(), len(lifecycles))
		}
		published, err := json.Marshal(lifecycles[0])
		if err != nil {
			t.Fatal(err)
		}
		stored, found, err := f.d.journal.PreviewHostedLifecycleResultByKey(context.Background(), start.PreviewLifecycle.IdempotencyKey)
		if err != nil || !found || string(stored.Result) != string(published) ||
			stored.EventID != previewLifecycleResultEventID(hostedLifecycleCommandID("1")) {
			t.Fatalf("stored = %s found = %v err = %v, published = %s", stored.Result, found, err, published)
		}
	})
	t.Run("same key with another operation conflicts", func(t *testing.T) {
		f := newRunStateFixture(t, keepHost)
		stop := hostedRunStateCommand(v1.PreviewLifecycleStop, f.deploy, "1")
		if err := f.run(t, stop, "1"); err != nil {
			t.Fatal(err)
		}
		changed := hostedRunStateCommand(v1.PreviewLifecycleStop, f.deploy, "1")
		changed.PreviewLifecycle.PreviewLifecycleEffectRevision = 2
		sealHostedPreviewLifecycle(changed.PreviewLifecycle)
		if reason := commandRejectionReason(f.run(t, changed, "2")); reason != v1.CommandAckReasonCommandConflict {
			t.Fatalf("reason = %q", reason)
		}
		if f.controller.applied() != 1 {
			t.Fatalf("log = %v", f.controller.entries())
		}
	})
	t.Run("stop of a stopped preview succeeds without a controller call", func(t *testing.T) {
		f := newRunStateFixture(t, func(host *journal.PreviewHost) { host.RunState = journal.PreviewHostStopped })
		stop := hostedRunStateCommand(v1.PreviewLifecycleStop, f.deploy, "1")
		if err := f.run(t, stop, "1"); err != nil {
			t.Fatal(err)
		}
		outcome := f.lastOutcome(t)
		if outcome.Kind != v1.PreviewLifecycleSucceeded || outcome.ResourceState.Kind != v1.PreviewLifecycleResourceStopped ||
			outcome.ResourceBindingDigest != stop.PreviewLifecycle.ResourceBindingDigest || outcome.ControllerReceiptDigest == "" {
			t.Fatalf("outcome = %+v", outcome)
		}
		if f.controller.applied() != 0 || f.host(t).RunState != journal.PreviewHostStopped {
			t.Fatalf("log = %v host = %+v", f.controller.entries(), f.host(t))
		}
	})
	t.Run("start of a running preview re-probes", func(t *testing.T) {
		f := newRunStateFixture(t, keepHost)
		if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1"), "1"); err != nil {
			t.Fatal(err)
		}
		if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded || f.controller.applied() != 1 {
			t.Fatalf("outcome = %+v log = %v", outcome, f.controller.entries())
		}
	})
	t.Run("retryable outcomes without a docker start are not journalled and leave run state unchanged", func(t *testing.T) {
		for _, action := range []v1.PreviewLifecycleAction{v1.PreviewLifecycleStop, v1.PreviewLifecycleStart} {
			initial := journal.PreviewHostStopped
			if action == v1.PreviewLifecycleStop {
				initial = journal.PreviewHostRunning
			}
			f := newRunStateFixture(t, func(host *journal.PreviewHost) { host.RunState = initial })
			before := f.host(t).RunState
			f.controller.setResult(action, previewhost.LifecycleResult{
				Outcome: v1.PreviewLifecycleResultOutcome{
					Kind: v1.PreviewLifecycleRetryable, Code: v1.PreviewLifecycleControllerUnavailable,
				},
				NoStartIssued: action == v1.PreviewLifecycleStart,
			})
			command := hostedRunStateCommand(action, f.deploy, "1")
			if err := f.run(t, command, "1"); err != nil {
				t.Fatal(err)
			}
			if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleRetryable || outcome.Code != v1.PreviewLifecycleControllerUnavailable {
				t.Fatalf("%s outcome = %+v", action, outcome)
			}
			if _, found, err := f.d.journal.PreviewHostedLifecycleResultByKey(context.Background(), command.PreviewLifecycle.IdempotencyKey); err != nil || found {
				t.Fatalf("%s retryable result journalled found=%v err=%v", action, found, err)
			}
			if after := f.host(t).RunState; after != before {
				t.Fatalf("%s run state %q -> %q", action, before, after)
			}
			f.controller.runMu.Lock()
			delete(f.controller.results, action)
			f.controller.runMu.Unlock()
			if err := f.run(t, command, "2"); err != nil {
				t.Fatal(err)
			}
			if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded || f.controller.applied() != 2 {
				t.Fatalf("%s retry outcome = %+v log = %v", action, outcome, f.controller.entries())
			}
		}
	})
}

func TestHostedExtendAndDestroyOfStoppedPreview(t *testing.T) {
	t.Run("extend keeps the preview stopped", func(t *testing.T) {
		f := newRunStateFixture(t, func(host *journal.PreviewHost) { host.RunState = journal.PreviewHostStopped })
		extend := hostedRunStateCommand(v1.PreviewLifecycleExtend, f.deploy, "1")
		if err := f.run(t, extend, "1"); err != nil {
			t.Fatal(err)
		}
		outcome := f.lastOutcome(t)
		if outcome.Kind != v1.PreviewLifecycleSucceeded || outcome.ResourceState.Kind != v1.PreviewLifecycleResourceActive {
			t.Fatalf("outcome = %+v", outcome)
		}
		host := f.host(t)
		if host.RunState != journal.PreviewHostStopped || !host.ExpiresAt.Equal(*extend.PreviewLifecycle.DesiredExpiresAt) {
			t.Fatalf("host = %+v", host)
		}
		if tunnelAdmits(f) {
			t.Fatal("extend routed a stopped preview")
		}
	})
	t.Run("destroy removes a stopped preview", func(t *testing.T) {
		f := newRunStateFixture(t, func(host *journal.PreviewHost) { host.RunState = journal.PreviewHostStopped })
		if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleDestroy, f.deploy, "1"), "1"); err != nil {
			t.Fatal(err)
		}
		if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded || f.host(t).State != journal.PreviewHostDestroyed {
			t.Fatalf("outcome = %+v host = %+v", outcome, f.host(t))
		}
	})
	t.Run("expiry removes a stopped preview", func(t *testing.T) {
		f := newRunStateFixture(t, func(host *journal.PreviewHost) {
			host.RunState = journal.PreviewHostStopped
			host.ExpiresAt = time.Now().Add(-time.Second)
		})
		if err := f.d.expirePreviewHosts(context.Background(), v1.PreviewHostedDestroyExpired); err != nil {
			t.Fatal(err)
		}
		if host := f.host(t); host.State != journal.PreviewHostDestroyed || !slices.Contains(f.controller.entries(), "recover "+f.deploy.PreviewID) {
			t.Fatalf("host = %+v log = %v", host, f.controller.entries())
		}
	})
}

func TestHostedStopAndStartFailureAndRecovery(t *testing.T) {
	for _, action := range []v1.PreviewLifecycleAction{v1.PreviewLifecycleStop, v1.PreviewLifecycleStart} {
		t.Run(string(action)+" with a missing container marks the host uncertain", func(t *testing.T) {
			f := newRunStateFixture(t, keepHost)
			f.controller.setResult(action, previewhost.LifecycleResult{Outcome: v1.PreviewLifecycleResultOutcome{
				Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecycleResourceNotFound,
			}})
			if err := f.run(t, hostedRunStateCommand(action, f.deploy, "1"), "1"); err != nil {
				t.Fatal(err)
			}
			if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecyclePermanent || outcome.Code != v1.PreviewLifecycleResourceNotFound {
				t.Fatalf("outcome = %+v", outcome)
			}
			if host := f.host(t); host.State != journal.PreviewHostUncertain || host.DestroyReason != "" {
				t.Fatalf("host = %+v", host)
			}
			if err := f.d.expirePreviewHosts(context.Background(), v1.PreviewHostedDestroyExpired); err != nil {
				t.Fatal(err)
			}
			if host := f.host(t); host.State != journal.PreviewHostDestroyed {
				t.Fatalf("uncertain host was not cleaned: %+v", host)
			}
		})
	}
	t.Run("redeploy required from the controller leaves the host as it is", func(t *testing.T) {
		f := newRunStateFixture(t, keepHost)
		f.controller.setResult(v1.PreviewLifecycleStart, previewhost.LifecycleResult{Outcome: v1.PreviewLifecycleResultOutcome{
			Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecycleRedeployRequired,
		}})
		if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1"), "1"); err != nil {
			t.Fatal(err)
		}
		if host := f.host(t); host.State != journal.PreviewHostDeployed || host.RunState != journal.PreviewHostRunning {
			t.Fatalf("host = %+v", host)
		}
	})
	for _, runState := range []journal.PreviewHostRunState{journal.PreviewHostStopped, journal.PreviewHostRunning} {
		t.Run("restart in the middle of a start keeps the row when journal says "+string(runState), func(t *testing.T) {
			f := newRunStateFixture(t, func(host *journal.PreviewHost) { host.RunState = runState })
			if err := f.d.reconcilePreviewHostsAtStartup(context.Background()); err != nil {
				t.Fatal(err)
			}
			if host := f.host(t); host.State != journal.PreviewHostDeployed || host.RunState != runState {
				t.Fatalf("reconcile changed the row: %+v", host)
			}
			if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1"), "1"); err != nil {
				t.Fatal(err)
			}
			if host := f.host(t); host.RunState != journal.PreviewHostRunning || f.lastOutcome(t).Kind != v1.PreviewLifecycleSucceeded {
				t.Fatalf("next start host = %+v outcome = %+v", host, f.lastOutcome(t))
			}
			if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleDestroy, f.deploy, "2"), "2"); err != nil {
				t.Fatal(err)
			}
			if host := f.host(t); host.State != journal.PreviewHostDestroyed {
				t.Fatalf("destroy host = %+v", host)
			}
		})
	}
	t.Run("a start answer later than the lease is clamped", func(t *testing.T) {
		f := newRunStateFixture(t, func(host *journal.PreviewHost) { host.RunState = journal.PreviewHostStopped })
		f.controller.applyDelay = 600 * time.Millisecond
		start := hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1")
		start.PreviewLifecycle.LeaseExpiresAt = time.Now().UTC().Truncate(time.Millisecond).Add(300 * time.Millisecond)
		sealHostedPreviewLifecycle(start.PreviewLifecycle)
		if err := f.run(t, start, "1"); err != nil {
			t.Fatal(err)
		}
		lifecycles := f.lifecycleEvents()
		if len(lifecycles) != 1 {
			t.Fatalf("events = %+v", lifecycles)
		}
		event := lifecycles[0]
		if event.Outcome.Kind != v1.PreviewLifecycleUncertain || event.Outcome.Code != v1.PreviewLifecycleControllerTimeout ||
			!event.ObservedAt.Equal(start.PreviewLifecycle.LeaseExpiresAt) {
			t.Fatalf("event = %+v", event)
		}
	})
}
