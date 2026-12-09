package journal

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const previewHostTable054 = `
	CREATE TABLE preview_hosts (
		idempotency_key TEXT PRIMARY KEY,
		preview_id TEXT NOT NULL,
		preview_key TEXT NOT NULL,
		operation_digest TEXT NOT NULL,
		organization_id TEXT NOT NULL,
		project_id TEXT NOT NULL,
		execution_manifest_id TEXT NOT NULL,
		execution_manifest_digest TEXT NOT NULL,
		commit_set_digest TEXT NOT NULL,
		blueprint_id TEXT NOT NULL,
		blueprint_version TEXT NOT NULL,
		blueprint_digest TEXT NOT NULL,
		memory_mb INTEGER NOT NULL,
		original_expires_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL,
		state TEXT NOT NULL CHECK (state IN ('deploying', 'deployed', 'destroying', 'destroyed', 'failed', 'uncertain')),
		result BLOB,
		destroy_reason TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`

const testRestartPlan = `{"schema_version":1,"services":[],"health_checks":[{"id":"home","path":"/","expected_status":200}]}`

func TestPreviewHostDefaultsToRunningWithoutARestartPlan(t *testing.T) {
	j := openTest(t)
	ctx := context.Background()
	host := testPreviewHost("preview-1", "preview-deploy-"+strings.Repeat("1", 64))
	stored, inserted, err := j.InsertPreviewHost(ctx, host)
	if err != nil || !inserted {
		t.Fatalf("inserted=%v err=%v", inserted, err)
	}
	if stored.RunState != PreviewHostRunning || stored.RestartPlan != nil {
		t.Fatalf("run_state=%q restart_plan=%q", stored.RunState, stored.RestartPlan)
	}
}

func TestPreviewHostRunStateAndRestartPlanAreDurable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.db")
	j, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	host := testPreviewHost("preview-1", "preview-deploy-"+strings.Repeat("1", 64))
	if _, _, err := j.InsertPreviewHost(ctx, host); err != nil {
		t.Fatal(err)
	}
	if err := j.UpdatePreviewHost(ctx, PreviewHostUpdate{
		IdempotencyKey: host.IdempotencyKey, State: PreviewHostDeployed, RestartPlan: []byte(testRestartPlan),
	}); err != nil {
		t.Fatal(err)
	}
	if err := j.UpdatePreviewHost(ctx, PreviewHostUpdate{
		IdempotencyKey: host.IdempotencyKey, State: PreviewHostDeployed, RunState: PreviewHostStopped,
	}); err != nil {
		t.Fatal(err)
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	j, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.Close() })
	stored, _, err := j.PreviewHostByPreviewID(ctx, host.PreviewID)
	if err != nil || stored.RunState != PreviewHostStopped || string(stored.RestartPlan) != testRestartPlan {
		t.Fatalf("stored=%+v err=%v", stored, err)
	}
	expires := stored.ExpiresAt.Add(time.Hour)
	if err := j.UpdatePreviewHost(ctx, PreviewHostUpdate{
		IdempotencyKey: host.IdempotencyKey, State: PreviewHostDeployed, ExpiresAt: &expires,
	}); err != nil {
		t.Fatal(err)
	}
	stored, _, err = j.PreviewHostByIdempotencyKey(ctx, host.IdempotencyKey)
	if err != nil || stored.RunState != PreviewHostStopped || string(stored.RestartPlan) != testRestartPlan {
		t.Fatalf("an update without run state or plan changed them: %+v err=%v", stored, err)
	}
	if err := j.UpdatePreviewHost(ctx, PreviewHostUpdate{
		IdempotencyKey: host.IdempotencyKey, State: PreviewHostDeployed, RunState: PreviewHostRunning,
	}); err != nil {
		t.Fatal(err)
	}
	live, err := j.LivePreviewHosts(ctx)
	if err != nil || len(live) != 1 || live[0].RunState != PreviewHostRunning || string(live[0].RestartPlan) != testRestartPlan {
		t.Fatalf("live=%+v err=%v", live, err)
	}
}

func TestPreviewHostRefusesInvalidRunStateAndRestartPlan(t *testing.T) {
	j := openTest(t)
	ctx := context.Background()
	host := testPreviewHost("preview-1", "preview-deploy-"+strings.Repeat("1", 64))
	invalidInserts := map[string]func(*PreviewHost){
		"unknown run state":   func(h *PreviewHost) { h.RunState = "paused" },
		"plan is not json":    func(h *PreviewHost) { h.RestartPlan = []byte("not json") },
		"plan is not object":  func(h *PreviewHost) { h.RestartPlan = []byte(`["x"]`) },
		"plan is empty bytes": func(h *PreviewHost) { h.RestartPlan = []byte{} },
		"plan is too large": func(h *PreviewHost) {
			h.RestartPlan = []byte(`{"x":"` + strings.Repeat("a", maxPreviewHostRestartPlanBytes) + `"}`)
		},
	}
	for name, mutate := range invalidInserts {
		candidate := host
		mutate(&candidate)
		if _, _, err := j.InsertPreviewHost(ctx, candidate); err == nil {
			t.Fatalf("insert with %s accepted", name)
		}
	}
	if _, _, err := j.InsertPreviewHost(ctx, host); err != nil {
		t.Fatal(err)
	}
	invalidUpdates := map[string]PreviewHostUpdate{
		"unknown run state": {IdempotencyKey: host.IdempotencyKey, State: PreviewHostDeployed, RunState: "paused"},
		"plan is not json":  {IdempotencyKey: host.IdempotencyKey, State: PreviewHostDeployed, RestartPlan: []byte("{")},
		"plan is empty":     {IdempotencyKey: host.IdempotencyKey, State: PreviewHostDeployed, RestartPlan: []byte{}},
	}
	for name, update := range invalidUpdates {
		if err := j.UpdatePreviewHost(ctx, update); err == nil {
			t.Fatalf("update with %s accepted", name)
		}
	}
	stored, _, err := j.PreviewHostByIdempotencyKey(ctx, host.IdempotencyKey)
	if err != nil || stored.State != PreviewHostDeploying || stored.RunState != PreviewHostRunning || stored.RestartPlan != nil {
		t.Fatalf("refused updates changed the row: %+v err=%v", stored, err)
	}
}

func TestPreviewHostSchemaMigratesA054JournalIdempotently(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(previewHostTable054); err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(`
		INSERT INTO preview_hosts (idempotency_key, preview_id, preview_key, operation_digest, organization_id, project_id,
			execution_manifest_id, execution_manifest_digest, commit_set_digest, blueprint_id, blueprint_version, blueprint_digest,
			memory_mb, original_expires_at, expires_at, state, result, destroy_reason, created_at, updated_at)
		VALUES (?, 'preview-1', 'abcdefghijklmnopqrstuvwxyz', ?, 'organization-1', 'project-1', 'manifest-1', ?, ?,
			'node-web', '1', ?, 1024, 1912953600123, 1912953600123, 'deployed', NULL, '', 1, 1)`,
		"preview-deploy-"+strings.Repeat("1", 64), strings.Repeat("a", 64), strings.Repeat("c", 64),
		strings.Repeat("e", 64), strings.Repeat("b", 64)); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() == 0 {
		t.Fatalf("legacy journal not written: %v", err)
	}
	ctx := context.Background()
	for attempt := range 3 {
		j, err := Open(path)
		if err != nil {
			t.Fatalf("open attempt %d: %v", attempt, err)
		}
		stored, found, err := j.PreviewHostByPreviewID(ctx, "preview-1")
		if err != nil || !found || stored.State != PreviewHostDeployed || stored.RunState != PreviewHostRunning || stored.RestartPlan != nil {
			t.Fatalf("attempt %d stored=%+v found=%v err=%v", attempt, stored, found, err)
		}
		if attempt == 1 {
			if err := j.UpdatePreviewHost(ctx, PreviewHostUpdate{
				IdempotencyKey: stored.IdempotencyKey, State: PreviewHostDeployed, RunState: PreviewHostRunning,
			}); err != nil {
				t.Fatal(err)
			}
		}
		if err := j.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
