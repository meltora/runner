package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/updateipc"
)

const testEnabledUpdaterConfig = `enabled: true
manifest_url: https://updates.meltora.dev/updates/production/manifest.json
channel: production
trust_file: /etc/meltora-runner/update-trust.json
allowed_origins:
  - https://updates.meltora.dev
expected_runner_user: meltora-runner
prepare_timeout: 2m
preflight_timeout: 1m
health_timeout: 2m
service_timeout: 1m
max_archive_bytes: 536870912
max_file_bytes: 268435456
retain_versions: 3
`

func useTestUpdaterConfig(t *testing.T, d *Daemon, contents string, mode os.FileMode) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "updater.yaml")
	if contents != "" {
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	d.updaterConfig = updaterConfigSource{path: path, buildChannel: "production"}
}

func assertUpdateRejectedWithoutSideEffects(t *testing.T, contents string, mode os.FileMode, want v1.CommandAckReasonCode) {
	t.Helper()
	jr, events := testJobRunner(t)
	d := jr.d
	secureUpdateTestState(t, d)
	useTestUpdaterConfig(t, d, contents, mode)
	d.runnerID = "runner-1"
	fake := &fakeUpdateIPC{prepareOK: true, activateOK: true}
	d.updateIPC = fake
	envelope := commandEnvelope("command-gated-update", updateCommand("update-gated"))
	if err := d.OnCommand(context.Background(), envelope); err != nil {
		t.Fatal(err)
	}
	receipt := commandReceipt(t, d, envelope)
	if receipt.State != journal.CommandRejected || receipt.AckStatus != string(v1.CommandAckRejected) || receipt.AckReasonCode != want {
		t.Fatalf("receipt=%+v, want rejected %s", receipt, want)
	}
	d.jobMu.Lock()
	pending := d.updateDrain
	d.jobMu.Unlock()
	if pending != nil {
		t.Fatalf("rejected update started a drain: %+v", pending)
	}
	if _, err := os.Stat(filepath.Join(d.cfg.StateDir, pendingUpdateFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rejected update wrote %s: %v", pendingUpdateFile, err)
	}
	if err := d.processPendingUpdate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 0 {
		t.Fatalf("rejected update contacted the updater: %+v", fake.requests)
	}
	if phases := events.byKind("runner_update"); len(phases) != 0 {
		t.Fatalf("rejected update emitted runner_update events: %v", phases)
	}
	if d.Paused() {
		t.Fatal("rejected update paused the runner")
	}
	start := commandEnvelope("command-next-start", v1.CommandPayload{Command: v1.CmdStartJob, Job: ptrJob(validJobForUpdateTest())})
	if err := d.OnCommand(context.Background(), start); err != nil {
		t.Fatal(err)
	}
	next := commandReceipt(t, d, start)
	if next.AckReasonCode == v1.CommandAckReasonRunnerDraining || next.AckReasonCode == v1.CommandAckReasonRunnerPaused {
		t.Fatalf("next start_job was blocked by the rejected update: %+v", next)
	}
	if err := d.startJob(context.Background(), validJobForUpdateTest()); commandRejectionReason(err) == v1.CommandAckReasonRunnerDraining {
		t.Fatalf("scheduling remained gated by the rejected update: %v", err)
	}
}

func ptrJob(job v1.JobSpec) *v1.JobSpec {
	return &job
}

func TestUpdateRejectedAsUpdaterNotInstalledWhenConfigIsMissingOrUnreadable(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		assertUpdateRejectedWithoutSideEffects(t, "", 0, v1.CommandAckReasonUpdaterNotInstalled)
	})
	t.Run("unreadable", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads files regardless of mode")
		}
		assertUpdateRejectedWithoutSideEffects(t, testEnabledUpdaterConfig, 0o000, v1.CommandAckReasonUpdaterNotInstalled)
	})
	t.Run("world readable", func(t *testing.T) {
		assertUpdateRejectedWithoutSideEffects(t, testEnabledUpdaterConfig, 0o644, v1.CommandAckReasonUpdaterNotInstalled)
	})
}

func TestUpdateRejectedAsAutoUpdateDisabledWhenUpdaterIsOff(t *testing.T) {
	disabled := strings.Replace(testEnabledUpdaterConfig, "enabled: true", "enabled: false", 1)
	assertUpdateRejectedWithoutSideEffects(t, disabled, 0o640, v1.CommandAckReasonAutoUpdateDisabled)
}

func TestUpdateRejectedAsUpdaterConfigInvalid(t *testing.T) {
	for name, contents := range map[string]string{
		"malformed yaml":   "enabled: [true\n",
		"unknown field":    testEnabledUpdaterConfig + "install_anything: true\n",
		"channel mismatch": strings.ReplaceAll(testEnabledUpdaterConfig, "production", "staging"),
		"missing manifest": strings.Replace(testEnabledUpdaterConfig, "manifest_url: https://updates.meltora.dev/updates/production/manifest.json\n", "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			assertUpdateRejectedWithoutSideEffects(t, contents, 0o600, v1.CommandAckReasonUpdaterConfigInvalid)
		})
	}
}

func TestUpdateFromSourceBuildIsRejectedAsUpdaterConfigInvalid(t *testing.T) {
	jr, _ := testJobRunner(t)
	d := jr.d
	secureUpdateTestState(t, d)
	useTestUpdaterConfig(t, d, testEnabledUpdaterConfig, 0o600)
	d.updaterConfig.buildChannel = ""
	err := d.beginUpdateDrain("command-source", updateCommand("update-source"), time.Now())
	if commandRejectionReason(err) != v1.CommandAckReasonUpdaterConfigInvalid {
		t.Fatalf("source build update err=%v", err)
	}
}

func TestProductionUpdaterConfigSourceRequiresRootOwnedDefaultPath(t *testing.T) {
	d := &Daemon{}
	source := d.updaterConfigSource()
	if source.path != "/etc/meltora-runner/updater.yaml" || !source.requireRoot || source.buildChannel != Channel {
		t.Fatalf("production source=%+v", source)
	}
}

func TestAcceptedUpdateStillDrainsAndReachesHealthyWithEnabledUpdater(t *testing.T) {
	jr, events := testJobRunner(t)
	d := jr.d
	secureUpdateTestState(t, d)
	d.runnerID = "runner-1"
	fake := &fakeUpdateIPC{prepareOK: true, activateOK: true}
	d.updateIPC = fake
	fake.ackSeen = func() bool {
		d.jobMu.Lock()
		defer d.jobMu.Unlock()
		return d.updateDrain != nil && d.updateDrain.AckAttempted
	}
	envelope := commandEnvelope("command-enabled-update", updateCommand("update-enabled"))
	if err := d.OnCommand(context.Background(), envelope); err != nil {
		t.Fatal(err)
	}
	receipt := commandReceipt(t, d, envelope)
	if receipt.State != journal.CommandAccepted || receipt.AckStatus != string(v1.CommandAckAccepted) {
		t.Fatalf("enabled update was not accepted: %+v", receipt)
	}
	if loaded, err := loadPendingUpdate(d.cfg.StateDir); err != nil || loaded == nil || loaded.UpdateID != "update-enabled" {
		t.Fatalf("pending=%+v err=%v", loaded, err)
	}
	if err := d.startJob(context.Background(), validJobForUpdateTest()); commandRejectionReason(err) != v1.CommandAckReasonRunnerDraining {
		t.Fatalf("accepted update did not drain scheduling: %v", err)
	}
	if err := d.processPendingUpdate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 3 || fake.requests[1].Action != updateipc.ActionPrepare || fake.requests[2].Action != updateipc.ActionActivate {
		t.Fatalf("requests=%+v", fake.requests)
	}
	d.jobMu.Lock()
	activating := d.updateDrain
	d.updateRestored = true
	d.jobMu.Unlock()
	if activating == nil || activating.Phase != updatePhaseActivating {
		t.Fatalf("accepted update did not reach activation: %+v", activating)
	}
	d.notifyStartupUpdateHealth(context.Background())
	d.jobMu.Lock()
	pending := d.updateDrain
	d.jobMu.Unlock()
	if pending != nil {
		t.Fatalf("healthy update was not cleared: %+v", pending)
	}
	var healthy bool
	for _, phase := range events.byKind("runner_update") {
		if phase["phase"] == updatePhaseHealthy {
			healthy = true
		}
	}
	if !healthy {
		t.Fatalf("events=%v", events.byKind("runner_update"))
	}
}
