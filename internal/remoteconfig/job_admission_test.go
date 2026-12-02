package remoteconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/config"
)

func TestMergeCarriesLocalJobAdmission(t *testing.T) {
	local := testLocal(t)
	maxJobs := config.MaxJobs(2)
	local.JobAdmissionConfig = config.JobAdmissionConfig{MaxJobs: &maxJobs, JobMemoryReservationMB: 1536, JobCPUReservation: 0.5, HostMemoryReserveMB: 512}
	merged, err := Merge(local, parsed(t, deliveryBody(dockerConfig())))
	if err != nil {
		t.Fatal(err)
	}
	got := merged.Config.JobAdmissionConfig
	if got.MaxJobs == nil || *got.MaxJobs != 2 || got.JobMemoryReservationMB != 1536 || got.JobCPUReservation != 0.5 || got.HostMemoryReserveMB != 512 {
		t.Fatalf("admission = %+v", got)
	}
	maxJobs = 9
	if *merged.Config.MaxJobs != 2 {
		t.Fatal("merge aliases the local max_jobs")
	}
}

func TestMergeRejectsInvalidLocalJobAdmission(t *testing.T) {
	local := testLocal(t)
	maxJobs := config.MaxJobs(0)
	local.MaxJobs = &maxJobs
	if _, err := Merge(local, parsed(t, deliveryBody(dockerConfig()))); err == nil || !strings.Contains(err.Error(), "max_jobs") {
		t.Fatalf("err = %v", err)
	}
}

func TestLocalFileKeepsJobAdmissionAndRefusesABadMaxJobs(t *testing.T) {
	local := testLocal(t)
	maxJobs := config.MaxJobs(3)
	local.MaxJobs = &maxJobs
	if err := SaveFiles(local.StateDir, local, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadLocal(local.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.MaxJobs == nil || *loaded.MaxJobs != 3 {
		t.Fatalf("loaded = %+v", loaded.JobAdmissionConfig)
	}
	path := filepath.Join(local.StateDir, LocalFileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), "max_jobs: 3", "max_jobs: 1025", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadLocal(local.StateDir); err == nil || !strings.Contains(err.Error(), "max_jobs must be a whole number from 1 to 1024") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseDeliveryRefusesJobAdmissionKeys(t *testing.T) {
	for name, value := range map[string]any{"max_jobs": 8, "job_memory_reservation_mb": 1024, "job_cpu_reservation": 1, "host_memory_reserve_mb": 0} {
		body := dockerConfig()
		body[name] = value
		if _, err := ParseDelivery(encode(t, deliveryBody(body)), testRunnerID); err == nil {
			t.Fatalf("remote configuration set %s", name)
		}
	}
}
