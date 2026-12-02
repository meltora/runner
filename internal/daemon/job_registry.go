package daemon

import (
	"slices"
	"strings"
)

func (d *Daemon) activeJobFor(attemptID string) *jobRunner {
	d.jobMu.Lock()
	defer d.jobMu.Unlock()
	return d.activeJobs[attemptID]
}

func (d *Daemon) activeJobList() []*jobRunner {
	d.jobMu.Lock()
	defer d.jobMu.Unlock()
	return d.activeJobListLocked()
}

func (d *Daemon) activeJobListLocked() []*jobRunner {
	out := make([]*jobRunner, 0, len(d.activeJobs))
	for _, jr := range d.activeJobs {
		out = append(out, jr)
	}
	slices.SortFunc(out, func(a, b *jobRunner) int { return strings.Compare(a.job.AttemptID, b.job.AttemptID) })
	return out
}

func (d *Daemon) addActiveJobLocked(jr *jobRunner) {
	if d.activeJobs == nil {
		d.activeJobs = map[string]*jobRunner{}
	}
	d.activeJobs[jr.job.AttemptID] = jr
}

func (d *Daemon) removeActiveJobLocked(jr *jobRunner) {
	if d.activeJobs[jr.job.AttemptID] == jr {
		delete(d.activeJobs, jr.job.AttemptID)
	}
}

func (d *Daemon) markLeaseRecovered(attemptID string) {
	d.recoveredMu.Lock()
	defer d.recoveredMu.Unlock()
	if d.recoveredAttempts == nil {
		d.recoveredAttempts = map[string]struct{}{}
	}
	d.recoveredAttempts[attemptID] = struct{}{}
}

func (d *Daemon) clearLeaseRecovered(attemptID string) {
	d.recoveredMu.Lock()
	defer d.recoveredMu.Unlock()
	delete(d.recoveredAttempts, attemptID)
}

func (d *Daemon) leaseRecovered(attemptID string) bool {
	d.recoveredMu.Lock()
	defer d.recoveredMu.Unlock()
	_, ok := d.recoveredAttempts[attemptID]
	return ok
}

func (d *Daemon) recoveredAttemptIDs() []string {
	d.recoveredMu.Lock()
	defer d.recoveredMu.Unlock()
	out := make([]string, 0, len(d.recoveredAttempts))
	for attemptID := range d.recoveredAttempts {
		out = append(out, attemptID)
	}
	slices.Sort(out)
	return out
}
