package v1

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

const (
	EventPreviewHostedRunState            = "preview_hosted_run_state"
	PreviewHostedRunStateSchemaVersion    = 1
	PreviewHostedRunStateEventIDPrefix    = "preview-hosted-run-state-"
	previewHostedRunStateObservedAtLayout = "2006-01-02T15:04:05.000Z"
)

type PreviewHostedRunState string

const PreviewHostedRunStateStopped PreviewHostedRunState = "stopped"

type PreviewHostedRunStateEvent struct {
	Kind           string
	SchemaVersion  int
	PreviewID      string
	OrganizationID string
	ProjectID      string
	PreviewKey     string
	IdempotencyKey string
	RunState       PreviewHostedRunState
	ObservedAt     time.Time
}

type previewHostedRunStateWire struct {
	Kind           string                `json:"kind"`
	SchemaVersion  int                   `json:"schema_version"`
	PreviewID      string                `json:"preview_id"`
	OrganizationID string                `json:"organization_id"`
	ProjectID      string                `json:"project_id"`
	PreviewKey     string                `json:"preview_key"`
	IdempotencyKey string                `json:"idempotency_key"`
	RunState       PreviewHostedRunState `json:"run_state"`
	ObservedAt     string                `json:"observed_at"`
}

func (event PreviewHostedRunStateEvent) MarshalJSON() ([]byte, error) {
	return json.Marshal(previewHostedRunStateWire{
		Kind: event.Kind, SchemaVersion: event.SchemaVersion, PreviewID: event.PreviewID,
		OrganizationID: event.OrganizationID, ProjectID: event.ProjectID, PreviewKey: event.PreviewKey,
		IdempotencyKey: event.IdempotencyKey, RunState: event.RunState,
		ObservedAt: previewLifecycleCanonicalTime(event.ObservedAt),
	})
}

func (event *PreviewHostedRunStateEvent) UnmarshalJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var wire previewHostedRunStateWire
	if err := decoder.Decode(&wire); err != nil {
		return fmt.Errorf("preview hosted run state is invalid: %w", err)
	}
	observedAt, err := time.Parse(previewHostedRunStateObservedAtLayout, wire.ObservedAt)
	if err != nil || previewLifecycleCanonicalTime(observedAt) != wire.ObservedAt {
		return fmt.Errorf("preview hosted run state observed_at is not canonical")
	}
	*event = PreviewHostedRunStateEvent{
		Kind: wire.Kind, SchemaVersion: wire.SchemaVersion, PreviewID: wire.PreviewID,
		OrganizationID: wire.OrganizationID, ProjectID: wire.ProjectID, PreviewKey: wire.PreviewKey,
		IdempotencyKey: wire.IdempotencyKey, RunState: wire.RunState, ObservedAt: observedAt,
	}
	return nil
}

func NewPreviewHostedRunStateEvent(subject PreviewHostedDestroyedSubject, observedAt time.Time) PreviewHostedRunStateEvent {
	return PreviewHostedRunStateEvent{
		Kind: EventPreviewHostedRunState, SchemaVersion: PreviewHostedRunStateSchemaVersion,
		PreviewID: subject.PreviewID, OrganizationID: subject.OrganizationID, ProjectID: subject.ProjectID,
		PreviewKey: subject.PreviewKey, IdempotencyKey: subject.IdempotencyKey,
		RunState: PreviewHostedRunStateStopped, ObservedAt: observedAt.UTC().Truncate(time.Millisecond),
	}
}

func PreviewHostedRunStateEventID(previewID, idempotencyKey string, observedAt time.Time) string {
	digest := sha256.Sum256([]byte(previewID + "\x00" + idempotencyKey + "\x00" + previewLifecycleCanonicalTime(observedAt)))
	return PreviewHostedRunStateEventIDPrefix + hex.EncodeToString(digest[:])
}
