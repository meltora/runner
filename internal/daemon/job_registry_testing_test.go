package daemon

import (
	"context"
	"os"
	"testing"

	"github.com/example/app-runner/internal/hostcapacity"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/lease"
)

const testGiB = int64(1) << 30

func TestMain(m *testing.M) {
	readSystemJobHost = func() (hostcapacity.Host, error) {
		return hostcapacity.Host{MemTotalBytes: 4 * testGiB, MemAvailableBytes: 2 * testGiB, CPUs: 1, MemorySource: hostcapacity.MemoryFromMeminfo}, nil
	}
	os.Exit(m.Run())
}

func (d *Daemon) soleActiveJob() *jobRunner {
	for _, jr := range d.activeJobs {
		return jr
	}
	return nil
}

func (d *Daemon) setSoleActiveJob(jr *jobRunner) {
	d.activeJobs = map[string]*jobRunner{}
	if jr != nil {
		d.activeJobs[jr.job.AttemptID] = jr
	}
}

func (d *Daemon) soleLease() *lease.Lease {
	all := d.leases.All()
	if len(all) == 0 {
		return nil
	}
	current := all[0]
	return &current
}

func (d *Daemon) anyLeaseRecovered() bool {
	return len(d.recoveredAttemptIDs()) != 0
}

func (d *Daemon) cancelSoleActiveJob(reason string) {
	d.jobMu.Lock()
	jr := d.soleActiveJob()
	d.jobMu.Unlock()
	if jr != nil {
		d.cancelActiveJob(jr.job.AttemptID, reason)
	}
}

func loadSoleLease(ctx context.Context, j *journal.Journal) (*lease.Lease, error) {
	all, err := j.LoadLeases(ctx)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	return &all[0], nil
}
