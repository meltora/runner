package daemon

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
)

func failPreviewHostRunStateUpdates(t *testing.T, d *Daemon) func() {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(d.cfg.StateDir, "journal.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TRIGGER test_fail_run_state BEFORE UPDATE OF run_state ON preview_hosts
		BEGIN SELECT RAISE(ABORT, 'injected run state failure'); END`); err != nil {
		t.Fatal(err)
	}
	return func() {
		if _, err := db.Exec(`DROP TRIGGER test_fail_run_state`); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStartAdmissionJournalErrorRejectsWithoutRegisteringOrCallingTheController(t *testing.T) {
	f := newRunStateFixture(t, func(host *journal.PreviewHost) { host.RunState = journal.PreviewHostStopped })
	restore := failPreviewHostRunStateUpdates(t, f.d)
	start := hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "1")
	if reason := commandRejectionReason(f.run(t, start, "1")); reason != v1.CommandAckReasonInternalRejection {
		t.Fatalf("rejection reason = %q", reason)
	}
	if f.controller.applied() != 0 {
		t.Fatalf("controller was called: %v", f.controller.entries())
	}
	if len(f.lifecycleEvents()) != 0 {
		t.Fatalf("a result was published: %+v", f.lifecycleEvents())
	}
	if !f.d.previewHostMu.TryLock() {
		t.Fatal("previewHostMu is still held after the rejection")
	}
	starting := f.d.previewHostStartingLocked(f.deploy.IdempotencyKey)
	registered := len(f.d.previewHostStarts)
	f.d.previewHostMu.Unlock()
	if starting || registered != 0 {
		t.Fatalf("start registered = %v entries = %d", starting, registered)
	}
	if host := f.host(t); host.State != journal.PreviewHostDeployed || host.RunState != journal.PreviewHostStopped {
		t.Fatalf("host = %+v", host)
	}
	_, found, err := f.d.journal.PreviewHostedLifecycleResultByKey(context.Background(), start.PreviewLifecycle.IdempotencyKey)
	if err != nil || found {
		t.Fatalf("rejection journalled = %v err = %v", found, err)
	}
	restore()
	if err := f.run(t, start, "1"); err != nil {
		t.Fatal(err)
	}
	if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded || f.controller.applied() != 1 {
		t.Fatalf("retried start outcome = %+v log = %v", outcome, f.controller.entries())
	}
	if host := f.host(t); host.RunState != journal.PreviewHostRunning {
		t.Fatalf("host after the retried start = %+v", host)
	}
}
