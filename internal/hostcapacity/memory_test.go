package hostcapacity

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func fakeSysinfo(values SysinfoMemory, err error) func() (SysinfoMemory, error) {
	return func() (SysinfoMemory, error) { return values, err }
}

var eightGiBSysinfo = SysinfoMemory{TotalRAM: 2 << 20, FreeRAM: 1 << 20, BufferRAM: 1 << 19, Unit: 4096}

func hideMeminfo(t *testing.T, reader Reader) {
	t.Helper()
	if err := os.Remove(filepath.Join(reader.ProcRoot, "meminfo")); err != nil {
		t.Fatal(err)
	}
}

func TestReadHostPrefersMeminfoOverSysinfo(t *testing.T) {
	reader := fakeRoots(t)
	reader.Sysinfo = fakeSysinfo(SysinfoMemory{TotalRAM: 1, FreeRAM: 1, Unit: 1}, nil)
	host, err := reader.ReadHost()
	if err != nil {
		t.Fatal(err)
	}
	if host.MemorySource != MemoryFromMeminfo || host.MemTotalBytes != 8*gib || host.MemAvailableBytes != 7*gib {
		t.Fatalf("host = %+v", host)
	}
}

func TestReadHostFallsBackToSysinfoWhenMeminfoIsHidden(t *testing.T) {
	reader := fakeRoots(t)
	hideMeminfo(t, reader)
	reader.Sysinfo = fakeSysinfo(eightGiBSysinfo, nil)
	host, err := reader.ReadHost()
	if err != nil {
		t.Fatal(err)
	}
	if host.MemorySource != MemoryFromSysinfo || host.MemTotalBytes != 8*gib || host.MemAvailableBytes != 6*gib || host.CPUs != 8 {
		t.Fatalf("host = %+v", host)
	}
}

func TestReadHostClampsTheSysinfoFallbackByTheRunnerCgroup(t *testing.T) {
	reader := fakeRoots(t)
	hideMeminfo(t, reader)
	reader.Sysinfo = fakeSysinfo(eightGiBSysinfo, nil)
	dir := filepath.Join(reader.CgroupRoot, "system.slice", "meltora-runner.service")
	writeFile(t, filepath.Join(dir, "memory.max"), "4294967296\n")
	writeFile(t, filepath.Join(dir, "memory.current"), "1073741824\n")
	host, err := reader.ReadHost()
	if err != nil {
		t.Fatal(err)
	}
	if host.MemorySource != MemoryFromSysinfo || host.MemTotalBytes != 8*gib || host.MemAvailableBytes != 3*gib {
		t.Fatalf("host = %+v", host)
	}
}

func TestReadHostFallsBackToSysinfoWhenMeminfoIsMalformed(t *testing.T) {
	for name, content := range map[string]string{
		"no MemAvailable": "MemTotal: 10 kB\n",
		"not a number":    "MemTotal: lots kB\nMemAvailable: 1 kB\n",
	} {
		t.Run(name, func(t *testing.T) {
			reader := fakeRoots(t)
			writeFile(t, filepath.Join(reader.ProcRoot, "meminfo"), content)
			reader.Sysinfo = fakeSysinfo(eightGiBSysinfo, nil)
			host, err := reader.ReadHost()
			if err != nil {
				t.Fatal(err)
			}
			if host.MemorySource != MemoryFromSysinfo || host.MemTotalBytes != 8*gib || host.MemAvailableBytes != 6*gib {
				t.Fatalf("host = %+v", host)
			}
		})
	}
}

func TestReadHostReportsUnreadableMemoryWhenSysinfoFailsToo(t *testing.T) {
	cases := map[string]func() (SysinfoMemory, error){
		"sysinfo error":    fakeSysinfo(SysinfoMemory{}, errors.New("sysinfo: operation not permitted")),
		"no sysinfo":       nil,
		"zero total":       fakeSysinfo(SysinfoMemory{Unit: 1}, nil),
		"overflowing unit": fakeSysinfo(SysinfoMemory{TotalRAM: 1 << 62, Unit: 1 << 20}, nil),
	}
	for name, sysinfo := range cases {
		t.Run(name, func(t *testing.T) {
			reader := fakeRoots(t)
			hideMeminfo(t, reader)
			reader.Sysinfo = sysinfo
			reader.NumCPU = func() int { return 6 }
			host, err := reader.ReadHost()
			if err != nil {
				t.Fatal(err)
			}
			if host.MemorySource != MemoryUnreadable || host.MemTotalBytes != 0 || host.MemAvailableBytes != 0 || host.CPUs != 6 {
				t.Fatalf("host = %+v", host)
			}
			memory, err := reader.ReadMemory()
			if err == nil || memory.Source != MemoryUnreadable || !strings.Contains(err.Error(), "meminfo") {
				t.Fatalf("memory = %+v, err = %v", memory, err)
			}
		})
	}
}

func TestSysinfoFallbackScalesByTheMemoryUnit(t *testing.T) {
	reader := fakeRoots(t)
	hideMeminfo(t, reader)
	reader.Sysinfo = fakeSysinfo(SysinfoMemory{TotalRAM: uint64(8 * gib), FreeRAM: uint64(2 * gib), BufferRAM: uint64(gib)}, nil)
	memory, err := reader.ReadMemory()
	if err != nil {
		t.Fatal(err)
	}
	if memory.Source != MemoryFromSysinfo || memory.TotalBytes != 8*gib || memory.AvailableBytes != 3*gib {
		t.Fatalf("memory = %+v", memory)
	}
	reader.Sysinfo = fakeSysinfo(SysinfoMemory{TotalRAM: 4, FreeRAM: 4, BufferRAM: 4, Unit: uint32(gib)}, nil)
	memory, err = reader.ReadMemory()
	if err != nil {
		t.Fatal(err)
	}
	if memory.TotalBytes != 4*gib || memory.AvailableBytes != 4*gib {
		t.Fatalf("available must not exceed total: %+v", memory)
	}
}

func TestUnreadableMemoryAdmitsOneJobLimitedByMinimum(t *testing.T) {
	host := Host{CPUs: 16, MemorySource: MemoryUnreadable}
	got := Compute(host, Policy{}, nil)
	if got.Slots != 1 || got.Wire.LimitedBy != v1.JobCapacityLimitedByMinimum || got.Wire.MemoryAvailableBytes != 0 {
		t.Fatalf("capacity = %+v", got)
	}
	owner := 4
	got = Compute(host, Policy{OwnerCap: &owner}, nil)
	if got.Slots != 1 || got.Wire.LimitedBy != v1.JobCapacityLimitedByMinimum {
		t.Fatalf("owner-capped capacity = %+v", got)
	}
	got = Compute(host, Policy{}, []int64{gib})
	if got.Slots != 1 || got.Admits(1) || got.Wire.LimitedBy != v1.JobCapacityLimitedByMinimum {
		t.Fatalf("a running job must keep the runner at one job: %+v", got)
	}
	got = Compute(host, Policy{LoginCapped: true}, nil)
	if got.Slots != 1 || got.Wire.LimitedBy != v1.JobCapacityLimitedByLogin {
		t.Fatalf("login-capped capacity = %+v", got)
	}
	got = Compute(Host{MemTotalBytes: 64 * gib, MemAvailableBytes: 60 * gib, CPUs: 16, MemorySource: MemoryFromSysinfo}, Policy{}, nil)
	if got.Slots != 16 || got.Wire.LimitedBy != v1.JobCapacityLimitedByCPU {
		t.Fatalf("sysinfo capacity = %+v", got)
	}
}
