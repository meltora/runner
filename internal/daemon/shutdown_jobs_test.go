package daemon

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/example/app-runner/internal/journal"
)

func blockingFirstEventDaemon(t *testing.T) (*Daemon, chan struct{}, chan struct{}) {
	t.Helper()
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	d := swapRaceDaemon(t, func(ctx context.Context, _ any) error {
		first := false
		once.Do(func() { first = true })
		if !first {
			return nil
		}
		close(entered)
		<-release
		return nil
	})
	return d, entered, release
}

func savedLeaseCount(t *testing.T, d *Daemon) int {
	t.Helper()
	reopened, err := journal.Open(filepath.Join(d.cfg.StateDir, "journal.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reopened.Close() }()
	leases, err := reopened.LoadLeases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return len(leases)
}

func TestShutdownWaitsForAFinishingJobBeforeTheJournalCloses(t *testing.T) {
	d, entered, release := blockingFirstEventDaemon(t)
	if err := d.startJobWithReviewFeedbackContinuation(context.Background(), swapRaceJob(0), nil, nil); err != nil {
		t.Fatal(err)
	}
	<-entered
	go func() {
		time.Sleep(100 * time.Millisecond)
		close(release)
	}()
	d.shutdownAfterRun()
	if count := savedLeaseCount(t, d); count != 0 {
		t.Fatalf("job finishing at shutdown left %d saved leases because the journal closed under it", count)
	}
}

func TestShutdownStopsWaitingForJobsAfterTheBound(t *testing.T) {
	d, entered, release := blockingFirstEventDaemon(t)
	d.jobShutdownWait = 200 * time.Millisecond
	if err := d.startJobWithReviewFeedbackContinuation(context.Background(), swapRaceJob(0), nil, nil); err != nil {
		t.Fatal(err)
	}
	<-entered
	started := time.Now()
	d.shutdownAfterRun()
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("shutdown waited %s past the job wait bound", elapsed)
	}
	close(release)
	waitForNoActiveJob(t, d)
	d.jobGoroutines.Wait()
	if count := savedLeaseCount(t, d); count != 1 {
		t.Fatalf("late job wrote to the closed journal: saved leases = %d", count)
	}
}

func TestJournalWritesAfterCloseFailWithoutPanicking(t *testing.T) {
	d := swapRaceDaemon(t, nil)
	_ = d.journal.Close()
	if err := d.journal.ClearLease(context.Background(), "attempt-late"); err == nil {
		t.Fatal("write to a closed journal succeeded")
	}
}
