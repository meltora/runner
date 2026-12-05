package hostcapacity

import (
	"errors"
	"fmt"
)

type MemorySource string

const (
	MemoryFromMeminfo MemorySource = "meminfo"
	MemoryFromSysinfo MemorySource = "sysinfo"
	MemoryUnreadable  MemorySource = "unreadable"
)

const maxMemoryBytes = uint64(1) << 53

type Memory struct {
	TotalBytes     int64
	AvailableBytes int64
	Source         MemorySource
}

type SysinfoMemory struct {
	TotalRAM  uint64
	FreeRAM   uint64
	BufferRAM uint64
	Unit      uint32
}

func (r Reader) ReadMemory() (Memory, error) {
	total, available, meminfoErr := r.readMeminfo()
	if meminfoErr == nil {
		return Memory{TotalBytes: total, AvailableBytes: available, Source: MemoryFromMeminfo}, nil
	}
	memory, sysinfoErr := r.readSysinfo()
	if sysinfoErr == nil {
		return memory, nil
	}
	return Memory{Source: MemoryUnreadable}, fmt.Errorf("%w; %w", meminfoErr, sysinfoErr)
}

func (r Reader) readSysinfo() (Memory, error) {
	if r.Sysinfo == nil {
		return Memory{}, errors.New("sysinfo is unavailable")
	}
	values, err := r.Sysinfo()
	if err != nil {
		return Memory{}, fmt.Errorf("sysinfo: %w", err)
	}
	unit := uint64(max(values.Unit, 1))
	total, totalOK := scaleSysinfo(values.TotalRAM, unit)
	free, freeOK := scaleSysinfo(values.FreeRAM, unit)
	buffers, buffersOK := scaleSysinfo(values.BufferRAM, unit)
	if !totalOK || !freeOK || !buffersOK || total == 0 {
		return Memory{}, errors.New("sysinfo memory is malformed")
	}
	available := min(free+buffers, total)
	return Memory{TotalBytes: int64(total), AvailableBytes: int64(available), Source: MemoryFromSysinfo}, nil // #nosec G115 -- scaleSysinfo bounds total at 1<<53 and available is at most total
}

func scaleSysinfo(value, unit uint64) (uint64, bool) {
	if value > maxMemoryBytes/unit {
		return 0, false
	}
	return value * unit, true
}
