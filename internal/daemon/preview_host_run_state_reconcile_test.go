package daemon

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/previewhost"
	"github.com/example/app-runner/internal/previewtunnel"
)

type runStateMatrixRow struct {
	name     string
	observed previewhost.RunStateObservation
	want     journal.PreviewHostRunState
}

func runStateMatrix(t *testing.T, journalled journal.PreviewHostRunState, rows []runStateMatrixRow) {
	t.Helper()
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			f := newReconcileFixture(t, withRunState(journalled))
			f.observer.setObservation(f.deploy.PreviewID, row.observed)
			before := f.host(t)
			f.pass(t)
			after := f.host(t)
			if after.RunState != row.want {
				t.Fatalf("run state = %q, want %q", after.RunState, row.want)
			}
			if row.want == journalled && !after.UpdatedAt.Equal(before.UpdatedAt) {
				t.Fatalf("a pass without a change wrote the row: %s -> %s", before.UpdatedAt, after.UpdatedAt)
			}
			if touched := f.observer.touched(); len(touched) != 0 {
				t.Fatalf("the pass called the controller beyond observation: %v", touched)
			}
			wantReports := 0
			if journalled == journal.PreviewHostRunning && row.want == journal.PreviewHostStopped {
				wantReports = 1
			}
			if sent, reports := f.sent.Load(), len(f.events.runStateReports()); sent != int32(wantReports) || reports != wantReports {
				t.Fatalf("the pass published %d events and %d run state reports, want %d", sent, reports, wantReports)
			}
		})
	}
}

func TestRunStateReconcileFromJournalRunning(t *testing.T) {
	runStateMatrix(t, journal.PreviewHostRunning, []runStateMatrixRow{
		{"1 all running", observation(obsRunning, obsRunning, obsRunning, obsRunning), journal.PreviewHostRunning},
		{"2 all stopped", observation(obsStopped, obsStopped, obsStopped, obsStopped), journal.PreviewHostStopped},
		{"3 app exited", observation(obsRunning, obsRunning, obsRunning, obsStopped), journal.PreviewHostRunning},
		{"4 one service missing", observation(obsStopped, obsMissing, obsStopped, obsStopped), journal.PreviewHostRunning},
		{"5 all missing", observation(obsMissing, obsMissing, obsMissing, obsMissing), journal.PreviewHostRunning},
		{"6 one foreign", observation(obsStopped, obsStopped, obsForeign, obsStopped), journal.PreviewHostRunning},
		{"7 one error", observation(obsStopped, obsError, obsStopped, obsStopped), journal.PreviewHostRunning},
	})
}

func TestRunStateReconcileFromJournalStopped(t *testing.T) {
	runStateMatrix(t, journal.PreviewHostStopped, []runStateMatrixRow{
		{"1 all running", observation(obsRunning, obsRunning, obsRunning), journal.PreviewHostRunning},
		{"2 one owned running", observation(obsStopped, obsRunning, obsStopped), journal.PreviewHostRunning},
		{"3 all stopped", observation(obsStopped, obsStopped, obsStopped), journal.PreviewHostStopped},
		{"4 one missing none running", observation(obsStopped, obsMissing, obsStopped), journal.PreviewHostStopped},
		{"5 all missing", observation(obsMissing, obsMissing, obsMissing), journal.PreviewHostStopped},
		{"6 running foreign", observation(obsForeign, obsStopped, obsStopped), journal.PreviewHostStopped},
		{"7 owned running and foreign", observation(obsForeign, obsRunning, obsStopped), journal.PreviewHostRunning},
		{"8 owned running and error", observation(obsRunning, obsError, obsStopped), journal.PreviewHostStopped},
	})
}

func reopenedDaemon(t *testing.T, d *Daemon) *Daemon {
	t.Helper()
	path := filepath.Join(d.cfg.StateDir, "journal.db")
	if err := d.journal.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := journal.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	return &Daemon{
		cfg: d.cfg, logger: d.logger, journal: reopened, eventSink: d.eventSink,
		previewHostController: d.previewHostController, previewTunnel: d.previewTunnel,
	}
}

func TestRunStateReconcileIsCauseAgnostic(t *testing.T) {
	t.Run("a runner restart with running containers changes nothing", func(t *testing.T) {
		f := newReconcileFixture(t, keepHost)
		before := f.host(t)
		restarted := reopenedDaemon(t, f.d)
		startPreviewHostLoopsForTest(t, restarted)
		awaitRunStatePasses(t, restarted, f.observer, 1)
		after := previewHostState(t, restarted, f.deploy.IdempotencyKey)
		if after.RunState != journal.PreviewHostRunning || !after.UpdatedAt.Equal(before.UpdatedAt) {
			t.Fatalf("restart changed the row: %+v", after)
		}
		if touched := f.observer.touched(); len(touched) != 0 {
			t.Fatalf("restart touched the controller: %v", touched)
		}
	})
	t.Run("a reboot with every container exited is recorded as stopped", func(t *testing.T) {
		f := newReconcileFixture(t, keepHost)
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
		restarted := reopenedDaemon(t, f.d)
		startPreviewHostLoopsForTest(t, restarted)
		awaitRunStatePasses(t, restarted, f.observer, 1)
		if after := previewHostState(t, restarted, f.deploy.IdempotencyKey); after.RunState != journal.PreviewHostStopped {
			t.Fatalf("row after reboot = %+v", after)
		}
	})
	t.Run("a clamped stop is corrected by the next pass", func(t *testing.T) {
		f := newReconcileFixture(t, keepHost)
		f.controller.setResult(v1.PreviewLifecycleStop, previewhost.LifecycleResult{Outcome: v1.PreviewLifecycleResultOutcome{
			Kind: v1.PreviewLifecycleUncertain, Code: v1.PreviewLifecycleControllerTimeout,
		}})
		if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStop, f.deploy, "1"), "1"); err != nil {
			t.Fatal(err)
		}
		if host := f.host(t); host.RunState != journal.PreviewHostRunning {
			t.Fatalf("clamped stop wrote %q", host.RunState)
		}
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
		f.pass(t)
		if host := f.host(t); host.RunState != journal.PreviewHostStopped {
			t.Fatalf("pass left %q", host.RunState)
		}
	})
}

func TestRunStateReconcileNeverStartsOrStopsAContainer(t *testing.T) {
	cases := map[string]func(t *testing.T, f reconcileFixture){
		"active with health checks in the plan": func(*testing.T, reconcileFixture) {},
		"paused":                                func(t *testing.T, f reconcileFixture) { pausePreviewHostingDaemon(t, f.d) },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			f := newReconcileFixture(t, keepHost)
			setup(t, f)
			f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
			for range 3 {
				f.pass(t)
			}
			if host := f.host(t); host.RunState != journal.PreviewHostStopped {
				t.Fatalf("host = %+v", host)
			}
			if touched := f.observer.touched(); len(touched) != 0 {
				t.Fatalf("passes touched the controller: %v", touched)
			}
			if observed := f.observer.observed(); len(observed) != 3 {
				t.Fatalf("observed = %v", observed)
			}
		})
	}
	t.Run("journal stopped with every container running", func(t *testing.T) {
		f := newReconcileFixture(t, withRunState(journal.PreviewHostStopped))
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsRunning))
		f.pass(t)
		if host := f.host(t); host.RunState != journal.PreviewHostRunning {
			t.Fatalf("host = %+v", host)
		}
		if touched := f.observer.touched(); len(touched) != 0 {
			t.Fatalf("pass touched the controller: %v", touched)
		}
	})
}

func TestStartupReconcileObservesRunStateLast(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	f.observer.ids = []string{"preview-orphan"}
	past := time.Now().Add(-time.Minute)
	insertPreviewHostRow(t, f.d, "preview-expired", "a", journal.PreviewHostDeployed, past, "")
	insertPreviewHostRow(t, f.d, "preview-uncertain", "b", journal.PreviewHostUncertain, time.Now().Add(time.Hour), "")
	startPreviewHostLoopsForTest(t, f.d)
	awaitRunStatePasses(t, f.d, f.observer, 1)
	want := []string{
		"list", "recover preview-orphan", "recover preview-expired", "recover preview-uncertain", "observe " + f.deploy.PreviewID,
	}
	if got := f.controller.entries(); !slices.Equal(got, want) {
		t.Fatalf("startup order = %v", got)
	}
}

func TestRunStateReconcileRunsOnItsOwnTickOnly(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	f.observer.setObservation(f.deploy.PreviewID, observation(obsError, obsError, obsError))
	ticks := make(chan time.Time)
	f.d.previewHostRunStateTick = ticks
	f.d.previewHostWake = make(chan struct{}, 1)
	if previewHostRunStateInterval != 5*time.Minute {
		t.Fatalf("interval = %s", previewHostRunStateInterval)
	}
	startPreviewHostLoopsForTest(t, f.d)
	awaitRunStatePasses(t, f.d, f.observer, 1)
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	insertPreviewHostRow(t, f.d, "preview-expired", "z", journal.PreviewHostDeployed, time.Now().Add(-time.Minute), "")
	f.d.wakePreviewHostReaper()
	waitUntil(t, "the expiry tick", func() bool { return slices.Contains(f.controller.entries(), "recover preview-expired") })
	if observed := f.observer.observed(); len(observed) != 1 {
		t.Fatalf("an expiry tick observed run state: %v", observed)
	}
	ticks <- time.Now()
	waitUntil(t, "the run state tick", func() bool { return len(f.observer.observed()) == 2 })
	waitUntil(t, "the run state write", func() bool { return f.host(t).RunState == journal.PreviewHostStopped })
}

func TestRunStateReconcileSelectsOnlyDeployedLiveHostsWithAPlan(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	future, past := time.Now().Add(time.Hour), time.Now().Add(-time.Minute)
	insert := func(id, key string, state journal.PreviewHostState, expires time.Time, reason v1.PreviewHostedDestroyReason, plan []byte) {
		deploy := *previewDeployCommandFor(id, key).PreviewDeploy
		insertHostedPreviewHost(t, f.d, deploy, func(host *journal.PreviewHost) {
			host.State, host.ExpiresAt, host.DestroyReason, host.RestartPlan = state, expires, reason, plan
		})
		f.observer.setObservation(id, allObserved(obsStopped))
	}
	insert("preview-deploying", "a", journal.PreviewHostDeploying, future, "", testRestartPlan)
	insert("preview-destroying", "b", journal.PreviewHostDestroying, future, v1.PreviewHostedDestroyExpired, testRestartPlan)
	insert("preview-destroyed", "c", journal.PreviewHostDestroyed, future, "", testRestartPlan)
	insert("preview-failed", "g", journal.PreviewHostFailed, future, "", testRestartPlan)
	insert("preview-uncertain", "e", journal.PreviewHostUncertain, future, "", testRestartPlan)
	insert("preview-uncertain-reason", "f", journal.PreviewHostUncertain, future, v1.PreviewHostedDestroyExpired, testRestartPlan)
	insert("preview-expired", "1", journal.PreviewHostDeployed, past, "", testRestartPlan)
	insert("preview-no-plan", "2", journal.PreviewHostDeployed, future, "", nil)
	insert("preview-bad-plan", "3", journal.PreviewHostDeployed, future, "", []byte(`{"schema_version":2}`))
	before := map[string]journal.PreviewHost{}
	hosts, err := f.d.journal.PreviewHostsInStates(context.Background(),
		journal.PreviewHostDeploying, journal.PreviewHostDeployed, journal.PreviewHostDestroying, journal.PreviewHostDestroyed,
		journal.PreviewHostFailed, journal.PreviewHostUncertain)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range hosts {
		before[host.IdempotencyKey] = host
	}
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	f.pass(t)
	if observed := f.observer.observed(); !slices.Equal(observed, []string{f.deploy.PreviewID}) {
		t.Fatalf("observed = %v", observed)
	}
	for key, host := range before {
		after := previewHostState(t, f.d, key)
		if key == f.deploy.IdempotencyKey {
			if after.RunState != journal.PreviewHostStopped {
				t.Fatalf("in-scope host = %+v", after)
			}
			continue
		}
		if !after.UpdatedAt.Equal(host.UpdatedAt) || after.RunState != host.RunState || after.State != host.State {
			t.Fatalf("out-of-scope host %s was written: %+v", host.PreviewID, after)
		}
	}
}

type journalCheckingTunnel struct {
	*fakePreviewTunnel
	t      *testing.T
	d      *Daemon
	key    string
	states []journal.PreviewHostRunState
}

func (tunnel *journalCheckingTunnel) ResetPreview(previewID string) {
	host, _, _ := tunnel.d.journal.PreviewHostByIdempotencyKey(context.Background(), tunnel.key)
	tunnel.states = append(tunnel.states, host.RunState)
	tunnel.fakePreviewTunnel.ResetPreview(previewID)
}

func TestRunStateReconcileResetsTheTunnelOnlyWhenItRecordsStopped(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	tunnel := &journalCheckingTunnel{fakePreviewTunnel: newFakePreviewTunnel(), t: t, d: f.d, key: f.deploy.IdempotencyKey}
	f.d.previewTunnel = tunnel
	ingress := &recordingIngress{address: "127.0.0.1:41234"}
	resolver := previewTunnelResolver{hosts: f.d.journal, ingress: ingress, now: time.Now}
	open := previewtunnel.OpenRequest{PreviewID: f.deploy.PreviewID, PreviewKey: f.deploy.PreviewKey}
	f.pass(t)
	if ids := tunnel.resetIDs(); len(ids) != 0 {
		t.Fatalf("a pass without a change reset %v", ids)
	}
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	f.pass(t)
	if ids := tunnel.resetIDs(); !slices.Equal(ids, []string{f.deploy.PreviewID}) ||
		!slices.Equal(tunnel.states, []journal.PreviewHostRunState{journal.PreviewHostStopped}) {
		t.Fatalf("resets = %v journal at reset = %v", ids, tunnel.states)
	}
	ingress.calls = nil
	if _, ok := resolver.Resolve(context.Background(), open); ok || len(ingress.calls) != 0 {
		t.Fatalf("a stopped preview resolved or located its ingress: %v", ingress.calls)
	}
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsRunning))
	f.pass(t)
	if ids := tunnel.resetIDs(); len(ids) != 1 {
		t.Fatalf("recording running reset the tunnel: %v", ids)
	}
	if address, ok := resolver.Resolve(context.Background(), open); !ok || address != ingress.address {
		t.Fatalf("a running preview did not resolve: %q %v", address, ok)
	}
}

func TestRunStateReconcileWritesOnlyTheRunState(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	before := f.host(t)
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	f.pass(t)
	after := f.host(t)
	if after.RunState != journal.PreviewHostStopped {
		t.Fatalf("host = %+v", after)
	}
	after.RunState, after.UpdatedAt = before.RunState, before.UpdatedAt
	if !hostsEqual(before, after) {
		t.Fatalf("pass changed more than the run state:\nbefore %+v\nafter  %+v", before, after)
	}
	t.Run("extend keeps it stopped", func(t *testing.T) {
		extend := hostedRunStateCommand(v1.PreviewLifecycleExtend, f.deploy, "1")
		if err := f.run(t, extend, "1"); err != nil {
			t.Fatal(err)
		}
		if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded || outcome.ResourceState.Kind != v1.PreviewLifecycleResourceActive {
			t.Fatalf("extend = %+v", outcome)
		}
		if host := f.host(t); host.RunState != journal.PreviewHostStopped {
			t.Fatalf("host = %+v", host)
		}
	})
	t.Run("expiry destroys it with one expired event", func(t *testing.T) {
		f.d.now = func() time.Time { return time.Now().Add(30 * 24 * time.Hour) }
		if err := f.d.expirePreviewHosts(context.Background(), v1.PreviewHostedDestroyExpired); err != nil {
			t.Fatal(err)
		}
		destroyed, _, _ := f.events.snapshot()
		if len(destroyed) != 1 || destroyed[0].Reason != v1.PreviewHostedDestroyExpired || destroyed[0].PreviewID != f.deploy.PreviewID {
			t.Fatalf("destroyed = %+v", destroyed)
		}
		if host := f.host(t); host.State != journal.PreviewHostDestroyed || !slices.Contains(f.controller.entries(), "recover "+f.deploy.PreviewID) {
			t.Fatalf("host = %+v", host)
		}
	})
	t.Run("the app destroy of a reconciled preview succeeds", func(t *testing.T) {
		g := newReconcileFixture(t, keepHost)
		g.observer.setObservation(g.deploy.PreviewID, allObserved(obsStopped))
		g.pass(t)
		if err := g.run(t, hostedRunStateCommand(v1.PreviewLifecycleDestroy, g.deploy, "1"), "1"); err != nil {
			t.Fatal(err)
		}
		if outcome := g.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded || g.host(t).State != journal.PreviewHostDestroyed {
			t.Fatalf("destroy = %+v host = %+v", outcome, g.host(t))
		}
	})
}

func hostsEqual(a, b journal.PreviewHost) bool {
	return a.PreviewID == b.PreviewID && a.PreviewKey == b.PreviewKey && a.IdempotencyKey == b.IdempotencyKey &&
		a.OperationDigest == b.OperationDigest && a.OrganizationID == b.OrganizationID && a.ProjectID == b.ProjectID &&
		a.ExecutionManifestID == b.ExecutionManifestID && a.ExecutionManifestDigest == b.ExecutionManifestDigest &&
		a.CommitSetDigest == b.CommitSetDigest && a.BlueprintID == b.BlueprintID && a.BlueprintVersion == b.BlueprintVersion &&
		a.BlueprintDigest == b.BlueprintDigest && a.MemoryMB == b.MemoryMB && a.OriginalExpiresAt.Equal(b.OriginalExpiresAt) &&
		a.ExpiresAt.Equal(b.ExpiresAt) && a.State == b.State && string(a.Result) == string(b.Result) &&
		a.DestroyReason == b.DestroyReason && a.RunState == b.RunState && string(a.RestartPlan) == string(b.RestartPlan) &&
		a.CreatedAt.Equal(b.CreatedAt) && a.UpdatedAt.Equal(b.UpdatedAt)
}

func TestRunStateReconcileWhilePaused(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	pausePreviewHostingDaemon(t, f.d)
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	f.pass(t)
	if host := f.host(t); host.RunState != journal.PreviewHostStopped {
		t.Fatalf("paused pass left %+v", host)
	}
	if !f.d.Paused() {
		t.Fatal("the pass changed the pause state")
	}
	start := hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1")
	if reason := commandRejectionReason(f.run(t, start, "1")); reason != v1.CommandAckReasonRunnerPaused {
		t.Fatalf("paused start reason = %q", reason)
	}
	if sent, reports := f.sent.Load(), f.events.runStateReports(); sent != 1 || len(reports) != 1 ||
		reports[0].PreviewID != f.deploy.PreviewID {
		t.Fatalf("pass or refusal published %d events, run state reports %+v", sent, reports)
	}
}

func TestLifecycleAfterTheReconcileRecordedStopped(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	f.pass(t)
	if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStop, f.deploy, "1"), "1"); err != nil {
		t.Fatal(err)
	}
	if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded || outcome.ResourceState.Kind != v1.PreviewLifecycleResourceStopped {
		t.Fatalf("stop = %+v", outcome)
	}
	if applied := f.controller.applied(); applied != 0 {
		t.Fatalf("stop of a reconciled preview reached the controller: %v", f.controller.entries())
	}
	if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "2"), "2"); err != nil {
		t.Fatal(err)
	}
	outcome := f.lastOutcome(t)
	if outcome.Kind != v1.PreviewLifecycleSucceeded || outcome.ResourceState.Kind != v1.PreviewLifecycleResourceStarted ||
		len(outcome.ResourceState.Checks) != 1 {
		t.Fatalf("start = %+v", outcome)
	}
	if host := f.host(t); host.RunState != journal.PreviewHostRunning || f.controller.applied() != 1 {
		t.Fatalf("host = %+v log = %v", host, f.controller.entries())
	}
}

func TestRunStateReconcilePublishesOnlyTheStopReportAndKeepsTheProtocol(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	f.pass(t)
	reports := f.events.runStateReports()
	if len(reports) != 1 {
		t.Fatalf("reports = %+v", reports)
	}
	f.d.OnEventAck(context.Background(), v1.PreviewHostedRunStateEventID(reports[0].PreviewID, reports[0].IdempotencyKey, reports[0].ObservedAt))
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsRunning))
	f.pass(t)
	if sent := f.sent.Load(); sent != 1 || len(f.events.runStateReports()) != 1 {
		t.Fatalf("passes published %d events", sent)
	}
	capability := f.d.previewHostingCapability()
	want := []v1.PreviewLifecycleAction{
		"deploy", v1.PreviewLifecycleExtend, v1.PreviewLifecycleDestroy, "observe", v1.PreviewLifecycleStop, v1.PreviewLifecycleStart,
	}
	if capability == nil || !slices.Equal(capability.Actions, want) {
		t.Fatalf("capability = %+v", capability)
	}
}

func TestRunStateReconcileFailureAndRecovery(t *testing.T) {
	t.Run("docker unavailable for the whole pass", func(t *testing.T) {
		f := newReconcileFixture(t, keepHost)
		second := *previewDeployCommandFor("preview-second", "s").PreviewDeploy
		insertHostedPreviewHost(t, f.d, second, func(host *journal.PreviewHost) { host.RestartPlan = testRestartPlan })
		unavailable := observation(obsError, obsError, obsError)
		f.observer.setObservation(f.deploy.PreviewID, unavailable)
		f.observer.setObservation(second.PreviewID, unavailable)
		before := f.host(t)
		f.pass(t)
		if after := f.host(t); !after.UpdatedAt.Equal(before.UpdatedAt) {
			t.Fatalf("unavailable docker wrote %+v", after)
		}
		if warns := f.logs.messages(t, "WARN", "hosted preview run state unobservable"); len(warns) != 1 {
			t.Fatalf("warn lines = %v", warns)
		}
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
		f.pass(t)
		if host := f.host(t); host.RunState != journal.PreviewHostStopped {
			t.Fatalf("host after docker returned = %+v", host)
		}
	})
	t.Run("docker unavailable at startup", func(t *testing.T) {
		f := newReconcileFixture(t, keepHost)
		f.observer.setObservation(f.deploy.PreviewID, observation(obsError, obsError, obsError))
		f.d.previewHostRunStateTick = make(chan time.Time)
		startPreviewHostLoopsForTest(t, f.d)
		awaitRunStatePasses(t, f.d, f.observer, 1)
		if host := f.host(t); host.RunState != journal.PreviewHostRunning {
			t.Fatalf("startup wrote %+v", host)
		}
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
		f.pass(t)
		if host := f.host(t); host.RunState != journal.PreviewHostStopped {
			t.Fatalf("periodic pass left %+v", host)
		}
	})
	t.Run("a journal write error is retried by the next pass", func(t *testing.T) {
		f := newReconcileFixture(t, keepHost)
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
		before := f.host(t)
		f.d.journal.SetMaxBytes(1)
		if err := f.d.reconcilePreviewHostRunStates(context.Background()); err == nil {
			t.Fatal("a failed journal write was not reported")
		}
		f.d.journal.SetMaxBytes(512 << 20)
		if after := f.host(t); !hostsEqual(before, after) {
			t.Fatalf("failed write changed the row: %+v", after)
		}
		if ids := f.tunnel.resetIDs(); len(ids) != 0 {
			t.Fatalf("failed write reset the tunnel: %v", ids)
		}
		f.pass(t)
		if host := f.host(t); host.RunState != journal.PreviewHostStopped {
			t.Fatalf("retry left %+v", host)
		}
	})
	t.Run("shutdown during observation writes nothing", func(t *testing.T) {
		f := newReconcileFixture(t, keepHost)
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
		ctx, cancel := context.WithCancel(context.Background())
		f.observer.setHook(func(context.Context, journal.PreviewHost) { cancel() })
		before := f.host(t)
		_ = f.d.reconcilePreviewHostRunStates(ctx)
		if after := f.host(t); !hostsEqual(before, after) {
			t.Fatalf("cancelled pass wrote %+v", after)
		}
	})
	t.Run("the observation deadline is bounded", func(t *testing.T) {
		f := newReconcileFixture(t, keepHost)
		var remaining time.Duration
		f.observer.setHook(func(ctx context.Context, _ journal.PreviewHost) {
			deadline, _ := ctx.Deadline()
			remaining = time.Until(deadline)
		})
		f.pass(t)
		if remaining <= 0 || remaining > previewHostRunStateObserveTimeout {
			t.Fatalf("observation deadline in %s", remaining)
		}
	})
}

func TestRunStateReconcileLogsOnlySafeFields(t *testing.T) {
	f := newReconcileFixture(t, keepHost)
	f.observer.setObservation(f.deploy.PreviewID, observation(obsMissing, obsForeign, obsStopped))
	f.pass(t)
	f.pass(t)
	warns := f.logs.messages(t, "WARN", "hosted preview containers missing or foreign")
	if len(warns) != 1 || warns[0]["preview_id"] != f.deploy.PreviewID || warns[0]["roles"] != "gateway,service" {
		t.Fatalf("warn lines = %v", warns)
	}
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	f.pass(t)
	infos := f.logs.messages(t, "INFO", "hosted preview run state reconciled")
	if len(infos) != 1 || infos[0]["preview_id"] != f.deploy.PreviewID || infos[0]["from"] != "running" ||
		infos[0]["to"] != "stopped" || infos[0]["classification"] != "all_stopped" {
		t.Fatalf("info lines = %v", infos)
	}
	allowed := []string{"time", "level", "msg", "preview_id", "roles", "from", "to", "classification", "previews"}
	host := f.host(t)
	for _, record := range f.logs.records(t) {
		for key, value := range record {
			if !slices.Contains(allowed, key) {
				t.Fatalf("log line carries %q: %v", key, record)
			}
			text, _ := value.(string)
			for _, secret := range []string{string(host.RestartPlan), "pg_isready", host.PreviewKey, host.IdempotencyKey} {
				if text != "" && strings.Contains(text, secret) {
					t.Fatalf("log line leaks %q: %v", secret, record)
				}
			}
		}
	}
}
