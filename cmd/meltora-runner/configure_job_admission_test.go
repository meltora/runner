package main

import (
	"net/http"
	"testing"
)

func TestConfigureKeepsTheLocalJobAdmissionSettings(t *testing.T) {
	h := newConfigureHarness(t)
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	appendToLocalFile(t, h.stateDir, "max_jobs: 2\njob_memory_reservation_mb: 1536\njob_cpu_reservation: 0.5\nhost_memory_reserve_mb: 2048\n")
	h.respond(http.StatusOK, configureDelivery(t, h.runnerID, "docker"))
	if err := h.run("", false, "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	got := h.local(t).JobAdmissionConfig
	if got.MaxJobs == nil || *got.MaxJobs != 2 || got.JobMemoryReservationMB != 1536 || got.JobCPUReservation != 0.5 || got.HostMemoryReserveMB != 2048 {
		t.Fatalf("configure dropped the job admission settings: %+v", got)
	}
}
