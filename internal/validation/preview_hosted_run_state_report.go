package validation

import (
	"fmt"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func PreviewHostedRunStateEvent(value v1.PreviewHostedRunStateEvent) error {
	if value.Kind != v1.EventPreviewHostedRunState {
		return fmt.Errorf("preview hosted run state kind is invalid")
	}
	if value.SchemaVersion != v1.PreviewHostedRunStateSchemaVersion {
		return fmt.Errorf("preview hosted run state schema_version is unsupported")
	}
	for field, id := range map[string]string{
		"preview_id":      value.PreviewID,
		"organization_id": value.OrganizationID,
		"project_id":      value.ProjectID,
	} {
		if err := ID(field, id); err != nil {
			return err
		}
	}
	if err := PreviewKey(value.PreviewKey); err != nil {
		return err
	}
	if !previewDeployIdempotencyPattern.MatchString(value.IdempotencyKey) {
		return fmt.Errorf("preview hosted run state idempotency_key is invalid")
	}
	if value.RunState != v1.PreviewHostedRunStateStopped {
		return fmt.Errorf("preview hosted run state run_state is invalid")
	}
	if value.ObservedAt.IsZero() {
		return fmt.Errorf("preview hosted run state observed_at is required")
	}
	return nil
}
