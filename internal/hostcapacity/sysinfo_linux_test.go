//go:build linux

package hostcapacity

import "testing"

func TestSystemSysinfoMatchesThisHostsMeminfo(t *testing.T) {
	meminfo, err := SystemReader().ReadMemory()
	if err != nil || meminfo.Source != MemoryFromMeminfo {
		t.Skipf("this host has no readable /proc/meminfo: %+v %v", meminfo, err)
	}
	reader := SystemReader()
	reader.ProcRoot = t.TempDir()
	fallback, err := reader.ReadMemory()
	if err != nil || fallback.Source != MemoryFromSysinfo {
		t.Fatalf("fallback = %+v, err = %v", fallback, err)
	}
	if fallback.TotalBytes != meminfo.TotalBytes {
		t.Fatalf("sysinfo total %d, meminfo total %d", fallback.TotalBytes, meminfo.TotalBytes)
	}
	if fallback.AvailableBytes <= 0 || fallback.AvailableBytes > fallback.TotalBytes {
		t.Fatalf("sysinfo available %d of %d", fallback.AvailableBytes, fallback.TotalBytes)
	}
}
