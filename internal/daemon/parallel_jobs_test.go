package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/config"
	"github.com/example/app-runner/internal/hostcapacity"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/lease"
)

func fixedJobHost(totalGiB, availableGiB float64, cpus int) func() (hostcapacity.Host, error) {
	return func() (hostcapacity.Host, error) {
		return hostcapacity.Host{
			MemTotalBytes:     int64(totalGiB * float64(testGiB)),
			MemAvailableBytes: int64(availableGiB * float64(testGiB)),
			CPUs:              cpus,
		}, nil
	}
}

func capacityDaemon(t *testing.T) *Daemon {
	t.Helper()
	jr, _ := testJobRunner(t)
	d := jr.d
	d.leases.Release(jr.job.AttemptID)
	d.jobLoginCapProbe = func() bool { return false }
	return d
}

func addFakeActiveJob(t *testing.T, d *Daemon, attemptID, jobID string, fencing uint64) (*jobRunner, *recordingProcess) {
	t.Helper()
	job := v1.JobSpec{
		JobID: jobID, AttemptID: attemptID, ProjectID: "project-1", FencingToken: fencing, Kind: v1.JobKindBuild,
		LeaseID: "lease-" + attemptID, ManifestID: "manifest-1", ManifestDigest: strings.Repeat("a", 64),
		WorkflowRevision: 2,
	}
	if err := d.leases.Acquire(lease.Lease{
		LeaseID: job.LeaseID, JobID: job.JobID, AttemptID: job.AttemptID, FencingToken: job.FencingToken,
		Kind: job.Kind, ManifestID: job.ManifestID, ManifestDigest: job.ManifestDigest, WorkflowRevision: job.WorkflowRevision,
		ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	process := &recordingProcess{}
	jr := &jobRunner{
		d: d, job: job, workDir: t.TempDir(), logger: slog.Default(), proc: process,
		resources:       &jobResources{},
		decisions:       map[string]chan v1.CommandPayload{},
		seenIdempotency: map[string]*toolCallMemo{},
	}
	jr.ctx, jr.cancel = context.WithCancel(context.Background())
	t.Cleanup(jr.cancel)
	d.jobMu.Lock()
	d.addActiveJobLocked(jr)
	d.jobMu.Unlock()
	return jr, process
}

func installDaemonFakeDocker(t *testing.T, listing string) string {
	t.Helper()
	dir := t.TempDir()
	removed := filepath.Join(dir, "removed")
	script := "#!/bin/sh\nset -eu\n" +
		"if [ \"$1\" = ps ]; then printf '" + strings.ReplaceAll(listing, "\t", `\t`) + "'; exit 0; fi\n" +
		"if [ \"$1\" = rm ]; then shift 2; echo \"$@\" >> '" + removed + "'; exit 0; fi\n" +
		"exit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	return removed
}

func removedContainers(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func mkdirs(t *testing.T, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
}

func assertExists(t *testing.T, want bool, paths ...string) {
	t.Helper()
	for _, path := range paths {
		_, err := os.Lstat(path)
		if exists := err == nil; exists != want {
			t.Fatalf("%s exists=%v, want %v (err %v)", path, exists, want, err)
		}
	}
}

func waitForRetiredAttempt(t *testing.T, d *Daemon, attemptID string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if d.activeJobFor(attemptID) == nil && d.leases.Get(attemptID) == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("attempt %s did not retire", attemptID)
}

func TestHeartbeatJobSlotsFollowFreeMemoryAndCPUs(t *testing.T) {
	cases := []struct {
		name    string
		host    func() (hostcapacity.Host, error)
		slots   int
		limited v1.JobCapacityLimitedBy
	}{
		{"memory", fixedJobHost(8, 7, 4), 3, v1.JobCapacityLimitedByMemory},
		{"cpu", fixedJobHost(64, 60, 16), 16, v1.JobCapacityLimitedByCPU},
		{"minimum", fixedJobHost(8, 2.5, 4), 1, v1.JobCapacityLimitedByMinimum},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := capacityDaemon(t)
			d.jobHostReader = tc.host
			got := d.heartbeatPayload(context.Background())
			if got.JobSlots != tc.slots || got.JobCapacity == nil || got.JobCapacity.LimitedBy != tc.limited {
				t.Fatalf("heartbeat=%+v capacity=%+v", got, got.JobCapacity)
			}
		})
	}
	d := capacityDaemon(t)
	d.jobHostReader = fixedJobHost(8, 7, 4)
	raw, err := json.Marshal(d.heartbeatPayload(context.Background()))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"state":"idle","active_jobs":0,"unacked_count":0,"job_slots":3,"job_capacity":{"limited_by":"memory","memory_available_bytes":7516192768,"memory_per_job_bytes":2147483648,"host_reserve_bytes":1073741824,"cpus":4,"cpus_per_job_milli":1000,"owner_cap":null}}`
	if string(raw) != want {
		t.Fatalf("heartbeat wire\n got %s\nwant %s", raw, want)
	}
}

func TestHeartbeatCountsRunningJobsByTheirUnusedReservation(t *testing.T) {
	d := capacityDaemon(t)
	d.jobHostReader = fixedJobHost(8, 5, 4)
	for _, attemptID := range []string{"attempt-a", "attempt-b"} {
		jr, _ := addFakeActiveJob(t, d, attemptID, "job-"+attemptID, 1)
		jr.resources.observe(hostcapacity.ProcessResources{MemoryCurrentBytes: testGiB / 2})
	}
	got := d.heartbeatPayload(context.Background())
	if got.State != "busy" || got.ActiveJobs != 2 || got.JobSlots != 2 || got.JobCapacity.LimitedBy != v1.JobCapacityLimitedByMemory {
		t.Fatalf("heartbeat=%+v capacity=%+v", got, got.JobCapacity)
	}
	d.jobMu.Lock()
	admits := d.admitsJobLocked()
	d.jobMu.Unlock()
	if admits {
		t.Fatal("a third job was admitted although memory is reserved for the two running jobs")
	}
}

func TestHeartbeatOwnerCapAndLoginCap(t *testing.T) {
	d := capacityDaemon(t)
	d.jobHostReader = fixedJobHost(64, 60, 16)
	cap := config.MaxJobs(2)
	d.cfg.MaxJobs = &cap
	got := d.heartbeatPayload(context.Background())
	if got.JobSlots != 2 || got.JobCapacity.LimitedBy != v1.JobCapacityLimitedByOwnerCap ||
		got.JobCapacity.OwnerCap == nil || *got.JobCapacity.OwnerCap != 2 {
		t.Fatalf("owner cap heartbeat=%+v capacity=%+v", got, got.JobCapacity)
	}
	d.cfg.MaxJobs = nil
	d.jobLoginCapProbe = func() bool { return true }
	got = d.heartbeatPayload(context.Background())
	if got.JobSlots != 1 || got.JobCapacity.LimitedBy != v1.JobCapacityLimitedByLogin {
		t.Fatalf("login cap heartbeat=%+v capacity=%+v", got, got.JobCapacity)
	}
}

func TestLoginCapFollowsTheClaudeLoginAtTheNextHeartbeat(t *testing.T) {
	d := capacityDaemon(t)
	d.jobLoginCapProbe = nil
	d.jobHostReader = fixedJobHost(64, 60, 16)
	configDir := t.TempDir()
	d.cfg.Provider = "claude"
	d.cfg.ProviderEnvironment = map[string]map[string]string{"claude": {"CLAUDE_CONFIG_DIR": configDir}}
	d.subscriptionConfigured = func(adapter string) bool { return adapter == "claude" }
	expires := strconv.FormatInt(time.Now().Add(time.Hour).UnixMilli(), 10)
	writeLogin := func(oauth string) {
		t.Helper()
		body := `{"claudeAiOauth":{"accessToken":"fake-a",` + oauth + `"expiresAt":` + expires + `,"scopes":["user:inference"]}}`
		if err := os.WriteFile(filepath.Join(configDir, ".credentials.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeLogin(`"refreshToken":"fake-r",`)
	if got := d.heartbeatPayload(context.Background()); got.JobSlots != 1 || got.JobCapacity.LimitedBy != v1.JobCapacityLimitedByLogin {
		t.Fatalf("refreshing login heartbeat=%+v capacity=%+v", got, got.JobCapacity)
	}
	writeLogin("")
	if got := d.heartbeatPayload(context.Background()); got.JobSlots != 16 || got.JobCapacity.LimitedBy != v1.JobCapacityLimitedByCPU {
		t.Fatalf("long-lived login heartbeat=%+v capacity=%+v", got, got.JobCapacity)
	}
	d.subscriptionConfigured = func(string) bool { return false }
	writeLogin(`"refreshToken":"fake-r",`)
	if got := d.heartbeatPayload(context.Background()); got.JobSlots != 16 {
		t.Fatalf("API-key heartbeat=%+v capacity=%+v", got, got.JobCapacity)
	}
	d.subscriptionConfigured = func(string) bool { return true }
	d.cfg.Provider = "codex"
	if got := d.heartbeatPayload(context.Background()); got.JobSlots != 1 || got.JobCapacity.LimitedBy != v1.JobCapacityLimitedByLogin {
		t.Fatalf("codex subscription heartbeat=%+v capacity=%+v", got, got.JobCapacity)
	}
}

func TestStartJobThatNoLongerFitsIsRefusedWithoutResidue(t *testing.T) {
	d := swapRaceDaemon(t, func(context.Context, any) error { return nil })
	d.jobLoginCapProbe = func() bool { return false }
	d.jobHostReader = fixedJobHost(8, 1.5, 4)
	addFakeActiveJob(t, d, "attempt-running", "job-running", 1)
	job := swapRaceJob(7)
	err := d.startJob(context.Background(), job)
	if commandRejectionReason(err) != v1.CommandAckReasonRunnerBusy {
		t.Fatalf("start = %v, want runner_busy", err)
	}
	if d.leases.Get(job.AttemptID) != nil || d.activeJobFor(job.AttemptID) != nil {
		t.Fatal("refused start left a lease or an active job")
	}
	persisted, err := d.journal.LoadLeases(context.Background())
	if err != nil || len(persisted) != 0 {
		t.Fatalf("refused start left journal leases %+v err=%v", persisted, err)
	}
	entries, err := os.ReadDir(filepath.Join(d.cfg.StateDir, "jobs"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("refused start left job directories %v", entries)
	}
}

func TestFirstJobOnAnIdleRunnerIsAlwaysAdmitted(t *testing.T) {
	d := swapRaceDaemon(t, func(context.Context, any) error { return nil })
	d.jobLoginCapProbe = func() bool { return false }
	d.jobHostReader = fixedJobHost(2, 0, 1)
	job := swapRaceJob(3)
	if err := d.startJob(context.Background(), job); err != nil {
		t.Fatalf("first job refused: %v", err)
	}
	waitForRetiredAttempt(t, d, job.AttemptID)
}

func TestTwoJobsRunAtOnceAndEndingOneLeavesTheOther(t *testing.T) {
	entered := make(chan string, 4)
	d := swapRaceDaemon(t, func(ctx context.Context, payload any) error {
		event, ok := payload.(map[string]any)
		if !ok || event["kind"] != "progress" || event["milestone"] != "provisioning" {
			return nil
		}
		entered <- event["attempt_id"].(string)
		<-ctx.Done()
		return ctx.Err()
	})
	d.jobLoginCapProbe = func() bool { return false }
	d.jobHostReader = fixedJobHost(8, 7, 4)
	first, second := swapRaceJob(1), swapRaceJob(2)
	for _, job := range []v1.JobSpec{first, second} {
		if err := d.startJob(context.Background(), job); err != nil {
			t.Fatalf("start %s: %v", job.AttemptID, err)
		}
		if got := <-entered; got != job.AttemptID {
			t.Fatalf("entered %s, want %s", got, job.AttemptID)
		}
	}
	runA, runB := d.activeJobFor(first.AttemptID), d.activeJobFor(second.AttemptID)
	if runA == nil || runB == nil || runA.workDir == runB.workDir {
		t.Fatal("both jobs must be active with their own work directories")
	}
	if d.leases.Get(first.AttemptID) == nil || d.leases.Get(second.AttemptID) == nil {
		t.Fatal("each job must hold its own lease")
	}
	recorded, err := d.journal.LeaseDirectories(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(recorded[first.AttemptID], runA.workDir) || !slices.Contains(recorded[second.AttemptID], runB.workDir) {
		t.Fatalf("recorded directories %v", recorded)
	}
	if got := d.heartbeatPayload(context.Background()); got.ActiveJobs != 2 || got.State != "busy" {
		t.Fatalf("heartbeat=%+v", got)
	}

	if err := d.cancelJob(context.Background(), first.AttemptID, "test"); err != nil {
		t.Fatal(err)
	}
	waitForRetiredAttempt(t, d, first.AttemptID)
	assertExists(t, false, runA.workDir)
	assertExists(t, true, runB.workDir)
	if d.activeJobFor(second.AttemptID) != runB || d.leases.Get(second.AttemptID) == nil {
		t.Fatal("ending job A touched job B")
	}
	persisted, err := d.journal.LoadLeases(context.Background())
	if err != nil || len(persisted) != 1 || persisted[0].AttemptID != second.AttemptID {
		t.Fatalf("journal leases after A ended %+v err=%v", persisted, err)
	}
	recorded, err = d.journal.LeaseDirectories(context.Background())
	if err != nil || !slices.Contains(recorded[second.AttemptID], runB.workDir) || len(recorded[first.AttemptID]) != 0 {
		t.Fatalf("recorded directories after A ended %v err=%v", recorded, err)
	}

	if err := d.cancelJob(context.Background(), second.AttemptID, "test"); err != nil {
		t.Fatal(err)
	}
	waitForRetiredAttempt(t, d, second.AttemptID)
}

func TestJobEndRemovesOnlyItsOwnContainers(t *testing.T) {
	idA, idATask, idB := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	removed := installDaemonFakeDocker(t, idA+"\tattempt-a\n"+idATask+"\tattempt-a-task-1\n"+idB+"\tattempt-b\n")
	d := capacityDaemon(t)
	d.cfg.Isolation = "docker"
	d.runnerID = "runner-1"
	runA, _ := addFakeActiveJob(t, d, "attempt-a", "job-a", 1)
	addFakeActiveJob(t, d, "attempt-b", "job-b", 1)
	outcome, _ := runA.cleanupCompletionIsolation(context.Background(), jobOutcome{State: v1.JobFinishedSucceeded}, nil)
	if outcome.State != v1.JobFinishedSucceeded {
		t.Fatalf("outcome=%+v", outcome)
	}
	if got := removedContainers(t, removed); got != idA+" "+idATask+"\n" {
		t.Fatalf("removed containers %q", got)
	}
}

func TestCancelRecoveredLeaseLeavesTheRunningAttemptAlone(t *testing.T) {
	idA, idB := strings.Repeat("a", 64), strings.Repeat("c", 64)
	removed := installDaemonFakeDocker(t, idA+"\ta1\n"+idB+"\tattempt-b\n")
	jr, _ := testJobRunner(t)
	d := jr.d
	d.cfg.Isolation = "docker"
	d.runnerID = "runner-1"
	stateDir := d.cfg.StateDir
	recoveredWork := filepath.Join(stateDir, "jobs", "job-recovered")
	recoveredHome := filepath.Join(stateDir, "job-homes", "home-recovered")
	runningWork := filepath.Join(stateDir, "jobs", "job-running")
	orphan := filepath.Join(stateDir, "jobs", "job-orphan")
	mkdirs(t, recoveredWork, recoveredHome, runningWork, orphan)
	ctx := context.Background()
	if err := d.journal.SaveLease(ctx, *d.leases.Get("a1")); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{recoveredWork, recoveredHome} {
		if err := d.journal.AddLeaseDirectory(ctx, "a1", dir); err != nil {
			t.Fatal(err)
		}
	}
	d.markLeaseRecovered("a1")
	addFakeActiveJob(t, d, "attempt-b", "job-b", 1)
	if err := d.journal.SaveLease(ctx, *d.leases.Get("attempt-b")); err != nil {
		t.Fatal(err)
	}
	if err := d.journal.AddLeaseDirectory(ctx, "attempt-b", runningWork); err != nil {
		t.Fatal(err)
	}

	if err := d.cancelJob(ctx, "a1", "test"); err != nil {
		t.Fatal(err)
	}
	assertExists(t, false, recoveredWork, recoveredHome)
	assertExists(t, true, runningWork, orphan)
	if d.leases.Get("a1") != nil || d.leaseRecovered("a1") || d.leases.Get("attempt-b") == nil {
		t.Fatal("recovered cancel released the wrong lease")
	}
	persisted, err := d.journal.LoadLeases(ctx)
	if err != nil || len(persisted) != 1 || persisted[0].AttemptID != "attempt-b" {
		t.Fatalf("journal leases %+v err=%v", persisted, err)
	}
	if got := removedContainers(t, removed); got != idA+"\n" {
		t.Fatalf("removed containers %q", got)
	}
	if err := d.cancelJob(ctx, "attempt-unknown", "test"); err == nil {
		t.Fatal("cancel for an unknown attempt was accepted while another job runs")
	}
}

func TestStartupRecoversEveryLeaseAndKeepsTheirDirectories(t *testing.T) {
	cfg := enrolledDirectConfig(t)
	stateDir := cfg.StateDir
	workA := filepath.Join(stateDir, "jobs", "job-aaaa")
	homeA := filepath.Join(stateDir, "job-homes", "home-aaaa")
	workB := filepath.Join(stateDir, "jobs", "job-bbbb")
	orphanWork := filepath.Join(stateDir, "jobs", "job-orphan")
	orphanHome := filepath.Join(stateDir, "job-homes", "home-orphan")
	mkdirs(t, workA, homeA, workB, orphanWork, orphanHome)
	j, err := journal.Open(filepath.Join(stateDir, "journal.db"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, l := range []lease.Lease{
		authoritativeTestLease("job-1", "attempt-1", 4, time.Now().Add(time.Hour)),
		authoritativeTestLease("job-2", "attempt-2", 5, time.Now().Add(time.Hour)),
	} {
		if err := j.SaveLease(ctx, l); err != nil {
			t.Fatal(err)
		}
	}
	for attempt, dirs := range map[string][]string{"attempt-1": {workA, homeA}, "attempt-2": {workB}} {
		for _, dir := range dirs {
			if err := j.AddLeaseDirectory(ctx, attempt, dir); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}

	d, err := New(cfg, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer closeConstructedDaemon(d)
	if d.leases.Count() != 2 || !slices.Equal(d.recoveredAttemptIDs(), []string{"attempt-1", "attempt-2"}) {
		t.Fatalf("recovered=%v leases=%d", d.recoveredAttemptIDs(), d.leases.Count())
	}
	assertExists(t, true, workA, homeA, workB)
	assertExists(t, false, orphanWork, orphanHome)
	events := &capturedEvents{}
	d.eventSink = events.sink
	d.OnConnected(ctx)
	var attempts []string
	for _, event := range events.byKind("lease_reconciliation_required") {
		attempts = append(attempts, event["attempt_id"].(string))
	}
	slices.Sort(attempts)
	if !slices.Equal(attempts, []string{"attempt-1", "attempt-2"}) {
		t.Fatalf("reconciliation events for %v", attempts)
	}
	if got := d.heartbeatPayload(ctx); got.State != "reconciliation_required" {
		t.Fatalf("heartbeat=%+v", got)
	}
}

func TestStartupSkipsTheJobSweepWhenARecoveredLeaseHasNoRecordedDirectories(t *testing.T) {
	cfg := enrolledDirectConfig(t)
	orphan := filepath.Join(cfg.StateDir, "jobs", "job-unknown-owner")
	mkdirs(t, orphan)
	j, err := journal.Open(filepath.Join(cfg.StateDir, "journal.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := j.SaveLease(context.Background(), authoritativeTestLease("job-1", "attempt-1", 4, time.Now().Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	d, err := New(cfg, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer closeConstructedDaemon(d)
	assertExists(t, true, orphan)
}

func TestCommandsReachOnlyTheNamedAttempt(t *testing.T) {
	d := capacityDaemon(t)
	secureUpdateTestState(t, d)
	runA, processA := addFakeActiveJob(t, d, "attempt-a", "job-a", 3)
	runB, processB := addFakeActiveJob(t, d, "attempt-b", "job-b", 4)
	runB.decisions["q-1"] = make(chan v1.CommandPayload, 1)
	runA.decisions["q-1"] = make(chan v1.CommandPayload, 1)
	ctx := context.Background()

	decision := v1.CommandPayload{
		Command: v1.CmdDecisionResponse, JobID: "job-b", AttemptID: "attempt-b",
		FencingToken: 4, QuestionID: "q-1", Decision: "postgres", DecidedBy: "reviewer-1",
	}
	if err := d.executeCommand(ctx, v1.Envelope{}, decision); err != nil {
		t.Fatal(err)
	}
	if len(runB.decisions["q-1"]) != 1 || len(runA.decisions["q-1"]) != 0 {
		t.Fatal("decision was not delivered to the named attempt only")
	}
	unknown := decision
	unknown.AttemptID, unknown.JobID = "attempt-c", "job-c"
	if err := d.executeCommand(ctx, v1.Envelope{}, unknown); err == nil {
		t.Fatal("decision for an unknown attempt was accepted")
	}

	if err := d.executeCommand(ctx, v1.Envelope{}, v1.CommandPayload{Command: v1.CmdCancelJob, Reason: "test"}); err == nil {
		t.Fatal("cancel_job without an attempt was accepted")
	}
	if err := d.executeCommand(ctx, v1.Envelope{}, v1.CommandPayload{Command: v1.CmdCancelJob, AttemptID: "attempt-a", Reason: "test"}); err != nil {
		t.Fatal(err)
	}
	if runA.ctx.Err() == nil || processA.kills() != 1 || runB.ctx.Err() != nil || processB.kills() != 0 {
		t.Fatal("cancel_job reached the wrong attempt")
	}

	if err := d.executeCommand(ctx, v1.Envelope{}, v1.CommandPayload{Command: v1.CmdEmergencyStop}); err != nil {
		t.Fatal(err)
	}
	if runB.ctx.Err() == nil || processB.kills() != 1 || !d.Paused() {
		t.Fatal("emergency stop did not cancel every job")
	}
}

func TestJobControlReachesOnlyTheNamedAttempt(t *testing.T) {
	jr, _, process := prepareControlJob(t)
	_, other := addFakeActiveJob(t, jr.d, "attempt-other", "job-other", 9)
	command := controlCommandForJob(jr.job, v1.JobControlCancel, time.Now().UTC())
	if err := jr.d.executeCommand(context.Background(), commandEnvelope("control-a", command), command); err != nil {
		t.Fatal(err)
	}
	if process.kills() != 1 || other.kills() != 0 {
		t.Fatalf("kills: named=%d other=%d", process.kills(), other.kills())
	}
	unknown := jr.job
	unknown.AttemptID = "attempt-unknown"
	command = controlCommandForJob(unknown, v1.JobControlCancel, time.Now().UTC())
	command.ControlID = "control-2"
	operation := command.JobControlOperation()
	command.CommandDigest = v1.JobControlCommandDigest(operation)
	err := jr.d.executeCommand(context.Background(), commandEnvelope("control-unknown", command), command)
	if commandRejectionReason(err) != v1.CommandAckReasonLeaseRejected || other.kills() != 0 {
		t.Fatalf("unknown attempt control = %v", err)
	}
}

func TestUpdateDrainWaitsForEveryJob(t *testing.T) {
	jr, _ := testJobRunner(t)
	d := jr.d
	d.jobLoginCapProbe = func() bool { return false }
	secureUpdateTestState(t, d)
	fake := &fakeUpdateIPC{prepareOK: true, activateOK: true}
	d.updateIPC = fake
	runA, _ := addFakeActiveJob(t, d, "attempt-a", "job-a", 1)
	runB, _ := addFakeActiveJob(t, d, "attempt-b", "job-b", 1)
	if err := d.beginUpdateDrain("command-1", updateCommand("update-1"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := d.markUpdateAckAttempted("update-1"); err != nil {
		t.Fatal(err)
	}
	for _, retire := range []*jobRunner{runA, runB} {
		if err := d.processPendingUpdate(context.Background()); err != nil {
			t.Fatal(err)
		}
		if len(fake.requests) != 0 {
			t.Fatal("updater contacted while a job was active")
		}
		if got := d.heartbeatPayload(context.Background()); got.State != "draining_for_update" {
			t.Fatalf("heartbeat=%+v", got)
		}
		d.jobMu.Lock()
		d.removeActiveJobLocked(retire)
		d.jobMu.Unlock()
	}
	if err := d.processPendingUpdate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 3 {
		t.Fatalf("requests=%+v", fake.requests)
	}
}

func TestAgentConfigScanRunsBesideAJobWhenASlotIsFree(t *testing.T) {
	d := scanDaemon(t)
	d.jobLoginCapProbe = func() bool { return false }
	d.jobHostReader = fixedJobHost(8, 7, 4)
	addFakeActiveJob(t, d, "attempt-running", "job-running", 1)
	_, finish, err := d.beginAgentConfigScan(context.Background(), *validScanCommand().AgentConfigScan)
	if err != nil {
		t.Fatalf("scan refused beside one job on a three-slot host: %v", err)
	}
	if got := d.heartbeatPayload(context.Background()); got.ActiveJobs != 1 || got.JobSlots != 2 {
		t.Fatalf("heartbeat with a running scan=%+v", got)
	}
	finish()
}

func TestCheckContainersGetTheJobMemoryReservation(t *testing.T) {
	jr, _ := testJobRunner(t)
	jr.d.cfg.JobMemoryMB, jr.d.cfg.JobCPUs, jr.d.cfg.JobPIDs = 4096, 2, 512
	policy := jr.commandPolicy("/w", "/w", "/h", "a1-task-x", false)
	if policy.MemoryMB != 4096 || policy.MemoryReservationMB != 2048 || policy.CPUs != 2 || policy.PIDs != 512 {
		t.Fatalf("default policy=%+v", policy)
	}
	jr.d.cfg.JobMemoryReservationMB = 3072
	if got := jr.commandPolicy("/w", "/w", "/h", "a1-task-x", false).MemoryReservationMB; got != 3072 || jr.d.jobMemoryReservationMB() != 3072 {
		t.Fatalf("configured reservation=%d", got)
	}
}

func TestJobResourcePeakIsLoggedAtJobEnd(t *testing.T) {
	cases := []struct {
		name    string
		samples []hostcapacity.ProcessResources
		peak    int64
		source  string
		cpu     int64
	}{
		{"sampled", []hostcapacity.ProcessResources{
			{MemoryCurrentBytes: 300 << 20, CPUUsageMicros: 4000},
			{MemoryCurrentBytes: 100 << 20, CPUUsageMicros: 5000},
		}, 300 << 20, "sampled", 5000},
		{"kernel", []hostcapacity.ProcessResources{
			{MemoryCurrentBytes: 100 << 20, MemoryPeakBytes: 900 << 20, PeakFromKernel: true, CPUUsageMicros: 7},
		}, 900 << 20, "memory.peak", 7},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			jr, _ := testJobRunner(t)
			jr.resources = &jobResources{}
			var logs bytes.Buffer
			jr.d.logger = slog.New(slog.NewTextHandler(&logs, nil))
			jr.d.cfg.Provider = "codex"
			next := 0
			jr.d.jobResourceReader = func(_ context.Context, attemptID string) (hostcapacity.ProcessResources, error) {
				if attemptID != jr.job.AttemptID {
					t.Errorf("sampled attempt %s", attemptID)
				}
				sample := tc.samples[min(next, len(tc.samples)-1)]
				next++
				return sample, nil
			}
			for range len(tc.samples) - 1 {
				jr.sampleJobResourcesOnce(context.Background())
			}
			jr.cleanupCompletionIsolation(context.Background(), jobOutcome{State: v1.JobFinishedSucceeded}, nil)
			line := logs.String()
			for _, want := range []string{
				"msg=job_resource_peak", "attempt_id=" + jr.job.AttemptID, "provider=codex", "job_kind=build",
				"memory_peak_bytes=" + strconv.FormatInt(tc.peak, 10), "memory_peak_source=" + tc.source,
				"cpu_usage_usec=" + strconv.FormatInt(tc.cpu, 10),
			} {
				if !strings.Contains(line, want) {
					t.Fatalf("log %q lacks %q", line, want)
				}
			}
			if strings.Contains(line, jr.d.cfg.StateDir) {
				t.Fatalf("resource log leaked a path: %q", line)
			}
		})
	}
}
