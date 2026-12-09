package validation

import (
	"fmt"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func previewLifecycleActionAllowed(action v1.PreviewLifecycleAction, hosted bool) bool {
	switch action {
	case v1.PreviewLifecycleExtend, v1.PreviewLifecycleDestroy:
		return true
	case v1.PreviewLifecycleStop, v1.PreviewLifecycleStart:
		return hosted
	}
	return false
}

func previewHostedRedeployRequired(action v1.PreviewLifecycleAction, outcome v1.PreviewLifecycleResultOutcome) error {
	if action != v1.PreviewLifecycleStop && action != v1.PreviewLifecycleStart {
		return fmt.Errorf("redeploy_required is only valid for stop and start results")
	}
	if outcome.Kind != v1.PreviewLifecyclePermanent || outcome.RetryAfterMS != nil ||
		outcome.ControllerReceiptDigest != "" || outcome.ResourceBindingDigest != "" || outcome.ResourceState != nil {
		return fmt.Errorf("redeploy_required preview lifecycle outcome is invalid")
	}
	return nil
}

func previewHostedRunResourceState(
	action v1.PreviewLifecycleAction,
	state v1.PreviewLifecycleResourceState,
	resultObservedAt time.Time,
) error {
	if state.PreviewURL != "" || state.Blueprint != nil || len(state.CommitSet) != 0 ||
		state.ExpiresAt != nil || state.Disposition != "" {
		return fmt.Errorf("%s preview lifecycle resource state carries extra fields", action)
	}
	switch action {
	case v1.PreviewLifecycleStop:
		if state.Kind != v1.PreviewLifecycleResourceStopped || len(state.Checks) != 0 {
			return fmt.Errorf("stopped preview lifecycle resource state is invalid")
		}
		return nil
	case v1.PreviewLifecycleStart:
		if state.Kind != v1.PreviewLifecycleResourceStarted {
			return fmt.Errorf("started preview lifecycle resource state is invalid")
		}
		return previewLifecycleStartChecks(state.Checks, resultObservedAt)
	}
	return fmt.Errorf("preview lifecycle action is invalid")
}

func previewLifecycleStartChecks(checks []v1.PreviewLifecycleStartCheck, resultObservedAt time.Time) error {
	if len(checks) == 0 || len(checks) > v1.MaxPreviewLifecycleStartChecks {
		return fmt.Errorf("started preview lifecycle checks must have 1 to %d entries", v1.MaxPreviewLifecycleStartChecks)
	}
	seen := make(map[string]bool, len(checks))
	for _, check := range checks {
		if !previewBlueprintHealthCheckID.MatchString(check.CheckID) {
			return fmt.Errorf("started preview lifecycle check_id is invalid")
		}
		if seen[check.CheckID] {
			return fmt.Errorf("started preview lifecycle check ids must be unique")
		}
		seen[check.CheckID] = true
		if check.Status != v1.PreviewLifecycleStartCheckPassed && check.Status != v1.PreviewLifecycleStartCheckFailed {
			return fmt.Errorf("started preview lifecycle check status is invalid")
		}
		if check.ObservedAt.IsZero() || check.ObservedAt.After(resultObservedAt) {
			return fmt.Errorf("started preview lifecycle check observed_at is invalid")
		}
	}
	return nil
}
