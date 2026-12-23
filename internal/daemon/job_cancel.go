package daemon

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/example/app-runner/internal/isolation"
	"github.com/example/app-runner/internal/previewhost"
)

func (jr *jobRunner) cancelRun(reason string) {
	jr.logger.Warn("cancelling job", "reason", reason)
	jr.cancel()
	jr.procMu.Lock()
	jr.cancelled = true
	proc := jr.proc
	jr.procMu.Unlock()
	if proc != nil {
		_ = proc.Kill()
	}
}

func (d *Daemon) cancelActiveJob(attemptID, reason string) {
	if jr := d.activeJobFor(attemptID); jr != nil {
		jr.cancelRun(reason)
	}
}

func (d *Daemon) cancelJob(ctx context.Context, attemptID, reason string) error {
	if jr := d.activeJobFor(attemptID); jr != nil {
		jr.cancelRun(reason)
		return nil
	}
	if d.leases.Get(attemptID) == nil {
		if len(d.activeJobList()) != 0 || d.leases.Count() != 0 {
			return fmt.Errorf("attempt %s is not active", attemptID)
		}
		return nil
	}
	return d.cancelRecoveredLeaseOnce(ctx, attemptID)
}

func (d *Daemon) cancelRecoveredLeaseOnce(ctx context.Context, attemptID string) error {
	if !d.claimRecoveredLeaseCancel(attemptID) {
		return nil
	}
	err := d.cancelRecoveredLease(ctx, attemptID)
	d.settleRecoveredLeaseCancel(attemptID, err)
	return err
}

func (d *Daemon) cancelAllJobs(ctx context.Context, reason string) error {
	for _, jr := range d.activeJobList() {
		jr.cancelRun(reason)
	}
	var errs []error
	for _, l := range d.leases.All() {
		if d.activeJobFor(l.AttemptID) != nil {
			continue
		}
		if err := d.cancelRecoveredLeaseOnce(ctx, l.AttemptID); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (d *Daemon) cancelRecoveredLease(ctx context.Context, attemptID string) error {
	if d.cfg.Isolation == "docker" {
		cleanupCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := isolation.RemoveAttemptContainers(cleanupCtx, d.runnerID, attemptID)
		cancel()
		if err != nil {
			return fmt.Errorf("stop recovered job container: %w", err)
		}
	}
	if attacher, ok := d.previewHostController.(previewhost.JobNetworkAttacher); ok {
		if err := attacher.DetachJob(ctx, attemptID); err != nil {
			d.logger.Warn("recovered job preview network left for the startup sweep",
				"network", previewhost.JobNetworkName(d.runnerID, attemptID),
				"attempt_id", attemptID, "err", err)
		}
	}
	recorded, err := d.journal.LeaseDirectories(ctx)
	if err != nil {
		return fmt.Errorf("read recovered job directories: %w", err)
	}
	if err := d.journal.ClearLease(ctx, attemptID); err != nil {
		return fmt.Errorf("clear recovered lease: %w", err)
	}
	d.leases.Release(attemptID)
	d.clearLeaseRecovered(attemptID)
	if len(d.activeJobList()) == 0 && d.leases.Count() == 0 {
		return cleanupOrphanedJobState(ctx, d.cfg.StateDir, d.recoveryReclaimer())
	}
	owned := recordedJobPaths(d.cfg.StateDir, recorded[attemptID])
	return cleanupJobState(ctx, d.cfg.StateDir, func(path string) bool {
		_, ok := owned[path]
		return ok
	}, d.recoveryReclaimer())
}

func recordedJobPaths(stateDir string, dirs []string) map[string]struct{} {
	out := make(map[string]struct{}, len(dirs)*4)
	jobsRoot := filepath.Join(stateDir, "jobs")
	for _, dir := range dirs {
		out[dir] = struct{}{}
		if filepath.Dir(dir) != jobsRoot {
			continue
		}
		results := trustedResultsRoot(stateDir, dir)
		for _, suffix := range []string{"", checkWorkspaceSuffix, npmCacheSuffix} {
			out[results+suffix] = struct{}{}
		}
	}
	return out
}

func keepRecordedJobPaths(stateDir string, recorded map[string][]string, attempts []string) (func(string) bool, bool) {
	keep := map[string]struct{}{}
	for _, attemptID := range attempts {
		dirs := recorded[attemptID]
		if len(dirs) == 0 {
			return nil, false
		}
		for path := range recordedJobPaths(stateDir, dirs) {
			keep[path] = struct{}{}
		}
	}
	return func(path string) bool {
		_, ok := keep[path]
		return !ok
	}, true
}
