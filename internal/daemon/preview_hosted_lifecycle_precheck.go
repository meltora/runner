package daemon

import (
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/previewhost"
)

func hostedPreviewLifecyclePrecheck(
	operation v1.PreviewLifecycleOperation,
	host journal.PreviewHost,
	found bool,
	now time.Time,
) (v1.PreviewLifecycleResultOutcome, bool) {
	absent := !found || host.State == journal.PreviewHostDestroyed || host.State == journal.PreviewHostFailed
	if absent {
		if operation.Action == v1.PreviewLifecycleDestroy {
			return v1.PreviewLifecycleResultOutcome{
				Kind: v1.PreviewLifecycleSucceeded,
				ResourceState: &v1.PreviewLifecycleResourceState{
					Kind: v1.PreviewLifecycleResourceDestroyed, Disposition: v1.PreviewLifecycleAlreadyAbsent,
				},
			}, false
		}
		return v1.PreviewLifecycleResultOutcome{Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecycleResourceNotFound}, false
	}
	if !hostedPreviewHostBindingMatches(operation, host) {
		return v1.PreviewLifecycleResultOutcome{
			Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecycleResourceBindingMismatch,
		}, false
	}
	switch host.State {
	case journal.PreviewHostDeployed:
		switch operation.Action {
		case v1.PreviewLifecycleExtend:
			if !operation.CurrentEffectiveExpiresAt.Equal(host.ExpiresAt) {
				return v1.PreviewLifecycleResultOutcome{
					Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecycleResourceBindingMismatch,
				}, false
			}
		case v1.PreviewLifecycleStop, v1.PreviewLifecycleStart:
			return hostedPreviewRunStatePrecheck(operation, host, now)
		}
		return v1.PreviewLifecycleResultOutcome{}, true
	case journal.PreviewHostUncertain:
		if operation.Action == v1.PreviewLifecycleDestroy {
			return v1.PreviewLifecycleResultOutcome{}, true
		}
		return v1.PreviewLifecycleResultOutcome{Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecycleResourceNotFound}, false
	}
	return v1.PreviewLifecycleResultOutcome{
		Kind: v1.PreviewLifecycleRetryable, Code: v1.PreviewLifecycleTransientResourceConflict,
	}, false
}

func hostedPreviewRunStatePrecheck(
	operation v1.PreviewLifecycleOperation,
	host journal.PreviewHost,
	now time.Time,
) (v1.PreviewLifecycleResultOutcome, bool) {
	if operation.Action == v1.PreviewLifecycleStart && !host.ExpiresAt.After(now) {
		return v1.PreviewLifecycleResultOutcome{Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecyclePolicyDenied}, false
	}
	if _, err := previewhost.ParseRestartPlan(host.RestartPlan); err != nil {
		return v1.PreviewLifecycleResultOutcome{Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecycleRedeployRequired}, false
	}
	if operation.Action == v1.PreviewLifecycleStop && host.RunState == journal.PreviewHostStopped {
		return v1.PreviewLifecycleResultOutcome{
			Kind:          v1.PreviewLifecycleSucceeded,
			ResourceState: &v1.PreviewLifecycleResourceState{Kind: v1.PreviewLifecycleResourceStopped},
		}, false
	}
	return v1.PreviewLifecycleResultOutcome{}, true
}

func hostedPreviewHostBindingMatches(operation v1.PreviewLifecycleOperation, host journal.PreviewHost) bool {
	return host.PreviewKey == operation.PreviewKey && host.OrganizationID == operation.OrganizationID &&
		host.ProjectID == operation.ProjectID && host.BlueprintID == operation.Blueprint.BlueprintID &&
		host.BlueprintVersion == operation.Blueprint.Version && host.BlueprintDigest == operation.Blueprint.Digest &&
		host.ExecutionManifestID == operation.ExecutionManifestID &&
		host.ExecutionManifestDigest == operation.ExecutionManifestDigest &&
		host.CommitSetDigest == operation.CommitSetDigest &&
		host.OriginalExpiresAt.Equal(operation.OriginalExpiresAt)
}

func hostedPreviewLifecycleHostUpdate(
	operation v1.PreviewLifecycleOperation,
	host journal.PreviewHost,
	outcome v1.PreviewLifecycleResultOutcome,
	runState journal.PreviewHostRunState,
) *journal.PreviewHostUpdate {
	runStateAction := operation.Action == v1.PreviewLifecycleStop || operation.Action == v1.PreviewLifecycleStart
	update := journal.PreviewHostUpdate{IdempotencyKey: host.IdempotencyKey}
	switch {
	case outcome.Kind == v1.PreviewLifecycleSucceeded && operation.Action == v1.PreviewLifecycleDestroy:
		update.State = journal.PreviewHostDestroyed
	case outcome.Kind == v1.PreviewLifecycleSucceeded && operation.Action == v1.PreviewLifecycleExtend:
		update.State = host.State
		update.ExpiresAt = outcome.ResourceState.ExpiresAt
	case outcome.Kind == v1.PreviewLifecycleUncertain && operation.Action == v1.PreviewLifecycleDestroy:
		update.State = journal.PreviewHostUncertain
	case runStateAction && outcome.Kind == v1.PreviewLifecyclePermanent && outcome.Code == v1.PreviewLifecycleResourceNotFound:
		update.State = journal.PreviewHostUncertain
		update.RunState = runState
	case outcome.Kind == v1.PreviewLifecycleSucceeded && operation.Action == v1.PreviewLifecycleStop:
		update.State = host.State
		update.RunState = journal.PreviewHostStopped
	case operation.Action == v1.PreviewLifecycleStart && runState != "":
		update.State = host.State
		update.RunState = runState
	default:
		return nil
	}
	return &update
}
