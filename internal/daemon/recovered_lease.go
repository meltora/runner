package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/example/app-runner/internal/lease"
)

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

func (d *Daemon) endRecoveredLeaseForEvent(ctx context.Context, eventID, outcome string) {
	attemptID, ok := d.recoveredAttemptForEvent(eventID)
	if !ok {
		return
	}
	d.endRecoveredLease(ctx, attemptID, outcome)
}

func (d *Daemon) endRecoveredLease(ctx context.Context, attemptID, reason string) {
	d.recoveredEndMu.Lock()
	defer d.recoveredEndMu.Unlock()
	if !d.leaseRecovered(attemptID) || d.activeJobFor(attemptID) != nil || d.leases.Get(attemptID) == nil {
		return
	}
	if err := d.cancelRecoveredLease(ctx, attemptID); err != nil {
		d.logger.Error("end recovered lease", "attempt_id", attemptID, "reason", reason, "err", err)
		return
	}
	d.logger.Info("recovered lease ended", "attempt_id", attemptID, "reason", reason)
	d.signalRecoveredLeaseEnded()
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

func (d *Daemon) endExpiredRecoveredLeases(ctx context.Context) {
	for _, attemptID := range d.expiredRecoveredAttemptIDs(d.leaseRenewalClock()) {
		if d.leases.Get(attemptID) == nil {
			d.clearLeaseRecovered(attemptID)
			continue
		}
		d.endRecoveredLease(ctx, attemptID, "lease_expired")
	}
}

func (d *Daemon) recoveredLeaseLoop(ctx context.Context) {
	ticker := time.NewTicker(d.leaseMonitorTick())
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.endExpiredRecoveredLeases(ctx)
		}
	}
}
