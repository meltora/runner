package journal

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/lease"
)

func journalTestLease(attempt string, token uint64) lease.Lease {
	return lease.Lease{
		LeaseID: "lease-" + attempt, JobID: "job-" + attempt, AttemptID: attempt, Kind: v1.JobKindBuild,
		ManifestID: "manifest-" + attempt, ManifestDigest: strings.Repeat("a", 64), WorkflowRevision: 3,
		FencingToken: token,
		AcquiredAt:   time.Unix(1_700_000_000, 0),
		ExpiresAt:    time.Unix(1_700_000_600, 0),
	}
}

func TestLeasesRoundTripPerAttemptAndClear(t *testing.T) {
	t.Parallel()
	j := openTest(t)
	ctx := context.Background()
	first, second := journalTestLease("attempt-1", 42), journalTestLease("attempt-2", 7)
	for _, l := range []lease.Lease{second, first} {
		if err := j.SaveLease(ctx, l); err != nil {
			t.Fatalf("SaveLease: %v", err)
		}
	}
	got, err := j.LoadLeases(ctx)
	if err != nil {
		t.Fatalf("LoadLeases: %v", err)
	}
	if len(got) != 2 || got[0] != first || got[1] != second {
		t.Fatalf("LoadLeases = %+v", got)
	}
	renewed := first
	renewed.ExpiresAt = renewed.ExpiresAt.Add(time.Hour)
	if err := j.SaveLease(ctx, renewed); err != nil {
		t.Fatal(err)
	}
	if err := j.ClearLease(ctx, "wrong-attempt"); err != nil {
		t.Fatalf("ClearLease wrong attempt: %v", err)
	}
	if got, _ := j.LoadLeases(ctx); len(got) != 2 || got[0] != renewed {
		t.Fatalf("leases after renewal = %+v", got)
	}
	if err := j.ClearLease(ctx, first.AttemptID); err != nil {
		t.Fatalf("ClearLease: %v", err)
	}
	if got, err := j.LoadLeases(ctx); err != nil || len(got) != 1 || got[0] != second {
		t.Fatalf("LoadLeases after clear = %+v, %v", got, err)
	}
}

func TestLeaseDirectoriesAreRecordedPerAttempt(t *testing.T) {
	t.Parallel()
	j := openTest(t)
	ctx := context.Background()
	if err := j.AddLeaseDirectory(ctx, "attempt-1", "/state/jobs/job-1"); err == nil {
		t.Fatal("a directory was recorded for an attempt without a lease")
	}
	for _, l := range []lease.Lease{journalTestLease("attempt-1", 1), journalTestLease("attempt-2", 1)} {
		if err := j.SaveLease(ctx, l); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"/state/jobs/job-1", "/state/job-homes/home-1", "/state/jobs/job-1"} {
		if err := j.AddLeaseDirectory(ctx, "attempt-1", dir); err != nil {
			t.Fatal(err)
		}
	}
	if err := j.AddLeaseDirectory(ctx, "attempt-2", "/state/jobs/job-2"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "relative/dir", "/state/../etc", "/state/jobs/job-1/"} {
		if err := j.AddLeaseDirectory(ctx, "attempt-1", bad); err == nil {
			t.Fatalf("directory %q was recorded", bad)
		}
	}
	if err := j.SaveLease(ctx, journalTestLease("attempt-1", 1)); err != nil {
		t.Fatal(err)
	}
	dirs, err := j.LeaseDirectories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(dirs["attempt-1"], ",") != "/state/jobs/job-1,/state/job-homes/home-1" || strings.Join(dirs["attempt-2"], ",") != "/state/jobs/job-2" {
		t.Fatalf("directories = %+v", dirs)
	}
	if err := j.ClearLease(ctx, "attempt-1"); err != nil {
		t.Fatal(err)
	}
	if dirs, err := j.LeaseDirectories(ctx); err != nil || len(dirs) != 1 {
		t.Fatalf("directories after clear = %+v, %v", dirs, err)
	}
}

func TestLeaseDirectoriesAreBounded(t *testing.T) {
	t.Parallel()
	j := openTest(t)
	ctx := context.Background()
	if err := j.SaveLease(ctx, journalTestLease("attempt-1", 1)); err != nil {
		t.Fatal(err)
	}
	for index := range MaxLeaseDirectories {
		if err := j.AddLeaseDirectory(ctx, "attempt-1", "/state/d"+strings.Repeat("x", index+1)); err != nil {
			t.Fatal(err)
		}
	}
	if err := j.AddLeaseDirectory(ctx, "attempt-1", "/state/one-too-many"); err == nil {
		t.Fatal("directory list grew past its bound")
	}
}

func createLegacyActiveLease(t *testing.T, path, statements string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(statements); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

func tableExists(t *testing.T, j *Journal, name string) bool {
	t.Helper()
	var count int
	if err := j.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count == 1
}

func TestSingletonLeaseMigratesOnceAndKeepsTheLease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.db")
	createLegacyActiveLease(t, path, `
		CREATE TABLE active_lease (
			singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
			lease_id TEXT NOT NULL,
			job_id TEXT NOT NULL,
			attempt_id TEXT NOT NULL,
			kind TEXT NOT NULL,
			manifest_id TEXT NOT NULL,
			manifest_digest TEXT NOT NULL,
			workflow_revision INTEGER NOT NULL,
			fencing_token INTEGER NOT NULL,
			acquired_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL
		);
		INSERT INTO active_lease VALUES (1, 'lease-attempt-1', 'job-attempt-1', 'attempt-1', 'build', 'manifest-attempt-1', '`+strings.Repeat("a", 64)+`', 3, 42, 1700000000, 1700000600);
	`)
	want := journalTestLease("attempt-1", 42)
	for range 3 {
		j, err := Open(path)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		got, err := j.LoadLeases(context.Background())
		if err != nil || len(got) != 1 || got[0] != want {
			_ = j.Close()
			t.Fatalf("LoadLeases after migration = %+v, %v", got, err)
		}
		if tableExists(t, j, "active_lease") || !tableExists(t, j, "active_leases") {
			_ = j.Close()
			t.Fatal("the singleton table must be replaced by active_leases")
		}
		if err := j.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEmptySingletonLeaseTableMigrates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.db")
	createLegacyActiveLease(t, path, `CREATE TABLE active_lease (singleton INTEGER PRIMARY KEY CHECK (singleton = 1), job_id TEXT NOT NULL, attempt_id TEXT NOT NULL, kind TEXT NOT NULL, fencing_token INTEGER NOT NULL, acquired_at INTEGER NOT NULL, expires_at INTEGER NOT NULL);`)
	j, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = j.Close() }()
	if got, err := j.LoadLeases(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("LoadLeases = %+v, %v", got, err)
	}
	if tableExists(t, j, "active_lease") {
		t.Fatal("empty singleton table was kept")
	}
}

func TestLegacyActiveLeaseWithoutAuthorityMigratesAndFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.db")
	createLegacyActiveLease(t, path, `
		CREATE TABLE active_lease (
			singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
			job_id TEXT NOT NULL,
			attempt_id TEXT NOT NULL,
			kind TEXT NOT NULL,
			fencing_token INTEGER NOT NULL,
			acquired_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL
		);
		INSERT INTO active_lease
			(singleton, job_id, attempt_id, kind, fencing_token, acquired_at, expires_at)
		VALUES (1, 'job-legacy', 'attempt-legacy', 'build', 1, 1, 4102444800);
	`)
	j, err := Open(path)
	if err != nil {
		t.Fatalf("Open legacy journal: %v", err)
	}
	defer func() { _ = j.Close() }()
	if _, err := j.LoadLeases(context.Background()); err == nil || !strings.Contains(err.Error(), "drain the runner") {
		t.Fatalf("legacy active lease was accepted: %v", err)
	}
	if tableExists(t, j, "active_lease") {
		t.Fatal("legacy singleton table was kept")
	}
}

func TestLeasePersistenceRejectsAnInvalidLease(t *testing.T) {
	t.Parallel()
	j := openTest(t)
	if err := j.SaveLease(context.Background(), lease.Lease{JobID: "job-1", AttemptID: "attempt-1", Kind: v1.JobKindBuild, FencingToken: 1, ExpiresAt: time.Now().Add(time.Hour)}); err == nil {
		t.Fatal("lease without authority was saved")
	}
	if got, err := j.LoadLeases(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("LoadLeases = %+v, %v", got, err)
	}
}
