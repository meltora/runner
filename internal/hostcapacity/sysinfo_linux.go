//go:build linux

package hostcapacity

import "golang.org/x/sys/unix"

func readSystemSysinfo() (SysinfoMemory, error) {
	var info unix.Sysinfo_t
	if err := unix.Sysinfo(&info); err != nil {
		return SysinfoMemory{}, err
	}
	return SysinfoMemory{
		TotalRAM:  uint64(info.Totalram),
		FreeRAM:   uint64(info.Freeram),
		BufferRAM: uint64(info.Bufferram),
		Unit:      info.Unit,
	}, nil
}
