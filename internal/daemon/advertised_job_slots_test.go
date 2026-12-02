package daemon

import (
	"context"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/config"
)

func advertisedSlotsDaemon(t *testing.T, advertised int) *Daemon {
	t.Helper()
	d := swapRaceDaemon(t, func(context.Context, any) error { return nil })
	d.jobLoginCapProbe = func() bool { return false }
	d.jobHostReader = fixedJobHost(64, 60, 16)
	payload := d.heartbeatPayload(context.Background())
	if payload.JobSlots < advertised {
		t.Fatalf("heartbeat advertised %d slots, test needs %d", payload.JobSlots, advertised)
	}
	payload.JobSlots = advertised
	d.recordAdvertisedJobSlots(payload)
	return d
}

func TestStartJobBelowTheAdvertisedSlotsIsAdmittedWhenMemoryFell(t *testing.T) {
	d := advertisedSlotsDaemon(t, 3)
	addFakeActiveJob(t, d, "attempt-running", "job-running", 1)
	d.jobHostReader = fixedJobHost(8, 1.5, 4)
	d.jobMu.Lock()
	live := d.admitsJobLocked()
	d.jobMu.Unlock()
	if live {
		t.Fatal("test host still has room by live memory")
	}
	job := swapRaceJob(11)
	if err := d.startJob(context.Background(), job); err != nil {
		t.Fatalf("start below the advertised slots = %v, want admitted", err)
	}
	waitForRetiredAttempt(t, d, job.AttemptID)
}

func TestStartJobAtTheAdvertisedSlotsFallsBackToLiveAdmission(t *testing.T) {
	d := advertisedSlotsDaemon(t, 2)
	addFakeActiveJob(t, d, "attempt-a", "job-a", 1)
	addFakeActiveJob(t, d, "attempt-b", "job-b", 2)
	d.jobHostReader = fixedJobHost(8, 1.5, 4)
	job := swapRaceJob(12)
	if err := d.startJob(context.Background(), job); commandRejectionReason(err) != v1.CommandAckReasonRunnerBusy {
		t.Fatalf("start at the advertised slots = %v, want runner_busy", err)
	}
	if d.leases.Get(job.AttemptID) != nil || d.activeJobFor(job.AttemptID) != nil {
		t.Fatal("refused start left a lease or an active job")
	}
}

func TestStartJobWhileDrainingIsRefusedWhateverWasAdvertised(t *testing.T) {
	d := advertisedSlotsDaemon(t, 16)
	d.updateDrain = &pendingUpdate{}
	job := swapRaceJob(13)
	if err := d.startJob(context.Background(), job); commandRejectionReason(err) != v1.CommandAckReasonRunnerDraining {
		t.Fatalf("start while draining = %v, want runner_draining", err)
	}
	if d.leases.Get(job.AttemptID) != nil || d.activeJobFor(job.AttemptID) != nil {
		t.Fatal("refused start left a lease or an active job")
	}
}

func TestStartJobBeforeAnyHeartbeatUsesLiveAdmission(t *testing.T) {
	d := swapRaceDaemon(t, func(context.Context, any) error { return nil })
	d.jobLoginCapProbe = func() bool { return false }
	d.jobHostReader = fixedJobHost(8, 1.5, 4)
	addFakeActiveJob(t, d, "attempt-running", "job-running", 1)
	job := swapRaceJob(14)
	if err := d.startJob(context.Background(), job); commandRejectionReason(err) != v1.CommandAckReasonRunnerBusy {
		t.Fatalf("start before any heartbeat = %v, want runner_busy", err)
	}
}

func TestFirstJobBeforeAnyHeartbeatIsStillAdmitted(t *testing.T) {
	d := swapRaceDaemon(t, func(context.Context, any) error { return nil })
	d.jobLoginCapProbe = func() bool { return false }
	d.jobHostReader = fixedJobHost(2, 0, 1)
	job := swapRaceJob(15)
	if err := d.startJob(context.Background(), job); err != nil {
		t.Fatalf("first job refused: %v", err)
	}
	waitForRetiredAttempt(t, d, job.AttemptID)
}

func TestHardLimitsWinOverTheAdvertisedSlots(t *testing.T) {
	cases := map[string]func(*Daemon){
		"max_jobs": func(d *Daemon) {
			limit := config.MaxJobs(1)
			d.cfg.MaxJobs = &limit
		},
		"login": func(d *Daemon) { d.jobLoginCapProbe = func() bool { return true } },
	}
	for name, lower := range cases {
		t.Run(name, func(t *testing.T) {
			d := advertisedSlotsDaemon(t, 16)
			addFakeActiveJob(t, d, "attempt-running", "job-running", 1)
			lower(d)
			job := swapRaceJob(16)
			if err := d.startJob(context.Background(), job); commandRejectionReason(err) != v1.CommandAckReasonRunnerBusy {
				t.Fatalf("start above the %s limit = %v, want runner_busy", name, err)
			}
			if d.leases.Get(job.AttemptID) != nil || d.activeJobFor(job.AttemptID) != nil {
				t.Fatal("refused start left a lease or an active job")
			}
		})
	}
}

func TestOwnerCapBelowTheAdvertisedSlotsStillAdmitsUpToTheCap(t *testing.T) {
	d := advertisedSlotsDaemon(t, 16)
	addFakeActiveJob(t, d, "attempt-running", "job-running", 1)
	limit := config.MaxJobs(2)
	d.cfg.MaxJobs = &limit
	d.jobHostReader = fixedJobHost(8, 1.5, 4)
	job := swapRaceJob(17)
	if err := d.startJob(context.Background(), job); err != nil {
		t.Fatalf("start under max_jobs and the advertised slots = %v, want admitted", err)
	}
	waitForRetiredAttempt(t, d, job.AttemptID)
}

func TestControlClientRecordsTheSlotsOfEachSentHeartbeat(t *testing.T) {
	d := swapRaceDaemon(t, func(context.Context, any) error { return nil })
	d.jobLoginCapProbe = func() bool { return false }
	d.jobHostReader = fixedJobHost(64, 60, 16)
	client := d.newControlClient(nil)
	if client.ReplayUnacked == nil || client.HeartbeatPayload == nil || client.HeartbeatSent == nil {
		t.Fatal("control client is missing a daemon hook")
	}
	payload := client.HeartbeatPayload(context.Background())
	if payload.JobSlots < 3 {
		t.Fatalf("heartbeat advertised %d slots, test needs 3", payload.JobSlots)
	}
	payload.JobSlots = 3
	client.HeartbeatSent(payload)
	addFakeActiveJob(t, d, "attempt-running", "job-running", 1)
	d.jobHostReader = fixedJobHost(8, 1.5, 4)
	d.jobMu.Lock()
	live := d.admitsJobLocked()
	d.jobMu.Unlock()
	if live {
		t.Fatal("test host still has room by live memory")
	}
	job := swapRaceJob(19)
	if err := d.startJob(context.Background(), job); err != nil {
		t.Fatalf("start below the slots of the sent heartbeat = %v, want admitted", err)
	}
	waitForRetiredAttempt(t, d, job.AttemptID)
}

func TestAdvertisedSlotsFollowTheLastSentHeartbeat(t *testing.T) {
	d := advertisedSlotsDaemon(t, 3)
	d.recordAdvertisedJobSlots(v1.HeartbeatPayload{State: "busy", ActiveJobs: 1, JobSlots: 1})
	addFakeActiveJob(t, d, "attempt-running", "job-running", 1)
	d.jobHostReader = fixedJobHost(8, 1.5, 4)
	job := swapRaceJob(18)
	if err := d.startJob(context.Background(), job); commandRejectionReason(err) != v1.CommandAckReasonRunnerBusy {
		t.Fatalf("start after a heartbeat that advertised one slot = %v, want runner_busy", err)
	}
}
