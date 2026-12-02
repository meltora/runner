package daemon

import (
	"context"
	"errors"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/hostcapacity"
)

func hostWithMemorySource(source hostcapacity.MemorySource) func() (hostcapacity.Host, error) {
	return func() (hostcapacity.Host, error) {
		host, _ := fixedJobHost(8, 7, 4)()
		host.MemorySource = source
		return host, nil
	}
}

func recordedMemorySource(t *testing.T, d *Daemon) hostcapacity.MemorySource {
	t.Helper()
	source, err := hostcapacity.ReadRecordedMemorySource(d.cfg.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	return source
}

func TestHeartbeatRecordsTheHostMemorySourceForDoctorAndStatus(t *testing.T) {
	d := capacityDaemon(t)
	d.jobHostReader = hostWithMemorySource(hostcapacity.MemoryFromSysinfo)
	got := d.heartbeatPayload(context.Background())
	if got.JobSlots != 3 || got.JobCapacity.LimitedBy != v1.JobCapacityLimitedByMemory {
		t.Fatalf("sysinfo heartbeat=%+v capacity=%+v", got, got.JobCapacity)
	}
	if source := recordedMemorySource(t, d); source != hostcapacity.MemoryFromSysinfo {
		t.Fatalf("recorded %q after a sysinfo read", source)
	}
	d.jobHostReader = hostWithMemorySource(hostcapacity.MemoryFromMeminfo)
	d.heartbeatPayload(context.Background())
	if source := recordedMemorySource(t, d); source != hostcapacity.MemoryFromMeminfo {
		t.Fatalf("recorded %q after a meminfo read", source)
	}
}

func TestDaemonStartRecordsTheHostMemorySourceBeforeAnyHeartbeat(t *testing.T) {
	for name, tc := range map[string]struct {
		reader func() (hostcapacity.Host, error)
		want   hostcapacity.MemorySource
	}{
		"sysinfo":      {hostWithMemorySource(hostcapacity.MemoryFromSysinfo), hostcapacity.MemoryFromSysinfo},
		"meminfo":      {hostWithMemorySource(hostcapacity.MemoryFromMeminfo), hostcapacity.MemoryFromMeminfo},
		"reader error": {func() (hostcapacity.Host, error) { return hostcapacity.Host{}, errors.New("read host failed") }, hostcapacity.MemoryUnreadable},
	} {
		t.Run(name, func(t *testing.T) {
			d := capacityDaemon(t)
			if err := hostcapacity.RecordMemorySource(d.cfg.StateDir, hostcapacity.MemoryUnreadable); err != nil {
				t.Fatal(err)
			}
			d.jobHostReader = tc.reader
			d.recordHostMemorySourceAtStart()
			if source := recordedMemorySource(t, d); source != tc.want {
				t.Fatalf("recorded %q at start, want %q", source, tc.want)
			}
			if d.hostMemorySource != tc.want {
				t.Fatalf("daemon remembers %q, want %q", d.hostMemorySource, tc.want)
			}
		})
	}
}

func TestUnreadableHostMemoryAdmitsOneJobAndIsRecorded(t *testing.T) {
	for name, reader := range map[string]func() (hostcapacity.Host, error){
		"unreadable source": func() (hostcapacity.Host, error) {
			return hostcapacity.Host{CPUs: 16, MemorySource: hostcapacity.MemoryUnreadable}, nil
		},
		"reader error": func() (hostcapacity.Host, error) {
			return hostcapacity.Host{}, errors.New("read host failed")
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := capacityDaemon(t)
			d.jobHostReader = reader
			got := d.heartbeatPayload(context.Background())
			if got.JobSlots != 1 || got.JobCapacity.LimitedBy != v1.JobCapacityLimitedByMinimum {
				t.Fatalf("heartbeat=%+v capacity=%+v", got, got.JobCapacity)
			}
			if source := recordedMemorySource(t, d); source != hostcapacity.MemoryUnreadable {
				t.Fatalf("recorded %q", source)
			}
			addFakeActiveJob(t, d, "attempt-running", "job-running", 1)
			d.jobMu.Lock()
			admits := d.admitsJobLocked()
			d.jobMu.Unlock()
			if admits {
				t.Fatal("a second job was admitted while host memory is unreadable")
			}
		})
	}
}
