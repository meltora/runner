package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/isolation"
	"github.com/example/app-runner/internal/lease"
	"github.com/example/app-runner/internal/supervisor"
)

type blockingJobProcess struct {
	exit chan error
	once sync.Once
}

func newBlockingJobProcess() *blockingJobProcess {
	return &blockingJobProcess{exit: make(chan error, 1)}
}

func (p *blockingJobProcess) end(err error) {
	p.once.Do(func() { p.exit <- err })
}

func (*blockingJobProcess) PID() int           { return 4545 }
func (p *blockingJobProcess) Wait() error      { return <-p.exit }
func (p *blockingJobProcess) Interrupt() error { p.end(errors.New("interrupted")); return nil }
func (p *blockingJobProcess) Kill() error      { p.end(errors.New("killed")); return nil }

type twoJobSupervisor struct {
	runnerID  string
	attempts  []string
	ready     chan string
	mu        sync.Mutex
	processes map[string]*blockingJobProcess
}

func (*twoJobSupervisor) Name() string    { return "two-job-test" }
func (*twoJobSupervisor) Available() bool { return true }

func (s *twoJobSupervisor) Start(_ context.Context, spec supervisor.Spec) (supervisor.Process, error) {
	args := strings.Join(spec.Args, " ")
	for _, attempt := range s.attempts {
		if !strings.Contains(args, isolation.ContainerName(s.runnerID, attempt)) {
			continue
		}
		process := newBlockingJobProcess()
		s.mu.Lock()
		s.processes[attempt] = process
		s.mu.Unlock()
		s.ready <- attempt
		return process, nil
	}
	return nil, fmt.Errorf("process start for an unknown attempt: %v", spec.Args)
}

func (s *twoJobSupervisor) process(attempt string) *blockingJobProcess {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.processes[attempt]
}

func installTwoJobDocker(t *testing.T, listing string) string {
	t.Helper()
	dir := t.TempDir()
	removed := filepath.Join(dir, "removed")
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = ps ]; then printf '" + strings.ReplaceAll(listing, "\t", `\t`) + "'; exit 0; fi\n" +
		"if [ \"$1\" = rm ]; then shift 2; echo \"$@\" >> '" + removed + "'; exit 0; fi\n" +
		"exit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return removed
}

func secondOwnershipJob(t *testing.T, first *jobRunner, jobID, attemptID string, fencing uint64) *jobRunner {
	t.Helper()
	job := first.job
	job.JobID, job.AttemptID, job.LeaseID, job.FencingToken = jobID, attemptID, "lease-"+attemptID, fencing
	job.Repositories = slices.Clone(first.job.Repositories)
	if err := first.d.leases.Acquire(lease.Lease{
		LeaseID: job.LeaseID, JobID: job.JobID, AttemptID: job.AttemptID, FencingToken: job.FencingToken,
		Kind: job.Kind, ManifestID: job.ManifestID, ManifestDigest: job.ManifestDigest, WorkflowRevision: job.WorkflowRevision,
		AcquiredAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	jr := &jobRunner{
		d: first.d, job: job, jobToken: "second-job-token", workDir: t.TempDir(), logger: slog.Default(),
		decisions:       map[string]chan v1.CommandPayload{},
		seenIdempotency: map[string]*toolCallMemo{},
	}
	jr.ctx, jr.cancel = context.WithCancel(context.Background())
	t.Cleanup(jr.cancel)
	return jr
}

func registerRunningJob(t *testing.T, jr *jobRunner) {
	t.Helper()
	ctx := context.Background()
	current := jr.d.leases.Get(jr.job.AttemptID)
	if current == nil {
		t.Fatalf("attempt %s holds no lease", jr.job.AttemptID)
	}
	if err := jr.d.journal.SaveLease(ctx, *current); err != nil {
		t.Fatal(err)
	}
	if err := jr.d.journal.AddLeaseDirectory(ctx, jr.job.AttemptID, jr.workDir); err != nil {
		t.Fatal(err)
	}
	jr.d.jobMu.Lock()
	jr.d.addActiveJobLocked(jr)
	jr.d.jobMu.Unlock()
}

func finishedEventFor(t *testing.T, events *capturedEvents, attemptID string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		for _, event := range events.byKind("job_finished") {
			if event["attempt_id"] == attemptID {
				return event
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("attempt %s sent no job_finished event", attemptID)
	return nil
}

func waitForInactiveAttempt(t *testing.T, d *Daemon, attemptID string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if d.activeJobFor(attemptID) == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("attempt %s stayed active", attemptID)
}

func recordedDirectories(t *testing.T, d *Daemon, attemptID string) []string {
	t.Helper()
	recorded, err := d.journal.LeaseDirectories(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return recorded[attemptID]
}

func directoryUnder(t *testing.T, dirs []string, root string) string {
	t.Helper()
	for _, dir := range dirs {
		if strings.HasPrefix(dir, root+string(os.PathSeparator)) {
			return dir
		}
	}
	t.Fatalf("no recorded directory under %s in %v", root, dirs)
	return ""
}

func persistedAttempts(t *testing.T, d *Daemon) []string {
	t.Helper()
	leases, err := d.journal.LoadLeases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var attempts []string
	for _, l := range leases {
		attempts = append(attempts, l.AttemptID)
	}
	return attempts
}

func TestTwoJobsAtProcessStartKeepTheSurvivorWhenTheOtherEnds(t *testing.T) {
	idA, idATask, idB := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	for name, test := range map[string]struct {
		end         func(t *testing.T, d *Daemon, sup *twoJobSupervisor)
		state, code string
	}{
		"failure": {
			end: func(_ *testing.T, _ *Daemon, sup *twoJobSupervisor) {
				sup.process("a1").end(errors.New("exit status 3"))
			},
			state: string(v1.JobFinishedFailed), code: string(v1.JobFailureAgentExit),
		},
		"timeout": {
			end: func(t *testing.T, d *Daemon, _ *twoJobSupervisor) {
				if !d.leases.Renew("a1", -time.Minute) {
					t.Fatal("job A lease vanished before its timeout")
				}
			},
			state: string(v1.JobFinishedQuarantined), code: string(v1.JobFailureLeaseLost),
		},
		"cancel": {
			end: func(t *testing.T, d *Daemon, _ *twoJobSupervisor) {
				if err := d.cancelJob(context.Background(), "a1", "test"); err != nil {
					t.Fatal(err)
				}
			},
			state: string(v1.JobFinishedCancelled), code: string(v1.JobFailureCancelled),
		},
	} {
		t.Run(name, func(t *testing.T) {
			run := newOwnershipRun(t, testIdentityMapping)
			removed := installTwoJobDocker(t, idA+"\ta1\n"+idATask+"\ta1-task-1\n"+idB+"\tb1\n")
			first := run.jr
			d := first.d
			d.leaseMonitorInterval = 10 * time.Millisecond
			second := secondOwnershipJob(t, first, "j2", "b1", 8)
			sup := &twoJobSupervisor{runnerID: d.runnerID, attempts: []string{"a1", "b1"}, ready: make(chan string, 2), processes: map[string]*blockingJobProcess{}}
			d.supervisor = sup
			registerRunningJob(t, first)
			registerRunningJob(t, second)
			claimTestPlanPublication(t, second, publishPlanTool, "plan-event-b1", true)
			d.goJob(first.run)
			d.goJob(second.run)
			t.Cleanup(func() {
				for _, attempt := range sup.attempts {
					if process := sup.process(attempt); process != nil {
						process.end(errors.New("test cleanup"))
					}
				}
				d.jobGoroutines.Wait()
			})
			for range 2 {
				select {
				case <-sup.ready:
				case <-time.After(60 * time.Second):
					t.Fatal("both jobs did not reach process start")
				}
			}

			dirsA, dirsB := recordedDirectories(t, d, "a1"), recordedDirectories(t, d, "b1")
			homesRoot, socketsRoot := filepath.Join(d.cfg.StateDir, "job-homes"), filepath.Join(d.cfg.StateDir, "sockets")
			homeA, socketA := directoryUnder(t, dirsA, homesRoot), directoryUnder(t, dirsA, socketsRoot)
			homeB, socketB := directoryUnder(t, dirsB, homesRoot), directoryUnder(t, dirsB, socketsRoot)
			if homeA == homeB || socketA == socketB {
				t.Fatalf("jobs share a home or socket: homes %s %s sockets %s %s", homeA, homeB, socketA, socketB)
			}
			assertExists(t, true, homeA, socketA, homeB, socketB, second.workDir)

			test.end(t, d, sup)
			if finished := finishedEventFor(t, run.events, "a1"); finished["state"] != test.state || str(finished, "failure_code") != test.code {
				t.Fatalf("job A finished %v, want %s/%s", finished, test.state, test.code)
			}
			waitForInactiveAttempt(t, d, "a1")

			assertExists(t, true, homeB, socketB, second.workDir)
			if got := removedContainers(t, removed); got != idA+" "+idATask+"\n" {
				t.Fatalf("ending job A removed containers %q", got)
			}
			if d.activeJobFor("b1") != second {
				t.Fatal("job B is no longer the active runner for its attempt")
			}
			if err := d.leases.Validate("b1", second.job.FencingToken); err != nil {
				t.Fatalf("job B lease after A ended: %v", err)
			}
			if !slices.Contains(persistedAttempts(t, d), "b1") {
				t.Fatalf("job B journal lease row is gone: %v", persistedAttempts(t, d))
			}
			if got := recordedDirectories(t, d, "b1"); !slices.Equal(got, dirsB) {
				t.Fatalf("job B recorded directories changed from %v to %v", dirsB, got)
			}
			if len(run.events.byKind("job_finished")) != 1 {
				t.Fatal("ending job A finished job B")
			}

			sup.process("b1").end(nil)
			if finished := finishedEventFor(t, run.events, "b1"); finished["state"] != string(v1.JobFinishedSucceeded) {
				t.Fatalf("job B finished %v, want succeeded", finished)
			}
			waitForInactiveAttempt(t, d, "b1")
			d.jobGoroutines.Wait()
			if got := removedContainers(t, removed); got != idA+" "+idATask+"\n"+idB+"\n" {
				t.Fatalf("containers removed after both jobs %q", got)
			}
			if slices.Contains(persistedAttempts(t, d), "b1") || d.leases.Get("b1") != nil {
				t.Fatal("job B kept its lease after finishing")
			}
			assertExists(t, false, homeB, socketB)
		})
	}
}
