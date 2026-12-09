package daemon

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/previewhost"
	"github.com/example/app-runner/internal/validation"
)

func (d *Daemon) executeHostedPreviewLifecycle(
	ctx context.Context,
	commandMessageID string,
	operation v1.PreviewLifecycleOperation,
) error {
	if d.previewHostController == nil && !hostedPreviewLifecycleGatedByAdvertisement(operation.Action) {
		return rejectCommand(v1.CommandAckReasonUnsupportedCommand, nil)
	}
	if err := validation.PreviewLifecycleCommandMessageID(commandMessageID); err != nil {
		return rejectCommand(v1.CommandAckReasonInvalidCommand, err)
	}
	if !d.previewLifecycleKeyStart(operation.IdempotencyKey) {
		return nil
	}
	defer d.previewLifecycleKeyFinish(operation.IdempotencyKey)
	stored, found, err := d.journal.PreviewHostedLifecycleResultByKey(ctx, operation.IdempotencyKey)
	if err != nil {
		return rejectCommand(v1.CommandAckReasonInternalRejection, err)
	}
	if found {
		return d.replayHostedPreviewLifecycle(ctx, operation, stored)
	}
	if operation.Action == v1.PreviewLifecycleStart {
		return d.startHostedPreview(ctx, commandMessageID, operation)
	}
	d.previewHostMu.Lock()
	defer d.previewHostMu.Unlock()
	host, outcome, apply, err := d.admitHostedPreviewLifecycleLocked(ctx, operation)
	if err != nil {
		return err
	}
	result := previewhost.LifecycleResult{Outcome: outcome}
	if apply {
		destroying := operation.Action == v1.PreviewLifecycleDestroy
		if destroying {
			d.resetPreviewTunnel(operation.PreviewID)
		}
		lifecycleCtx, cancel := context.WithDeadline(ctx, d.previewHostDeadline(operation.LeaseExpiresAt))
		result = d.previewHostController.ApplyLifecycle(lifecycleCtx, previewhost.LifecycleRequest{
			Operation: operation, Host: host,
		})
		cancel()
		if destroying {
			d.resetPreviewTunnel(operation.PreviewID)
		}
	}
	return d.finishHostedPreviewLifecycleLocked(ctx, commandMessageID, operation, host, apply, result)
}

func hostedPreviewLifecycleGatedByAdvertisement(action v1.PreviewLifecycleAction) bool {
	return action == v1.PreviewLifecycleStop || action == v1.PreviewLifecycleStart
}

func (d *Daemon) hostedPreviewLifecycleActionAdvertised(action v1.PreviewLifecycleAction) bool {
	if !hostedPreviewLifecycleGatedByAdvertisement(action) {
		return true
	}
	capability := d.previewHostingCapability()
	return capability != nil && slices.Contains(capability.Actions, action)
}

func hostedPreviewLifecycleRunsWhilePaused(action v1.PreviewLifecycleAction) bool {
	return action == v1.PreviewLifecycleDestroy || action == v1.PreviewLifecycleStop
}

func (d *Daemon) admitHostedPreviewLifecycleLocked(
	ctx context.Context,
	operation v1.PreviewLifecycleOperation,
) (journal.PreviewHost, v1.PreviewLifecycleResultOutcome, bool, error) {
	if d.Paused() && !hostedPreviewLifecycleRunsWhilePaused(operation.Action) {
		return journal.PreviewHost{}, v1.PreviewLifecycleResultOutcome{}, false, rejectCommand(v1.CommandAckReasonRunnerPaused, nil)
	}
	now := time.Now()
	if !operation.LeaseExpiresAt.After(now) ||
		(operation.Action == v1.PreviewLifecycleExtend && !operation.CurrentEffectiveExpiresAt.After(now)) {
		return journal.PreviewHost{}, v1.PreviewLifecycleResultOutcome{}, false, rejectCommand(v1.CommandAckReasonLeaseRejected, nil)
	}
	if !d.hostedPreviewLifecycleActionAdvertised(operation.Action) {
		return journal.PreviewHost{}, v1.PreviewLifecycleResultOutcome{
			Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecyclePolicyDenied,
		}, false, nil
	}
	host, found, err := d.journal.PreviewHostByPreviewID(ctx, operation.PreviewID)
	if err != nil {
		return journal.PreviewHost{}, v1.PreviewLifecycleResultOutcome{}, false, rejectCommand(v1.CommandAckReasonInternalRejection, err)
	}
	if found {
		d.bumpPreviewHostLifecycleGenerationLocked(host.IdempotencyKey)
	}
	outcome, apply := hostedPreviewLifecyclePrecheck(operation, host, found, d.previewHostNow())
	if apply && operation.Action == v1.PreviewLifecycleDestroy {
		if start := d.cancelPreviewHostStartLocked(host.IdempotencyKey); start != nil {
			select {
			case <-start.settled:
			case <-ctx.Done():
				return host, v1.PreviewLifecycleResultOutcome{}, false, rejectCommand(v1.CommandAckReasonInternalRejection, ctx.Err())
			}
		}
	}
	starting := found && operation.Action != v1.PreviewLifecycleDestroy && d.previewHostStartingLocked(host.IdempotencyKey)
	if starting || (apply && d.previewHostInFlightLocked(host.IdempotencyKey)) {
		return host, v1.PreviewLifecycleResultOutcome{
			Kind: v1.PreviewLifecycleRetryable, Code: v1.PreviewLifecycleTransientResourceConflict,
		}, false, nil
	}
	return host, outcome, apply, nil
}

func (d *Daemon) finishHostedPreviewLifecycleLocked(
	ctx context.Context,
	commandMessageID string,
	operation v1.PreviewLifecycleOperation,
	host journal.PreviewHost,
	apply bool,
	result previewhost.LifecycleResult,
) error {
	outcome := result.Outcome
	observedAt := time.Now().UTC().Truncate(time.Millisecond)
	if observedAt.After(operation.LeaseExpiresAt) {
		observedAt = operation.LeaseExpiresAt
		if apply {
			outcome = v1.PreviewLifecycleResultOutcome{Kind: v1.PreviewLifecycleUncertain, Code: v1.PreviewLifecycleControllerTimeout}
		}
	}
	if outcome.Kind == v1.PreviewLifecycleSucceeded && outcome.ResourceState != nil {
		outcome.ResourceBindingDigest = operation.ResourceBindingDigest
		if outcome.ControllerReceiptDigest == "" {
			outcome.ControllerReceiptDigest = v1.PreviewHostedLifecycleReceiptDigest(operation, *outcome.ResourceState)
		}
	}
	event := v1.PreviewLifecycleResultEvent{
		Kind:                            v1.EventPreviewLifecycleResult,
		PreviewLifecycleResultAuthority: v1.PreviewLifecycleResultAuthorityFromOperation(operation),
		CommandMessageID:                commandMessageID,
		ObservedAt:                      observedAt,
		Outcome:                         outcome,
	}
	if err := validation.PreviewHostedLifecycleResultEvent(event); err != nil {
		event.Outcome = v1.PreviewLifecycleResultOutcome{
			Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecycleInvalidControllerResponse,
		}
		if apply && operation.Action == v1.PreviewLifecycleDestroy {
			event.Outcome = v1.PreviewLifecycleResultOutcome{
				Kind: v1.PreviewLifecycleUncertain, Code: v1.PreviewLifecycleReceiptUnavailable,
			}
		}
		if err := validation.PreviewHostedLifecycleResultEvent(event); err != nil {
			return rejectCommand(v1.CommandAckReasonInternalRejection, err)
		}
	}
	eventID := previewLifecycleResultEventID(commandMessageID)
	if event.Outcome.Kind != v1.PreviewLifecycleRetryable {
		raw, err := json.Marshal(event)
		if err != nil {
			return rejectCommand(v1.CommandAckReasonInternalRejection, err)
		}
		var update *journal.PreviewHostUpdate
		if apply {
			update = hostedPreviewLifecycleHostUpdate(operation, host, event.Outcome, result.RunState)
		}
		record := journal.PreviewHostedLifecycleResult{
			IdempotencyKey: operation.IdempotencyKey, OperationDigest: operation.OperationDigest,
			EventID: eventID, Result: raw,
		}
		if _, _, err := d.journal.RecordPreviewHostedLifecycleResult(ctx, record, update); err != nil {
			return rejectCommand(v1.CommandAckReasonInternalRejection, err)
		}
		if update != nil && update.RunState == journal.PreviewHostStopped {
			d.resetPreviewTunnel(operation.PreviewID)
		}
	}
	_, err := d.sendEventWithStableID(ctx, eventID, event)
	return err
}

func (d *Daemon) replayHostedPreviewLifecycle(
	ctx context.Context,
	operation v1.PreviewLifecycleOperation,
	stored journal.PreviewHostedLifecycleResult,
) error {
	if stored.OperationDigest != operation.OperationDigest {
		return rejectCommand(v1.CommandAckReasonCommandConflict, nil)
	}
	var event v1.PreviewLifecycleResultEvent
	if err := json.Unmarshal(stored.Result, &event); err != nil {
		return rejectCommand(v1.CommandAckReasonInternalRejection, err)
	}
	if err := validation.PreviewHostedLifecycleResultEvent(event); err != nil {
		return rejectCommand(v1.CommandAckReasonInternalRejection, err)
	}
	_, err := d.sendEventWithStableID(ctx, stored.EventID, event)
	return err
}

func (d *Daemon) previewLifecycleKeyStart(idempotencyKey string) bool {
	d.previewLifecycleCommandMu.Lock()
	defer d.previewLifecycleCommandMu.Unlock()
	if d.previewLifecycleKeyActive == nil {
		d.previewLifecycleKeyActive = make(map[string]struct{})
	}
	if _, active := d.previewLifecycleKeyActive[idempotencyKey]; active {
		return false
	}
	d.previewLifecycleKeyActive[idempotencyKey] = struct{}{}
	return true
}

func (d *Daemon) previewLifecycleKeyFinish(idempotencyKey string) {
	d.previewLifecycleCommandMu.Lock()
	delete(d.previewLifecycleKeyActive, idempotencyKey)
	d.previewLifecycleCommandMu.Unlock()
}
