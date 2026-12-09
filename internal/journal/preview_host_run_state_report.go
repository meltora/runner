package journal

import (
	"context"
	"fmt"
	"time"
)

func validatePreviewHostRunStateReport(update PreviewHostUpdate, report Record) error {
	if err := validatePreviewHostUpdate(update); err != nil {
		return err
	}
	if update.RunState != PreviewHostStopped {
		return fmt.Errorf("preview host run state report requires a stopped run_state")
	}
	if report.ID == "" || report.Kind != KindEvent || len(report.Payload) == 0 {
		return fmt.Errorf("preview host run state report record is invalid")
	}
	return nil
}

func (j *Journal) RecordPreviewHostRunStateReport(ctx context.Context, update PreviewHostUpdate, report Record) error {
	if err := validatePreviewHostRunStateReport(update, report); err != nil {
		return err
	}
	if err := j.ensureCapacity(ctx, len(report.Payload)+len(report.ID)+len(update.RestartPlan)+512); err != nil {
		return err
	}
	conn, err := j.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), `ROLLBACK`)
		}
	}()
	if err := applyPreviewHostUpdate(ctx, conn, update); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT OR IGNORE INTO records (id, kind, payload, created_at) VALUES (?, ?, ?, ?)`,
		report.ID, string(report.Kind), report.Payload, report.CreatedAt.Unix()); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		return err
	}
	committed = true
	return nil
}

func (j *Journal) UnackedEventsWithIDPrefix(ctx context.Context, prefix string, limit int) ([]Record, error) {
	if prefix == "" {
		return nil, fmt.Errorf("unacked event id prefix is required")
	}
	if limit < 1 || limit > 10_000 {
		return nil, fmt.Errorf("unacked limit must be between 1 and 10000")
	}
	rows, err := j.db.QueryContext(ctx,
		`SELECT sequence, id, payload, created_at FROM records
		WHERE kind = ? AND acked_at IS NULL AND substr(id, 1, ?) = ? ORDER BY sequence ASC LIMIT ?`,
		string(KindEvent), len(prefix), prefix, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Record
	for rows.Next() {
		record := Record{Kind: KindEvent}
		var sequence, createdAt int64
		if err := rows.Scan(&sequence, &record.ID, &record.Payload, &createdAt); err != nil {
			return nil, err
		}
		record.Sequence = Sequence(sequence)
		record.CreatedAt = time.Unix(createdAt, 0)
		out = append(out, record)
	}
	return out, rows.Err()
}
