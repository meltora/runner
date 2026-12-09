package v1

import "time"

const MaxPreviewLifecycleStartChecks = 32

type PreviewLifecycleStartCheckStatus string

const (
	PreviewLifecycleStartCheckPassed PreviewLifecycleStartCheckStatus = "passed"
	PreviewLifecycleStartCheckFailed PreviewLifecycleStartCheckStatus = "failed"
)

type PreviewLifecycleStartCheck struct {
	CheckID    string                           `json:"check_id"`
	Status     PreviewLifecycleStartCheckStatus `json:"status"`
	ObservedAt time.Time                        `json:"observed_at"`
}

func previewCanonicalStartChecks(checks []PreviewLifecycleStartCheck) []any {
	canonical := make([]any, len(checks))
	for index, check := range checks {
		canonical[index] = map[string]any{
			"check_id":    check.CheckID,
			"status":      string(check.Status),
			"observed_at": previewLifecycleCanonicalTime(check.ObservedAt),
		}
	}
	return canonical
}
