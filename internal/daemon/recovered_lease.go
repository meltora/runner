package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/example/app-runner/internal/isolation"
	"github.com/example/app-runner/internal/lease"
	"github.com/example/app-runner/internal/previewhost"
)

const (
	recoveredLeaseRetryCap      = 5 * time.Minute
	recoveredLeaseFileAttempts  = 5
	recoveredLeaseDockerTimeout = 30 * time.Second
)

type recoveredLeaseEnd struct {
	reason       string
	ending       bool
	failures     int
	fileFailures int
	nextTry      time.Time
}

type recoveredFilesError struct{ err error }

func (e recoveredFilesError) Error() string { return e.err.Error() }

func (e recoveredFilesError) Unwrap() error { return e.err }

func leaseReconciliationEventID(current lease.Lease) string {
	material := fmt.Sprintf(
		"lease-reconciliation-v1\x00%s\x00%s\x00%s\x00%d\x00%d",
		current.LeaseID,
		current.AttemptID,
		current.JobID,
		current.FencingToken,
		current.ExpiresAt.UTC().UnixNano(),
	)
	digest := sha256.Sum256([]byte(material))
	return "lease-reconciliation-" + hex.EncodeToString(digest[:16])
}

func (d *Daemon) sendLeaseReconciliationRequired(ctx context.Context, current lease.Lease) error {
	_, err := d.sendEventWithStableID(ctx, leaseReconciliationEventID(current), map[string]any{
		"kind": "lease_reconciliation_required", "job_id": current.JobID,
		"attempt_id": current.AttemptID, "fencing_token": current.FencingToken,
		"lease_expires_at": current.ExpiresAt,
	})
	return err
}

func (d *Daemon) recoveredAttemptForEvent(eventID string) (string, bool) {
	for _, attemptID := range d.recoveredAttemptIDs() {
		current := d.leases.Get(attemptID)
		if current != nil && leaseReconciliationEventID(*current) == eventID {
			return attemptID, true
		}
	}
	return "", false
}

func (d *Daemon) recoveredLeaseWakeLocked() chan struct{} {
	if d.recoveredWake == nil {
		d.recoveredWake = make(chan struct{}, 1)
	}
	return d.recoveredWake
}

func (d *Daemon) recoveredLeaseWakeChannel() <-chan struct{} {
	d.recoveredEndMu.Lock()
	defer d.recoveredEndMu.Unlock()
	return d.recoveredLeaseWakeLocked()
}

func (d *Daemon) recoveredLeaseEndLocked(attemptID, reason string) *recoveredLeaseEnd {
	if d.recoveredEnds == nil {
		d.recoveredEnds = map[string]*recoveredLeaseEnd{}
	}
	end, ok := d.recoveredEnds[attemptID]
	if !ok {
		end = &recoveredLeaseEnd{reason: reason}
		d.recoveredEnds[attemptID] = end
	}
	return end
}

func (d *Daemon) requestRecoveredLeaseEnd(attemptID, reason string) {
	d.recoveredEndMu.Lock()
	d.recoveredLeaseEndLocked(attemptID, reason)
	wake := d.recoveredLeaseWakeLocked()
	d.recoveredEndMu.Unlock()
	select {
	case wake <- struct{}{}:
	default:
	}
}

func (d *Daemon) requestRecoveredLeaseEndForEvent(eventID, reason string) {
	if attemptID, ok := d.recoveredAttemptForEvent(eventID); ok {
		d.requestRecoveredLeaseEnd(attemptID, reason)
	}
}

func (d *Daemon) pendingRecoveredLeaseEnds() []string {
	d.recoveredEndMu.Lock()
	defer d.recoveredEndMu.Unlock()
	out := make([]string, 0, len(d.recoveredEnds))
	for attemptID := range d.recoveredEnds {
		out = append(out, attemptID)
	}
	slices.Sort(out)
	return out
}

func (d *Daemon) claimRecoveredLeaseEnd(attemptID string, now time.Time) (recoveredLeaseEnd, bool) {
	d.recoveredEndMu.Lock()
	defer d.recoveredEndMu.Unlock()
	end, ok := d.recoveredEnds[attemptID]
	if !ok || end.ending || now.Before(end.nextTry) {
		return recoveredLeaseEnd{}, false
	}
	end.ending = true
	return *end, true
}

func (d *Daemon) claimRecoveredLeaseCancel(attemptID string) bool {
	d.recoveredEndMu.Lock()
	defer d.recoveredEndMu.Unlock()
	end := d.recoveredLeaseEndLocked(attemptID, "cancel_job")
	if end.ending {
		return false
	}
	end.ending = true
	return true
}

func (d *Daemon) settleRecoveredLeaseCancel(attemptID string, err error) {
	if err == nil {
		d.forgetRecoveredLeaseEnd(attemptID)
		return
	}
	d.recoveredEndMu.Lock()
	defer d.recoveredEndMu.Unlock()
	if end, ok := d.recoveredEnds[attemptID]; ok {
		end.ending = false
	}
}

func (d *Daemon) forgetRecoveredLeaseEnd(attemptID string) {
	d.recoveredEndMu.Lock()
	defer d.recoveredEndMu.Unlock()
	delete(d.recoveredEnds, attemptID)
}

func (d *Daemon) retryRecoveredLeaseEnd(attemptID string, now time.Time, err error) (int, time.Duration) {
	d.recoveredEndMu.Lock()
	defer d.recoveredEndMu.Unlock()
	end, ok := d.recoveredEnds[attemptID]
	if !ok {
		return 0, 0
	}
	end.ending = false
	end.failures++
	var filesErr recoveredFilesError
	if errors.As(err, &filesErr) {
		end.fileFailures++
	}
	delay := recoveredLeaseRetryDelay(d.leaseMonitorTick(), end.failures)
	end.nextTry = now.Add(delay)
	return end.failures, delay
}

func recoveredLeaseRetryDelay(tick time.Duration, failures int) time.Duration {
	delay := 2 * tick
	for i := 1; i < failures && delay < recoveredLeaseRetryCap; i++ {
		delay *= 2
	}
	return min(delay, recoveredLeaseRetryCap)
}

func (d *Daemon) signalRecoveredLeaseEnded() {
	d.jobMu.Lock()
	d.signalUpdateLocked()
	d.jobMu.Unlock()
}

func (d *Daemon) expiredRecoveredAttemptIDs(now time.Time) []string {
	var out []string
	for _, attemptID := range d.recoveredAttemptIDs() {
		if d.activeJobFor(attemptID) != nil {
			continue
		}
		current := d.leases.Get(attemptID)
		if current == nil || !now.Before(current.ExpiresAt) {
			out = append(out, attemptID)
		}
	}
	return out
}

func (d *Daemon) endRecoveredLeases(ctx context.Context) {
	now := d.leaseRenewalClock()
	expired := d.expiredRecoveredAttemptIDs(now)
	d.recoveredEndMu.Lock()
	for _, attemptID := range expired {
		d.recoveredLeaseEndLocked(attemptID, "lease_expired")
	}
	d.recoveredEndMu.Unlock()
	for _, attemptID := range d.pendingRecoveredLeaseEnds() {
		if ctx.Err() != nil {
			return
		}
		end, ok := d.claimRecoveredLeaseEnd(attemptID, now)
		if !ok {
			continue
		}
		d.endRecoveredLease(ctx, attemptID, end, now)
	}
}

func (d *Daemon) endRecoveredLease(ctx context.Context, attemptID string, end recoveredLeaseEnd, now time.Time) {
	if !d.leaseRecovered(attemptID) || d.activeJobFor(attemptID) != nil {
		d.forgetRecoveredLeaseEnd(attemptID)
		return
	}
	filesLeft := false
	var err error
	if d.leases.Get(attemptID) != nil {
		filesLeft, err = d.finishRecoveredLease(ctx, attemptID, end.fileFailures+1 >= recoveredLeaseFileAttempts)
	} else {
		d.clearLeaseRecovered(attemptID)
	}
	if err != nil {
		failures, delay := d.retryRecoveredLeaseEnd(attemptID, now, err)
		d.logger.Warn("recovered lease not ended yet; retrying",
			"attempt_id", attemptID, "reason", end.reason, "failures", failures, "retry_in", delay, "err", err)
		return
	}
	d.forgetRecoveredLeaseEnd(attemptID)
	d.logger.Info("recovered lease ended", "attempt_id", attemptID, "reason", end.reason, "files_left_for_startup", filesLeft)
	d.signalRecoveredLeaseEnded()
}

func (d *Daemon) finishRecoveredLease(ctx context.Context, attemptID string, leaveFiles bool) (bool, error) {
	if d.cfg.Isolation == "docker" {
		cleanupCtx, cancel := context.WithTimeout(ctx, recoveredLeaseDockerTimeout)
		err := isolation.RemoveAttemptContainers(cleanupCtx, d.runnerID, attemptID)
		cancel()
		if err != nil {
			return false, fmt.Errorf("stop recovered job container: %w", err)
		}
	}
	if attacher, ok := d.previewHostController.(previewhost.JobNetworkAttacher); ok {
		detachCtx, cancel := context.WithTimeout(ctx, recoveredLeaseDockerTimeout)
		err := attacher.DetachJob(detachCtx, attemptID)
		cancel()
		if err != nil {
			d.logger.Warn("recovered job preview network left for the startup sweep",
				"network", previewhost.JobNetworkName(d.runnerID, attemptID),
				"attempt_id", attemptID, "err", err)
		}
	}
	recorded, err := d.journal.LeaseDirectories(ctx)
	if err != nil {
		return false, fmt.Errorf("read recovered job directories: %w", err)
	}
	filesLeft := len(recorded[attemptID]) == 0
	if !filesLeft {
		owned := recordedJobPaths(d.cfg.StateDir, recorded[attemptID])
		err := cleanupJobState(ctx, d.cfg.StateDir, func(path string) bool {
			_, ok := owned[path]
			return ok
		}, d.recoveryReclaimer())
		if err != nil && !leaveFiles {
			return false, recoveredFilesError{fmt.Errorf("remove recovered job state: %w", err)}
		}
		if err != nil {
			d.logger.Warn("recovered job files left for the next startup", "attempt_id", attemptID, "err", err)
			filesLeft = true
		}
	}
	if err := d.journal.ClearLease(ctx, attemptID); err != nil {
		return false, fmt.Errorf("clear recovered lease: %w", err)
	}
	d.leases.Release(attemptID)
	d.clearLeaseRecovered(attemptID)
	return filesLeft, nil
}

func (d *Daemon) recoveredLeaseLoop(ctx context.Context) {
	ticker := time.NewTicker(d.leaseMonitorTick())
	defer ticker.Stop()
	wake := d.recoveredLeaseWakeChannel()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-wake:
		}
		d.endRecoveredLeases(ctx)
	}
}
