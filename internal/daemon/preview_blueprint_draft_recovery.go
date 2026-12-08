package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/validation"
)

func (d *Daemon) completePreviewBlueprintDraftCommand(ctx context.Context, env v1.Envelope, command v1.CommandPayload, owner string, uncertain bool) {
	defer d.agentConfigScanCommandFinish(env.ID)
	err := validatePreviewBlueprintDraftCommandBoundary(command)
	if err == nil && env.ID != v1.PreviewBlueprintDraftCommandMessageID(command.PreviewBlueprintDraft.RequestID) {
		err = rejectCommand(v1.CommandAckReasonInvalidCommand, nil)
	}
	if err == nil && !d.cfg.PreviewBlueprintDraft.Enabled {
		err = rejectCommand(v1.CommandAckReasonUnsupportedCommand, nil)
	}
	if err != nil {
		d.finishAgentConfigScanReceipt(ctx, env.ID, owner, err)
		return
	}
	a := *command.PreviewBlueprintDraft
	resultID := v1.PreviewBlueprintDraftResultEventID(a.RequestID)
	found, err := d.hasPreviewBlueprintDraftResult(ctx, resultID, env.ID, a)
	if err != nil {
		d.logger.Error("read durable preview blueprint draft result", "id", env.ID)
		return
	}
	if found {
		d.finishAgentConfigScanReceipt(ctx, env.ID, owner, nil)
		return
	}
	outcome := previewBlueprintDraftFailure(v1.PreviewBlueprintDraftFailedInterrupted)
	if !uncertain {
		draftCtx, finish, startErr := d.beginPreviewBlueprintDraft(ctx, a)
		if startErr != nil {
			d.finishAgentConfigScanReceipt(ctx, env.ID, owner, startErr)
			return
		}
		outcome = d.draftPreviewBlueprint(draftCtx, a, env.ProviderCredential)
		outcome = d.finalizePreviewBlueprintDraft(draftCtx, outcome)
		finish()
	}
	event := previewBlueprintDraftResultEvent(a, env.ID, outcome)
	if err := validation.PreviewBlueprintDraftResultEvent(event); err != nil {
		d.logger.Error("invalid preview blueprint draft result", "id", env.ID)
		return
	}
	durableCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := d.sendEventWithStableID(durableCtx, resultID, event); err != nil {
		d.logger.Error("persist preview blueprint draft result", "id", env.ID)
		return
	}
	d.finishAgentConfigScanReceipt(durableCtx, env.ID, owner, nil)
}

func (d *Daemon) hasPreviewBlueprintDraftResult(ctx context.Context, resultID, commandID string, a v1.PreviewBlueprintDraftAuthority) (bool, error) {
	record, found, err := d.journal.LoadRecord(ctx, resultID)
	if err != nil || !found {
		return false, err
	}
	if record.Kind != journal.KindEvent {
		return false, fmt.Errorf("unexpected preview blueprint draft result record kind")
	}
	var wire struct {
		Version  int             `json:"version"`
		Type     v1.MessageType  `json:"type"`
		ID       string          `json:"id"`
		SentAt   time.Time       `json:"sent_at"`
		RunnerID string          `json:"runner_id,omitempty"`
		Payload  json.RawMessage `json:"payload"`
	}
	decoder := json.NewDecoder(bytes.NewReader(record.Payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&wire) != nil || decoder.Decode(&struct{}{}) != io.EOF || wire.Version != v1.ProtocolVersion || wire.Type != v1.TypeEvent || wire.ID != resultID || wire.RunnerID != d.runnerID || wire.SentAt.IsZero() {
		return false, fmt.Errorf("invalid stored preview blueprint draft event")
	}
	event, err := validation.ParsePreviewBlueprintDraftResultEvent(wire.Payload)
	if err != nil {
		return false, err
	}
	if event.PreviewBlueprintDraftAuthority != a || event.CommandMessageID != commandID {
		return false, fmt.Errorf("stored preview blueprint draft result authority mismatch")
	}
	return true, nil
}
