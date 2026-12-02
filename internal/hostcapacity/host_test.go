package hostcapacity

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func fakeRoots(t *testing.T) Reader {
	t.Helper()
	root := t.TempDir()
	reader := Reader{ProcRoot: filepath.Join(root, "proc"), CgroupRoot: filepath.Join(root, "cgroup"), NumCPU: func() int { return 8 }}
	writeFile(t, filepath.Join(reader.ProcRoot, "meminfo"), "MemTotal:       8388608 kB\nMemFree:         1000000 kB\nMemAvailable:    7340032 kB\nBuffers:           12 kB\n")
	writeFile(t, filepath.Join(reader.ProcRoot, "self", "cgroup"), "0::/system.slice/meltora-runner.service\n")
	return reader
}

func TestReadHostUsesMeminfoWhenTheRunnerCgroupHasNoLimit(t *testing.T) {
	reader := fakeRoots(t)
	writeFile(t, filepath.Join(reader.CgroupRoot, "system.slice", "meltora-runner.service", "memory.max"), "max\n")
	writeFile(t, filepath.Join(reader.CgroupRoot, "system.slice", "meltora-runner.service", "memory.current"), "1000\n")
	writeFile(t, filepath.Join(reader.CgroupRoot, "system.slice", "meltora-runner.service", "cpu.max"), "max 100000\n")
	host, err := reader.ReadHost()
	if err != nil {
		t.Fatal(err)
	}
	if host.MemTotalBytes != 8*gib || host.MemAvailableBytes != 7*gib || host.CPUs != 8 {
		t.Fatalf("host = %+v", host)
	}
}

func TestReadHostUsesTheSmallerRunnerCgroupHeadroom(t *testing.T) {
	reader := fakeRoots(t)
	writeFile(t, filepath.Join(reader.CgroupRoot, "system.slice", "meltora-runner.service", "memory.max"), "4294967296\n")
	writeFile(t, filepath.Join(reader.CgroupRoot, "system.slice", "meltora-runner.service", "memory.current"), "1073741824\n")
	writeFile(t, filepath.Join(reader.CgroupRoot, "system.slice", "meltora-runner.service", "cpu.max"), "250000 100000\n")
	host, err := reader.ReadHost()
	if err != nil {
		t.Fatal(err)
	}
	if host.MemAvailableBytes != 3*gib || host.CPUs != 2 {
		t.Fatalf("host = %+v", host)
	}
}

func TestReadHostToleratesAMissingCgroup(t *testing.T) {
	reader := fakeRoots(t)
	reader.NumCPU = func() int { return 3 }
	host, err := reader.ReadHost()
	if err != nil {
		t.Fatal(err)
	}
	if host.MemAvailableBytes != 7*gib || host.CPUs != 3 {
		t.Fatalf("host = %+v", host)
	}
}

func TestReadHostKeepsAtLeastOneCPU(t *testing.T) {
	reader := fakeRoots(t)
	writeFile(t, filepath.Join(reader.CgroupRoot, "system.slice", "meltora-runner.service", "cpu.max"), "50000 100000\n")
	host, err := reader.ReadHost()
	if err != nil {
		t.Fatal(err)
	}
	if host.CPUs != 1 {
		t.Fatalf("host = %+v", host)
	}
}

func TestReadHostMarksAMalformedMeminfoWithoutSysinfoAsUnreadable(t *testing.T) {
	reader := fakeRoots(t)
	writeFile(t, filepath.Join(reader.ProcRoot, "meminfo"), "MemTotal: 10 kB\n")
	host, err := reader.ReadHost()
	if err != nil || host.MemorySource != MemoryUnreadable || host.MemAvailableBytes != 0 {
		t.Fatalf("host = %+v, err = %v", host, err)
	}
	writeFile(t, filepath.Join(reader.ProcRoot, "meminfo"), "MemTotal: lots kB\nMemAvailable: 1 kB\n")
	host, err = reader.ReadHost()
	if err != nil || host.MemorySource != MemoryUnreadable || host.MemTotalBytes != 0 {
		t.Fatalf("host = %+v, err = %v", host, err)
	}
}

func TestReadProcessResourcesReadsTheContainerCgroup(t *testing.T) {
	reader := fakeRoots(t)
	writeFile(t, filepath.Join(reader.ProcRoot, "4242", "cgroup"), "0::/system.slice/docker-abc.scope\n")
	dir := filepath.Join(reader.CgroupRoot, "system.slice", "docker-abc.scope")
	writeFile(t, filepath.Join(dir, "memory.current"), "536870912\n")
	writeFile(t, filepath.Join(dir, "memory.peak"), "805306368\n")
	writeFile(t, filepath.Join(dir, "cpu.stat"), "usage_usec 1234567\nuser_usec 1000000\nsystem_usec 234567\n")
	usage, err := reader.ReadProcessResources(4242)
	if err != nil {
		t.Fatal(err)
	}
	if usage.MemoryCurrentBytes != gib/2 || usage.MemoryPeakBytes != 3*gib/4 || !usage.PeakFromKernel || usage.CPUUsageMicros != 1234567 {
		t.Fatalf("usage = %+v", usage)
	}
}

func TestReadProcessResourcesFallsBackWithoutMemoryPeak(t *testing.T) {
	reader := fakeRoots(t)
	writeFile(t, filepath.Join(reader.ProcRoot, "77", "cgroup"), "0::/docker/xyz\n")
	dir := filepath.Join(reader.CgroupRoot, "docker", "xyz")
	writeFile(t, filepath.Join(dir, "memory.current"), "1024\n")
	writeFile(t, filepath.Join(dir, "cpu.stat"), "usage_usec 9\n")
	usage, err := reader.ReadProcessResources(77)
	if err != nil {
		t.Fatal(err)
	}
	if usage.MemoryCurrentBytes != 1024 || usage.MemoryPeakBytes != 1024 || usage.PeakFromKernel || usage.CPUUsageMicros != 9 {
		t.Fatalf("usage = %+v", usage)
	}
}

func TestReadProcessResourcesRefusesBadInput(t *testing.T) {
	reader := fakeRoots(t)
	if _, err := reader.ReadProcessResources(0); err == nil {
		t.Fatal("pid 0 must be refused")
	}
	writeFile(t, filepath.Join(reader.ProcRoot, "5", "cgroup"), "0::/../../etc\n")
	if _, err := reader.ReadProcessResources(5); err == nil {
		t.Fatal("a cgroup path that leaves the root must be refused")
	}
	writeFile(t, filepath.Join(reader.ProcRoot, "6", "cgroup"), "12:memory:/docker/x\n")
	if _, err := reader.ReadProcessResources(6); err == nil {
		t.Fatal("a cgroup v1 process must be refused")
	}
}

func TestPeakTrackerKeepsTheHighestSample(t *testing.T) {
	var tracker PeakTracker
	tracker.Observe(ProcessResources{MemoryCurrentBytes: 10, MemoryPeakBytes: 10, CPUUsageMicros: 5})
	tracker.Observe(ProcessResources{MemoryCurrentBytes: 30, MemoryPeakBytes: 30, CPUUsageMicros: 9})
	tracker.Observe(ProcessResources{MemoryCurrentBytes: 20, MemoryPeakBytes: 20, CPUUsageMicros: 12})
	got, ok := tracker.Result()
	if !ok || got.MemoryPeakBytes != 30 || got.CPUUsageMicros != 12 || got.MemoryCurrentBytes != 20 {
		t.Fatalf("peak = %+v, %v", got, ok)
	}
	var empty PeakTracker
	if _, ok := empty.Result(); ok {
		t.Fatal("an empty tracker has no result")
	}
}
