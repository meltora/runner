package journal

import (
	"bytes"
	"encoding/json"
	"fmt"
)

const maxPreviewHostRestartPlanBytes = 32 << 10

type PreviewHostRunState string

const (
	PreviewHostRunning PreviewHostRunState = "running"
	PreviewHostStopped PreviewHostRunState = "stopped"
)

func (state PreviewHostRunState) valid() bool {
	return state == PreviewHostRunning || state == PreviewHostStopped
}

func validPreviewHostRunState(state PreviewHostRunState) error {
	if state != "" && !state.valid() {
		return fmt.Errorf("preview host run_state is invalid")
	}
	return nil
}

func validPreviewHostRestartPlan(plan []byte) error {
	if plan == nil {
		return nil
	}
	if len(plan) > maxPreviewHostRestartPlanBytes {
		return fmt.Errorf("preview host restart_plan is too large")
	}
	trimmed := bytes.TrimSpace(plan)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return fmt.Errorf("preview host restart_plan must be a JSON object")
	}
	return nil
}

func restartPlanArgument(plan []byte) any {
	if plan == nil {
		return nil
	}
	return plan
}

func (j *Journal) ensurePreviewHostRunColumns() error {
	columns, err := j.previewHostColumnNames()
	if err != nil {
		return err
	}
	additions := []struct {
		name, definition string
	}{
		{"run_state", `run_state TEXT NOT NULL DEFAULT 'running' CHECK (run_state IN ('running', 'stopped'))`},
		{"restart_plan", `restart_plan BLOB`},
	}
	for _, addition := range additions {
		if columns[addition.name] {
			continue
		}
		if _, err := j.db.Exec(`ALTER TABLE preview_hosts ADD COLUMN ` + addition.definition); err != nil {
			return fmt.Errorf("add preview host %s column: %w", addition.name, err)
		}
	}
	return nil
}

func (j *Journal) previewHostColumnNames() (map[string]bool, error) {
	rows, err := j.db.Query(`PRAGMA table_info(preview_hosts)`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	columns := map[string]bool{}
	for rows.Next() {
		var index, notNull, primaryKey int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&index, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, err
		}
		columns[name] = true
	}
	return columns, rows.Err()
}
