package journal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/lease"
)

const (
	MaxLeaseDirectories     = 64
	maxLeaseDirectoryLength = 4096
)

func (j *Journal) ensureActiveLeasesSchema() error {
	if _, err := j.db.Exec(`
		CREATE TABLE IF NOT EXISTS active_leases (
			attempt_id TEXT PRIMARY KEY,
			lease_id TEXT NOT NULL,
			job_id TEXT NOT NULL,
			kind TEXT NOT NULL,
			manifest_id TEXT NOT NULL,
			manifest_digest TEXT NOT NULL,
			workflow_revision INTEGER NOT NULL,
			fencing_token INTEGER NOT NULL,
			acquired_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL,
			directories TEXT NOT NULL DEFAULT '[]'
		)`); err != nil {
		return err
	}
	var legacy int
	if err := j.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='active_lease'`).Scan(&legacy); err != nil {
		return err
	}
	if legacy == 0 {
		return nil
	}
	if err := j.ensureActiveLeaseAuthorityColumns(); err != nil {
		return err
	}
	tx, err := j.db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`
		INSERT OR IGNORE INTO active_leases (attempt_id, lease_id, job_id, kind, manifest_id, manifest_digest, workflow_revision, fencing_token, acquired_at, expires_at)
		SELECT attempt_id, lease_id, job_id, kind, manifest_id, manifest_digest, workflow_revision, fencing_token, acquired_at, expires_at FROM active_lease`); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("migrate the active lease: %w", err)
	}
	if _, err := tx.Exec(`DROP TABLE active_lease`); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("migrate the active lease: %w", err)
	}
	return tx.Commit()
}

func (j *Journal) SaveLease(ctx context.Context, l lease.Lease) error {
	if !l.HasManifestAuthority() {
		return fmt.Errorf("refuse to persist lease without immutable manifest authority")
	}
	_, err := j.db.ExecContext(ctx, `
		INSERT INTO active_leases (attempt_id, lease_id, job_id, kind, manifest_id, manifest_digest, workflow_revision, fencing_token, acquired_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(attempt_id) DO UPDATE SET
			lease_id=excluded.lease_id, job_id=excluded.job_id, kind=excluded.kind,
			manifest_id=excluded.manifest_id, manifest_digest=excluded.manifest_digest, workflow_revision=excluded.workflow_revision,
			fencing_token=excluded.fencing_token, acquired_at=excluded.acquired_at, expires_at=excluded.expires_at`,
		l.AttemptID, l.LeaseID, l.JobID, string(l.Kind), l.ManifestID, l.ManifestDigest, l.WorkflowRevision,
		l.FencingToken, l.AcquiredAt.Unix(), l.ExpiresAt.Unix())
	return err
}

func (j *Journal) LoadLeases(ctx context.Context) ([]lease.Lease, error) {
	rows, err := j.db.QueryContext(ctx, `SELECT lease_id, job_id, attempt_id, kind, manifest_id, manifest_digest, workflow_revision, fencing_token, acquired_at, expires_at FROM active_leases ORDER BY attempt_id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []lease.Lease
	for rows.Next() {
		var l lease.Lease
		var kind string
		var acquired, expires int64
		if err := rows.Scan(&l.LeaseID, &l.JobID, &l.AttemptID, &kind, &l.ManifestID, &l.ManifestDigest, &l.WorkflowRevision,
			&l.FencingToken, &acquired, &expires); err != nil {
			return nil, err
		}
		l.Kind = v1.JobKind(kind)
		l.AcquiredAt = time.Unix(acquired, 0)
		l.ExpiresAt = time.Unix(expires, 0)
		if !l.HasManifestAuthority() {
			return nil, fmt.Errorf("active lease is missing immutable manifest authority; drain the runner before upgrading")
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (j *Journal) ClearLease(ctx context.Context, attemptID string) error {
	_, err := j.db.ExecContext(ctx, `DELETE FROM active_leases WHERE attempt_id=?`, attemptID)
	return err
}

func (j *Journal) AddLeaseDirectory(ctx context.Context, attemptID, dir string) error {
	if dir == "" || len(dir) > maxLeaseDirectoryLength || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return errors.New("lease directory must be a clean absolute path")
	}
	tx, err := j.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var raw string
	if err := tx.QueryRowContext(ctx, `SELECT directories FROM active_leases WHERE attempt_id=?`, attemptID).Scan(&raw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("attempt %s has no saved lease", attemptID)
		}
		return err
	}
	dirs, err := decodeLeaseDirectories(raw)
	if err != nil {
		return err
	}
	if slices.Contains(dirs, dir) {
		return nil
	}
	if len(dirs) >= MaxLeaseDirectories {
		return fmt.Errorf("attempt %s already records %d directories", attemptID, MaxLeaseDirectories)
	}
	encoded, err := json.Marshal(append(dirs, dir))
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE active_leases SET directories=? WHERE attempt_id=?`, string(encoded), attemptID); err != nil {
		return err
	}
	return tx.Commit()
}

func (j *Journal) LeaseDirectories(ctx context.Context) (map[string][]string, error) {
	rows, err := j.db.QueryContext(ctx, `SELECT attempt_id, directories FROM active_leases`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string][]string{}
	for rows.Next() {
		var attemptID, raw string
		if err := rows.Scan(&attemptID, &raw); err != nil {
			return nil, err
		}
		dirs, err := decodeLeaseDirectories(raw)
		if err != nil {
			return nil, err
		}
		out[attemptID] = dirs
	}
	return out, rows.Err()
}

func decodeLeaseDirectories(raw string) ([]string, error) {
	var dirs []string
	if err := json.Unmarshal([]byte(raw), &dirs); err != nil {
		return nil, fmt.Errorf("saved lease directories are malformed: %w", err)
	}
	return dirs, nil
}
