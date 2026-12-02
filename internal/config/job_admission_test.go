package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const admissionBaseYAML = "control_plane_url: wss://cp.example.com/stream\ntransport: websocket\njob_image: registry.example.com/runner/job@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n"

func loadAdmissionYAML(t *testing.T, extra string) (Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(admissionBaseYAML+extra), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestLoadAcceptsLocalJobAdmissionKeys(t *testing.T) {
	cfg, err := loadAdmissionYAML(t, "max_jobs: 2\njob_memory_reservation_mb: 1536\njob_cpu_reservation: 0.5\nhost_memory_reserve_mb: 2048\n")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxJobs == nil || int(*cfg.MaxJobs) != 2 || cfg.JobMemoryReservationMB != 1536 || cfg.JobCPUReservation != 0.5 || cfg.HostMemoryReserveMB != 2048 {
		t.Fatalf("admission = %+v", cfg.JobAdmissionConfig)
	}
	cfg, err = loadAdmissionYAML(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxJobs != nil || cfg.JobMemoryReservationMB != 0 || cfg.JobCPUReservation != 0 || cfg.HostMemoryReserveMB != 0 {
		t.Fatalf("absent keys must stay automatic: %+v", cfg.JobAdmissionConfig)
	}
	if cfg.JobMemoryReservationBytes() != 2<<30 || cfg.JobCPUReservationMilli() != 1000 || cfg.HostMemoryReserveBytes() != 0 {
		t.Fatalf("defaults = %d %d %d", cfg.JobMemoryReservationBytes(), cfg.JobCPUReservationMilli(), cfg.HostMemoryReserveBytes())
	}
}

func TestLoadRefusesInvalidMaxJobsWithAClearMessage(t *testing.T) {
	for _, value := range []string{"0", "1025", "-1", "1.5", "\"2\"", "two", "[1]"} {
		_, err := loadAdmissionYAML(t, "max_jobs: "+value+"\n")
		if err == nil || !strings.Contains(err.Error(), "max_jobs must be a whole number from 1 to 1024") {
			t.Fatalf("max_jobs %s: err = %v", value, err)
		}
	}
	for _, value := range []string{"1", "1024"} {
		if _, err := loadAdmissionYAML(t, "max_jobs: "+value+"\n"); err != nil {
			t.Fatalf("max_jobs %s: %v", value, err)
		}
	}
}

func TestLoadRefusesInvalidReservations(t *testing.T) {
	for extra, message := range map[string]string{
		"job_memory_reservation_mb: 512\n":     "job_memory_reservation_mb",
		"job_memory_reservation_mb: 9000000\n": "job_memory_reservation_mb",
		"job_cpu_reservation: 0.25\n":          "job_cpu_reservation",
		"job_cpu_reservation: 65\n":            "job_cpu_reservation",
		"host_memory_reserve_mb: -1\n":         "host_memory_reserve_mb",
		"host_memory_reserve_mb: 9000000000\n": "host_memory_reserve_mb",
	} {
		if _, err := loadAdmissionYAML(t, extra); err == nil || !strings.Contains(err.Error(), message) {
			t.Fatalf("%q: err = %v", extra, err)
		}
	}
}

func TestValidateRefusesAnOutOfRangeMaxJobsBuiltInCode(t *testing.T) {
	cfg := productionConfig()
	for _, value := range []MaxJobs{0, 1025} {
		cfg.MaxJobs = &value
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "max_jobs") {
			t.Fatalf("max_jobs %d: err = %v", value, err)
		}
	}
}
