package daemon

import (
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
)

func previewReserveDaemon(t *testing.T) *Daemon {
	t.Helper()
	jr, _ := testJobRunner(t)
	d := jr.d
	d.previewHostController = &fakePreviewHostController{}
	d.cfg.PreviewHosting.MemoryBudgetMB = 30 * 1024
	d.jobLoginCapProbe = func() bool { return false }
	d.jobHostReader = fixedJobHost(61, 35, 16)
	return d
}

func insertReservePreview(t *testing.T, d *Daemon, previewID, keySuffix string, state journal.PreviewHostState, run journal.PreviewHostRunState, memoryMB int) journal.PreviewHost {
	t.Helper()
	deploy := *previewDeployCommandFor(previewID, keySuffix).PreviewDeploy
	var stored journal.PreviewHost
	insertHostedPreviewHost(t, d, deploy, func(host *journal.PreviewHost) {
		host.State = state
		host.RunState = run
		host.MemoryMB = memoryMB
		stored = *host
	})
	return stored
}

func jobCapacityNow(t *testing.T, d *Daemon) (int64, int, v1.JobCapacityLimitedBy) {
	t.Helper()
	d.jobMu.Lock()
	defer d.jobMu.Unlock()
	policy := d.jobAdmissionPolicy()
	capacity, _ := d.jobCapacityForPolicyLocked(policy)
	return policy.PreviewReserveBytes, capacity.Slots, capacity.Wire.LimitedBy
}

func TestJobAdmissionReservesNoPreviewMemoryWhileNoPreviewRuns(t *testing.T) {
	d := previewReserveDaemon(t)
	reserve, slots, limitedBy := jobCapacityNow(t, d)
	if reserve != 0 {
		t.Fatalf("reserve with no preview = %d, want 0", reserve)
	}
	if slots < 3 || limitedBy != v1.JobCapacityLimitedByMemory {
		t.Fatalf("slots=%d limitedBy=%s, want at least 3 limited by memory", slots, limitedBy)
	}
}

func TestJobAdmissionReservesTheMemoryOfRunningDeployingAndStartingPreviews(t *testing.T) {
	d := previewReserveDaemon(t)
	insertReservePreview(t, d, "preview-running", "a", journal.PreviewHostDeployed, journal.PreviewHostRunning, 2048)
	stopped := insertReservePreview(t, d, "preview-stopped", "b", journal.PreviewHostDeployed, journal.PreviewHostStopped, 4096)
	insertReservePreview(t, d, "preview-deploying", "c", journal.PreviewHostDeploying, journal.PreviewHostRunning, 1024)
	insertReservePreview(t, d, "preview-destroyed", "d", journal.PreviewHostDestroyed, journal.PreviewHostRunning, 8192)

	if reserve, _, _ := jobCapacityNow(t, d); reserve != int64(2048+1024)<<20 {
		t.Fatalf("reserve = %d MiB, want running and deploying only (3072 MiB)", reserve>>20)
	}

	d.previewHostMu.Lock()
	start := d.registerPreviewHostStartLocked(stopped.IdempotencyKey, func() {})
	d.previewHostMu.Unlock()
	if reserve, _, _ := jobCapacityNow(t, d); reserve != int64(2048+1024+4096)<<20 {
		t.Fatalf("reserve while the stopped preview starts = %d MiB, want 7168 MiB", reserve>>20)
	}

	d.previewHostMu.Lock()
	d.releasePreviewHostStartLocked(stopped.IdempotencyKey, start)
	d.previewHostMu.Unlock()
	if reserve, _, _ := jobCapacityNow(t, d); reserve != int64(2048+1024)<<20 {
		t.Fatalf("reserve after the start settled = %d MiB, want 3072 MiB", reserve>>20)
	}
}

func TestJobAdmissionReservesNoPreviewMemoryWhenPreviewHostingIsOff(t *testing.T) {
	d := previewReserveDaemon(t)
	insertReservePreview(t, d, "preview-running", "a", journal.PreviewHostDeployed, journal.PreviewHostRunning, 2048)
	d.previewHostController = nil
	if reserve, _, _ := jobCapacityNow(t, d); reserve != 0 {
		t.Fatalf("reserve with preview hosting off = %d", reserve)
	}
}
