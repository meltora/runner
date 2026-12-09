package daemon

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/validation"
)

const previewHostRunStateReportBatch = 100

func (d *Daemon) commitPreviewHostStoppedWithReport(
	ctx context.Context,
	current journal.PreviewHost,
	observedAt time.Time,
) error {
	event := v1.NewPreviewHostedRunStateEvent(v1.PreviewHostedDestroyedSubject{
		PreviewID: current.PreviewID, OrganizationID: current.OrganizationID, ProjectID: current.ProjectID,
		PreviewKey: current.PreviewKey, IdempotencyKey: current.IdempotencyKey,
	}, observedAt)
	if err := validation.PreviewHostedRunStateEvent(event); err != nil {
		return err
	}
	now := time.Now()
	envelope := v1.Envelope{
		Version: v1.ProtocolVersion, Type: v1.TypeEvent,
		ID:     v1.PreviewHostedRunStateEventID(event.PreviewID, event.IdempotencyKey, event.ObservedAt),
		SentAt: now, RunnerID: d.runnerID, Payload: event,
	}
	raw, err := json.Marshal(envelope)
	if err != nil {
		return err
	}
	return d.journal.RecordPreviewHostRunStateReport(ctx, journal.PreviewHostUpdate{
		IdempotencyKey: current.IdempotencyKey, State: journal.PreviewHostDeployed, RunState: journal.PreviewHostStopped,
	}, journal.Record{ID: envelope.ID, Kind: journal.KindEvent, Payload: raw, CreatedAt: now})
}

func (d *Daemon) deliverPreviewHostRunStateReports(ctx context.Context) error {
	if d.eventSink == nil && d.client == nil {
		return nil
	}
	pending, err := d.journal.UnackedEventsWithIDPrefix(ctx, v1.PreviewHostedRunStateEventIDPrefix, previewHostRunStateReportBatch)
	if err != nil {
		return err
	}
	for _, record := range pending {
		envelope, valid := decodeReplayEnvelope(record)
		if !valid {
			continue
		}
		raw, _ := envelope.Payload.(json.RawMessage)
		var event v1.PreviewHostedRunStateEvent
		if err := json.Unmarshal(raw, &event); err != nil || validation.PreviewHostedRunStateEvent(event) != nil {
			continue
		}
		if err := d.sendPreviewHostRunStateReport(ctx, envelope, event); err != nil {
			d.logger.Debug("hosted preview run state report queued for replay", "event_id", envelope.ID)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return nil
}

func (d *Daemon) sendPreviewHostRunStateReport(ctx context.Context, envelope v1.Envelope, event v1.PreviewHostedRunStateEvent) error {
	if d.eventSink != nil {
		return d.eventSink(ctx, event)
	}
	return d.client.SendEvent(ctx, envelope)
}

func isPreviewHostRunStateReport(eventID string) bool {
	return strings.HasPrefix(eventID, v1.PreviewHostedRunStateEventIDPrefix)
}
