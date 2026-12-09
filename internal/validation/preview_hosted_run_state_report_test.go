package validation

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const hostedPreviewRunStateVectorsPath = "../../api/runner/v1/testdata/hosted_preview_run_state_report_v1_vectors.json"

func hostedRunStateVectorPayload(t *testing.T, name string) json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(hostedPreviewRunStateVectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]json.RawMessage
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	var vector struct {
		Envelope struct {
			Payload json.RawMessage `json:"payload"`
		} `json:"envelope"`
	}
	if err := json.Unmarshal(file[name], &vector); err != nil {
		t.Fatal(err)
	}
	payload := vector.Envelope.Payload
	if len(payload) == 0 {
		t.Fatalf("vector %s has no payload", name)
	}
	return payload
}

func decodeAndValidateRunState(payload json.RawMessage) error {
	var event v1.PreviewHostedRunStateEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return err
	}
	return PreviewHostedRunStateEvent(event)
}

func TestPreviewHostedRunStateEventAcceptsTheAppVectors(t *testing.T) {
	for _, name := range []string{"report-stopped", "invalid-envelope-id-mismatch"} {
		if err := decodeAndValidateRunState(hostedRunStateVectorPayload(t, name)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestPreviewHostedRunStateEventRejectsTheAppRejectVectors(t *testing.T) {
	for _, name := range []string{
		"invalid-run-state-running",
		"invalid-run-state-missing",
		"invalid-schema-version-2",
		"invalid-unknown-field",
		"invalid-observed-at-second-precision",
	} {
		if err := decodeAndValidateRunState(hostedRunStateVectorPayload(t, name)); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
}

func TestPreviewHostedRunStateEventRejectsUnsafeFields(t *testing.T) {
	valid := v1.NewPreviewHostedRunStateEvent(v1.PreviewHostedDestroyedSubject{
		PreviewID: "preview-1", OrganizationID: "organization-1", ProjectID: "project-1",
		PreviewKey:     "abcdefghijklmnopqrstuvwxyz",
		IdempotencyKey: "preview-deploy-7777777777777777777777777777777777777777777777777777777777777777",
	}, time.Date(2030, 8, 14, 12, 40, 0, 0, time.UTC))
	if err := PreviewHostedRunStateEvent(valid); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*v1.PreviewHostedRunStateEvent){
		"kind":            func(event *v1.PreviewHostedRunStateEvent) { event.Kind = v1.EventPreviewHostedDestroyed },
		"schema version":  func(event *v1.PreviewHostedRunStateEvent) { event.SchemaVersion = 2 },
		"preview id":      func(event *v1.PreviewHostedRunStateEvent) { event.PreviewID = "" },
		"organization id": func(event *v1.PreviewHostedRunStateEvent) { event.OrganizationID = "bad id" },
		"project id":      func(event *v1.PreviewHostedRunStateEvent) { event.ProjectID = "" },
		"preview key":     func(event *v1.PreviewHostedRunStateEvent) { event.PreviewKey = "short" },
		"idempotency key": func(event *v1.PreviewHostedRunStateEvent) { event.IdempotencyKey = "preview-deploy-1" },
		"run state":       func(event *v1.PreviewHostedRunStateEvent) { event.RunState = "running" },
		"observed at":     func(event *v1.PreviewHostedRunStateEvent) { event.ObservedAt = time.Time{} },
	} {
		event := valid
		mutate(&event)
		if err := PreviewHostedRunStateEvent(event); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
}
