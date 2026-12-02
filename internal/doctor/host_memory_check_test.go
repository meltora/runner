package doctor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/hostcapacity"
)

func probeMemory(source hostcapacity.MemorySource) func() (hostcapacity.Memory, error) {
	return func() (hostcapacity.Memory, error) {
		if source == hostcapacity.MemoryUnreadable {
			return hostcapacity.Memory{Source: source}, errors.New("meminfo hidden; sysinfo failed")
		}
		return hostcapacity.Memory{TotalBytes: 8 << 30, AvailableBytes: 6 << 30, Source: source}, nil
	}
}

func TestHostMemoryCheckReportsWhatTheRunningRunnerRecorded(t *testing.T) {
	cases := []struct {
		recorded hostcapacity.MemorySource
		status   Status
		want     []string
	}{
		{hostcapacity.MemoryFromMeminfo, OK, []string{"the running runner reads memory from /proc/meminfo"}},
		{hostcapacity.MemoryFromSysinfo, Warn, []string{"the running runner: memory read via fallback (sysinfo); /proc/meminfo is hidden, ProcSubset=pid in the service unit?", "install.sh", "remove ProcSubset=pid"}},
		{hostcapacity.MemoryUnreadable, Warn, []string{"the running runner: memory unreadable; the runner admits one job at a time", "install.sh", "remove ProcSubset=pid"}},
	}
	for _, tc := range cases {
		t.Run(string(tc.recorded), func(t *testing.T) {
			stateDir := t.TempDir()
			if err := hostcapacity.RecordMemorySource(stateDir, tc.recorded); err != nil {
				t.Fatal(err)
			}
			check := hostMemoryCheck(stateDir, probeMemory(hostcapacity.MemoryFromMeminfo), "linux")
			if check.Name != "host-memory" || check.Status != tc.status {
				t.Fatalf("check = %+v", check)
			}
			for _, want := range tc.want {
				if !strings.Contains(check.Detail, want) {
					t.Fatalf("detail %q lacks %q", check.Detail, want)
				}
			}
		})
	}
}

func TestHostMemoryCheckProbesLocallyBeforeTheRunnerHasRecorded(t *testing.T) {
	stateDir := t.TempDir()
	check := hostMemoryCheck(stateDir, probeMemory(hostcapacity.MemoryFromMeminfo), "linux")
	if check.Status != OK || !strings.Contains(check.Detail, "this command reads memory from /proc/meminfo") {
		t.Fatalf("meminfo check = %+v", check)
	}
	check = hostMemoryCheck(stateDir, probeMemory(hostcapacity.MemoryFromSysinfo), "linux")
	if check.Status != Warn || !strings.Contains(check.Detail, "this command: memory read via fallback (sysinfo)") {
		t.Fatalf("sysinfo check = %+v", check)
	}
	check = hostMemoryCheck(stateDir, probeMemory(hostcapacity.MemoryUnreadable), "linux")
	if check.Status != Warn || !strings.Contains(check.Detail, "memory unreadable; the runner admits one job at a time") {
		t.Fatalf("unreadable check = %+v", check)
	}
}

func refuseProbe(t *testing.T) func() (hostcapacity.Memory, error) {
	return func() (hostcapacity.Memory, error) {
		t.Error("doctor probed memory locally although a record exists")
		return hostcapacity.Memory{Source: hostcapacity.MemoryFromMeminfo}, nil
	}
}

func assertUnsafeRecordWarning(t *testing.T, check Check) {
	t.Helper()
	if check.Name != "host-memory" || check.Status != Warn || !strings.Contains(check.Detail, "the recorded host memory source could not be read safely") {
		t.Fatalf("check = %+v", check)
	}
	if strings.Contains(check.Detail, "reads memory from /proc/meminfo") {
		t.Fatalf("check claims a meminfo read: %+v", check)
	}
}

func TestHostMemoryCheckWarnsWhenTheRecordIsRefused(t *testing.T) {
	cases := map[string]func(t *testing.T, path string){
		"symlink": func(t *testing.T, path string) {
			target := filepath.Join(t.TempDir(), "elsewhere")
			if err := os.WriteFile(target, []byte("meminfo\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
		},
		"group writable": func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte("meminfo\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, 0o620); err != nil {
				t.Fatal(err)
			}
		},
		"unknown value": func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte("swap\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			stateDir := t.TempDir()
			prepare(t, filepath.Join(stateDir, hostcapacity.MemorySourceFileName))
			assertUnsafeRecordWarning(t, hostMemoryCheck(stateDir, refuseProbe(t), "linux"))
		})
	}
}

func TestHostMemoryCheckWarnsWhenTheRecordIsNotPermitted(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	stateDir := t.TempDir()
	if err := hostcapacity.RecordMemorySource(stateDir, hostcapacity.MemoryFromMeminfo); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stateDir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(stateDir, 0o700) })
	assertUnsafeRecordWarning(t, hostMemoryCheck(stateDir, refuseProbe(t), "linux"))
}

func TestRunWithDependenciesAddsTheHostMemoryCheck(t *testing.T) {
	stateDir := t.TempDir()
	if err := hostcapacity.RecordMemorySource(stateDir, hostcapacity.MemoryUnreadable); err != nil {
		t.Fatal(err)
	}
	deps := Dependencies{
		SystemChecks: func(context.Context, Options) []Check { return nil },
		HostMemory:   probeMemory(hostcapacity.MemoryFromMeminfo),
	}
	report := RunWithDependencies(context.Background(), Options{StateDir: stateDir}, deps)
	var found *Check
	for index := range report.Checks {
		if report.Checks[index].Name == "host-memory" {
			found = &report.Checks[index]
		}
	}
	if found == nil || found.Status != Warn || !strings.Contains(found.Detail, "memory unreadable") {
		t.Fatalf("checks = %+v", report.Checks)
	}
	deps.HostMemory = nil
	for _, check := range RunWithDependencies(context.Background(), Options{StateDir: stateDir}, deps).Checks {
		if check.Name == "host-memory" {
			t.Fatalf("host-memory ran without a probe: %+v", check)
		}
	}
}
