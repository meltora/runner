package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/previewhost"
	"github.com/example/app-runner/internal/validation"
)

const testRunStateRunnerID = "runner-run-state-test"

func newReportFixture(t *testing.T) (reconcileFixture, time.Time) {
	t.Helper()
	f := newReconcileFixture(t, keepHost)
	f.d.runnerID = testRunStateRunnerID
	observedAt := time.Now().Add(time.Minute).Truncate(time.Second).Add(250*time.Millisecond + 999)
	f.d.now = func() time.Time { return observedAt }
	return f, observedAt
}

func (f reconcileFixture) expectedReport(observedAt time.Time) v1.PreviewHostedRunStateEvent {
	return v1.NewPreviewHostedRunStateEvent(v1.PreviewHostedDestroyedSubject{
		PreviewID: f.deploy.PreviewID, OrganizationID: f.deploy.OrganizationID, ProjectID: f.deploy.ProjectID,
		PreviewKey: f.deploy.PreviewKey, IdempotencyKey: f.deploy.IdempotencyKey,
	}, observedAt)
}

func (f reconcileFixture) reportID(observedAt time.Time) string {
	return v1.PreviewHostedRunStateEventID(f.deploy.PreviewID, f.deploy.IdempotencyKey, observedAt)
}

func (f reconcileFixture) pendingReports(t *testing.T) []journal.Record {
	t.Helper()
	pending, err := f.d.journal.UnackedEventsWithIDPrefix(context.Background(), v1.PreviewHostedRunStateEventIDPrefix, 100)
	if err != nil {
		t.Fatal(err)
	}
	return pending
}

func storedReportRecords(t *testing.T, d *Daemon) []journal.Record {
	t.Helper()
	var records []journal.Record
	err := d.replayUnacked(context.Background(), func(envelope v1.Envelope) error {
		raw, ok := envelope.Payload.(json.RawMessage)
		if !ok {
			t.Fatalf("replayed payload is %T", envelope.Payload)
		}
		var head struct {
			Kind string `json:"kind"`
		}
		if err := json.Unmarshal(raw, &head); err != nil {
			t.Fatal(err)
		}
		if head.Kind == v1.EventPreviewHostedRunState {
			records = append(records, journal.Record{ID: envelope.ID, Payload: slices.Clone(raw)})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func TestRunStateReportCarriesTheAppContractForACommittedStop(t *testing.T) {
	f, observedAt := newReportFixture(t)
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	f.pass(t)
	want := f.expectedReport(observedAt)
	reports := f.events.runStateReports()
	if len(reports) != 1 || reports[0] != want {
		t.Fatalf("reports = %+v, want %+v", reports, want)
	}
	if err := validation.PreviewHostedRunStateEvent(reports[0]); err != nil {
		t.Fatal(err)
	}
	if !reports[0].ObservedAt.Equal(observedAt.UTC().Truncate(time.Millisecond)) || reports[0].RunState != v1.PreviewHostedRunStateStopped {
		t.Fatalf("report = %+v", reports[0])
	}
	pending := f.pendingReports(t)
	if len(pending) != 1 || pending[0].ID != f.reportID(observedAt) {
		t.Fatalf("pending = %+v", pending)
	}
	var envelope struct {
		Version  int             `json:"version"`
		Type     string          `json:"type"`
		ID       string          `json:"id"`
		SentAt   time.Time       `json:"sent_at"`
		RunnerID string          `json:"runner_id"`
		Payload  json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(pending[0].Payload, &envelope); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if envelope.Version != v1.ProtocolVersion || envelope.Type != string(v1.TypeEvent) || envelope.ID != pending[0].ID ||
		envelope.RunnerID != testRunStateRunnerID || envelope.SentAt.IsZero() || !bytes.Equal(envelope.Payload, encoded) {
		t.Fatalf("stored envelope = %s", pending[0].Payload)
	}
	if host := f.host(t); host.RunState != journal.PreviewHostStopped {
		t.Fatalf("host = %+v", host)
	}
}

func TestRunStateReportIsOnlyForRunningToStopped(t *testing.T) {
	cases := map[string]struct {
		journalled journal.PreviewHostRunState
		observed   previewhost.RunStateObservation
		want       journal.PreviewHostRunState
	}{
		"stopped to running":    {journal.PreviewHostStopped, allObserved(obsRunning), journal.PreviewHostRunning},
		"running stays running": {journal.PreviewHostRunning, allObserved(obsRunning), journal.PreviewHostRunning},
		"stopped stays stopped": {journal.PreviewHostStopped, allObserved(obsStopped), journal.PreviewHostStopped},
		"partial stays running": {journal.PreviewHostRunning, observation(obsRunning, obsRunning, obsStopped), journal.PreviewHostRunning},
		"missing stays running": {journal.PreviewHostRunning, observation(obsStopped, obsMissing, obsStopped), journal.PreviewHostRunning},
		"foreign stays running": {journal.PreviewHostRunning, observation(obsStopped, obsForeign, obsStopped), journal.PreviewHostRunning},
		"error stays running":   {journal.PreviewHostRunning, observation(obsStopped, obsError, obsStopped), journal.PreviewHostRunning},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newReconcileFixture(t, withRunState(tc.journalled))
			f.observer.setObservation(f.deploy.PreviewID, tc.observed)
			f.pass(t)
			if host := f.host(t); host.RunState != tc.want {
				t.Fatalf("run state = %q, want %q", host.RunState, tc.want)
			}
			if reports := f.events.runStateReports(); len(reports) != 0 {
				t.Fatalf("reports = %+v", reports)
			}
			if pending := f.pendingReports(t); len(pending) != 0 {
				t.Fatalf("pending = %+v", pending)
			}
		})
	}
}

func TestRunStateReportIsNotSentForAStopTheAppCommanded(t *testing.T) {
	f, _ := newReportFixture(t)
	if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStop, f.deploy, "1"), "1"); err != nil {
		t.Fatal(err)
	}
	if host := f.host(t); host.RunState != journal.PreviewHostStopped {
		t.Fatalf("host = %+v", host)
	}
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	f.pass(t)
	if reports := f.events.runStateReports(); len(reports) != 0 {
		t.Fatalf("an app stop was reported: %+v", reports)
	}
}

func TestRunStateReportIsDurableBeforeDeliveryAndReplaysAfterARestart(t *testing.T) {
	f, observedAt := newReportFixture(t)
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	var attempts int
	var mu sync.Mutex
	sink := f.d.eventSink
	f.d.eventSink = func(ctx context.Context, payload any) error {
		if _, ok := payload.(v1.PreviewHostedRunStateEvent); ok {
			mu.Lock()
			attempts++
			mu.Unlock()
			if host := f.host(t); host.RunState != journal.PreviewHostStopped {
				t.Errorf("delivery before the commit: %+v", host)
			}
			if pending := f.pendingReports(t); len(pending) != 1 {
				t.Errorf("delivery before the durable record: %+v", pending)
			}
			return errors.New("control plane unreachable")
		}
		return sink(ctx, payload)
	}
	f.pass(t)
	if attempts != 1 {
		t.Fatalf("attempts = %d", attempts)
	}
	original := f.pendingReports(t)
	if len(original) != 1 || original[0].ID != f.reportID(observedAt) {
		t.Fatalf("pending = %+v", original)
	}
	var stored struct {
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(original[0].Payload, &stored); err != nil {
		t.Fatal(err)
	}

	restarted := reopenedDaemon(t, f.d)
	restarted.now = func() time.Time { return observedAt.Add(time.Hour) }
	replayed := storedReportRecords(t, restarted)
	if len(replayed) != 1 || replayed[0].ID != original[0].ID || !bytes.Equal(replayed[0].Payload, stored.Payload) {
		t.Fatalf("replayed = %+v", replayed)
	}

	events := capturePreviewHostingEvents(restarted)
	if err := restarted.reconcilePreviewHostRunStates(context.Background()); err != nil {
		t.Fatal(err)
	}
	reports := events.runStateReports()
	if len(reports) != 1 || reports[0] != f.expectedReport(observedAt) {
		t.Fatalf("resent = %+v", reports)
	}
	pending, err := restarted.journal.UnackedEventsWithIDPrefix(context.Background(), v1.PreviewHostedRunStateEventIDPrefix, 100)
	if err != nil || len(pending) != 1 || !bytes.Equal(pending[0].Payload, original[0].Payload) {
		t.Fatalf("pending after restart = %+v err=%v", pending, err)
	}
}

func TestRunStateReportRetriesUntilTheAppAcknowledges(t *testing.T) {
	f, observedAt := newReportFixture(t)
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	f.pass(t)
	id := f.reportID(observedAt)
	if err := f.d.OnEventRejected(context.Background(), id, "runner_event_rejected"); err != nil {
		t.Fatal(err)
	}
	f.pass(t)
	reports := f.events.runStateReports()
	if len(reports) != 2 || reports[0] != reports[1] {
		t.Fatalf("a rejected report was not resent identically: %+v", reports)
	}
	warns := f.logs.messages(t, "WARN", "hosted preview run state report rejected")
	if len(warns) != 1 || warns[0]["event_id"] != id || warns[0]["code"] != "runner_event_rejected" {
		t.Fatalf("warn lines = %v", warns)
	}
	f.d.OnEventAck(context.Background(), id)
	if pending := f.pendingReports(t); len(pending) != 0 {
		t.Fatalf("pending after ack = %+v", pending)
	}
	infos := f.logs.messages(t, "INFO", "hosted preview run state report acknowledged")
	if len(infos) != 1 || infos[0]["event_id"] != id {
		t.Fatalf("info lines = %v", infos)
	}
	f.pass(t)
	f.pass(t)
	if reports := f.events.runStateReports(); len(reports) != 2 {
		t.Fatalf("an acknowledged report was resent: %d", len(reports))
	}
	if found, err := f.d.journal.HasRecord(context.Background(), id); err != nil || !found {
		t.Fatalf("the acknowledged record vanished: found=%v err=%v", found, err)
	}
}

func TestRunStateReportIsNotRecordedWhenTheCommitFails(t *testing.T) {
	f, _ := newReportFixture(t)
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	before := f.host(t)
	f.d.journal.SetMaxBytes(1)
	if err := f.d.reconcilePreviewHostRunStates(context.Background()); err == nil {
		t.Fatal("a failed journal write was not reported")
	}
	f.d.journal.SetMaxBytes(512 << 20)
	if after := f.host(t); !hostsEqual(before, after) {
		t.Fatalf("failed commit changed the row: %+v", after)
	}
	if pending := f.pendingReports(t); len(pending) != 0 {
		t.Fatalf("failed commit left a report: %+v", pending)
	}
	if reports := f.events.runStateReports(); len(reports) != 0 {
		t.Fatalf("failed commit sent a report: %+v", reports)
	}
	f.pass(t)
	if reports := f.events.runStateReports(); len(reports) != 1 {
		t.Fatalf("retry reports = %+v", reports)
	}
}

func TestRunStateReportYieldsToEmergencyStopDestroyAndExpiry(t *testing.T) {
	assertNoReport := func(t *testing.T, f reconcileFixture) {
		t.Helper()
		if reports := f.events.runStateReports(); len(reports) != 0 {
			t.Fatalf("reports = %+v", reports)
		}
		if pending := f.pendingReports(t); len(pending) != 0 {
			t.Fatalf("pending = %+v", pending)
		}
	}
	t.Run("emergency stop during observation", func(t *testing.T) {
		f, _ := newReportFixture(t)
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
		block := f.blockObservation(f.deploy.PreviewID)
		done := f.passInBackground()
		block.awaitEntered(t)
		timed(t, "emergency stop", func() error { return f.d.emergencyStopPreviewHosts(context.Background()) })
		if err := block.finish(t, done); err != nil {
			t.Fatal(err)
		}
		assertNoReport(t, f)
	})
	t.Run("app destroy during observation", func(t *testing.T) {
		f, _ := newReportFixture(t)
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
		block := f.blockObservation(f.deploy.PreviewID)
		done := f.passInBackground()
		block.awaitEntered(t)
		timed(t, "destroy", func() error {
			return f.run(t, hostedRunStateCommand(v1.PreviewLifecycleDestroy, f.deploy, "1"), "1")
		})
		if err := block.finish(t, done); err != nil {
			t.Fatal(err)
		}
		if host := f.host(t); host.State != journal.PreviewHostDestroyed {
			t.Fatalf("host = %+v", host)
		}
		assertNoReport(t, f)
	})
	t.Run("expiry during observation", func(t *testing.T) {
		f, _ := newReportFixture(t)
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
		expiredAt := f.host(t).ExpiresAt.Add(time.Second)
		f.observer.setHook(func(context.Context, journal.PreviewHost) {
			f.d.now = func() time.Time { return expiredAt }
		})
		f.pass(t)
		if host := f.host(t); host.RunState != journal.PreviewHostRunning {
			t.Fatalf("expired host = %+v", host)
		}
		assertNoReport(t, f)
	})
	t.Run("a report committed before an emergency stop precedes the destroyed event", func(t *testing.T) {
		f, observedAt := newReportFixture(t)
		var order []string
		var mu sync.Mutex
		sink := f.d.eventSink
		f.d.eventSink = func(ctx context.Context, payload any) error {
			mu.Lock()
			switch payload.(type) {
			case v1.PreviewHostedRunStateEvent:
				order = append(order, "run_state")
			case v1.PreviewHostedDestroyedEvent:
				order = append(order, "destroyed")
			}
			mu.Unlock()
			return sink(ctx, payload)
		}
		f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
		f.pass(t)
		if err := f.d.emergencyStopPreviewHosts(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := f.d.reapPreviewHosts(context.Background()); err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		defer mu.Unlock()
		if !slices.Equal(order, []string{"run_state", "destroyed"}) {
			t.Fatalf("order = %v", order)
		}
		if reports := f.events.runStateReports(); len(reports) != 1 || reports[0] != f.expectedReport(observedAt) {
			t.Fatalf("reports = %+v", reports)
		}
		destroyed, _, _ := f.events.snapshot()
		if len(destroyed) != 1 || destroyed[0].Reason != v1.PreviewHostedDestroyEmergencyStop {
			t.Fatalf("destroyed = %+v", destroyed)
		}
	})
}

func TestRunStateReportLogsOnlySafeFields(t *testing.T) {
	f, observedAt := newReportFixture(t)
	f.observer.setObservation(f.deploy.PreviewID, allObserved(obsStopped))
	f.d.eventSink = func(context.Context, any) error { return errors.New("unreachable") }
	f.pass(t)
	id := f.reportID(observedAt)
	if err := f.d.OnEventRejected(context.Background(), id, "runner_event_rejected"); err != nil {
		t.Fatal(err)
	}
	f.d.OnEventAck(context.Background(), id)
	host := f.host(t)
	allowed := []string{"time", "level", "msg", "preview_id", "from", "to", "classification", "event_id", "code", "id"}
	for _, record := range f.logs.records(t) {
		for key, value := range record {
			if !slices.Contains(allowed, key) {
				t.Fatalf("log line carries %q: %v", key, record)
			}
			text, _ := value.(string)
			for _, secret := range []string{host.PreviewKey, host.IdempotencyKey, host.OrganizationID, host.ProjectID, string(host.RestartPlan)} {
				if text != "" && bytes.Contains([]byte(text), []byte(secret)) {
					t.Fatalf("log line leaks %q: %v", secret, record)
				}
			}
		}
	}
	if debug := f.logs.messages(t, "DEBUG", "hosted preview run state report queued for replay"); len(debug) != 1 || debug[0]["event_id"] != id {
		t.Fatalf("debug lines = %v", debug)
	}
}
