package daemon

import (
	"context"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/previewhost"
)

func (d *Daemon) startHostedPreview(
	ctx context.Context,
	commandMessageID string,
	operation v1.PreviewLifecycleOperation,
) error {
	d.previewHostMu.Lock()
	host, outcome, apply, err := d.admitHostedPreviewLifecycleLocked(ctx, operation)
	if err != nil {
		d.previewHostMu.Unlock()
		return err
	}
	if !apply {
		defer d.previewHostMu.Unlock()
		return d.finishHostedPreviewLifecycleLocked(ctx, commandMessageID, operation, host, false,
			previewhost.LifecycleResult{Outcome: outcome})
	}
	if err := d.markPreviewHostRunningLocked(ctx, host); err != nil {
		d.previewHostMu.Unlock()
		return rejectCommand(v1.CommandAckReasonInternalRejection, err)
	}
	startCtx, cancel := context.WithDeadline(ctx, d.previewHostDeadline(operation.LeaseExpiresAt))
	start := d.registerPreviewHostStartLocked(host.IdempotencyKey, cancel)
	d.previewHostMu.Unlock()
	result := d.previewHostController.ApplyLifecycle(startCtx, previewhost.LifecycleRequest{Operation: operation, Host: host})
	close(start.settled)
	cancel()
	d.previewHostMu.Lock()
	defer d.previewHostMu.Unlock()
	if d.releasePreviewHostStartLocked(host.IdempotencyKey, start) {
		result = previewhost.LifecycleResult{Outcome: v1.PreviewLifecycleResultOutcome{
			Kind: v1.PreviewLifecycleUncertain, Code: v1.PreviewLifecycleControllerTimeout,
		}}
		return d.finishHostedPreviewLifecycleLocked(ctx, commandMessageID, operation, host, true, result)
	}
	result.RunState = startedRunState(result, host.RunState)
	if result.Outcome.Kind == v1.PreviewLifecycleRetryable && result.RunState != journal.PreviewHostRunning {
		if err := d.journal.UpdatePreviewHost(ctx, journal.PreviewHostUpdate{
			IdempotencyKey: host.IdempotencyKey, State: host.State, RunState: result.RunState,
		}); err != nil {
			return rejectCommand(v1.CommandAckReasonInternalRejection, err)
		}
	}
	return d.finishHostedPreviewLifecycleLocked(ctx, commandMessageID, operation, host, true, result)
}

func (d *Daemon) markPreviewHostRunningLocked(ctx context.Context, host journal.PreviewHost) error {
	d.bumpPreviewHostLifecycleGenerationLocked(host.IdempotencyKey)
	if host.RunState == journal.PreviewHostRunning {
		return nil
	}
	return d.journal.UpdatePreviewHost(ctx, journal.PreviewHostUpdate{
		IdempotencyKey: host.IdempotencyKey, State: host.State, RunState: journal.PreviewHostRunning,
	})
}

func startedRunState(result previewhost.LifecycleResult, previous journal.PreviewHostRunState) journal.PreviewHostRunState {
	if result.NoStartIssued && result.Outcome.Kind != v1.PreviewLifecycleSucceeded && previous != "" {
		return previous
	}
	return journal.PreviewHostRunning
}
