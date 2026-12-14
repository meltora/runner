package hostcapacity

import (
	v1 "github.com/example/app-runner/api/runner/v1"
)

const (
	DefaultMemoryPerJobBytes int64 = 2 << 30
	DefaultCPUMilliPerJob          = 1000
	MinimumHostReserveBytes  int64 = 1 << 30
	MaxSlots                       = v1.JobCapacityMaxOwnerCap
)

type Policy struct {
	MemoryPerJobBytes        int64
	CPUMilliPerJob           int
	HostReserveOverrideBytes int64
	PreviewReserveBytes      int64
	OwnerCap                 *int
	LoginCapped              bool
}

type Capacity struct {
	Slots int
	Wire  v1.JobCapacity
}

func (c Capacity) Admits(active int) bool {
	return active <= 0 || active < c.Slots
}

func (p Policy) HardLimit() int {
	if p.LoginCapped {
		return 1
	}
	if p.OwnerCap != nil {
		return clampInt(*p.OwnerCap, 1, MaxSlots)
	}
	return MaxSlots
}

func Compute(host Host, policy Policy, runningUsage []int64) Capacity {
	perJob := policy.MemoryPerJobBytes
	if perJob <= 0 {
		perJob = DefaultMemoryPerJobBytes
	}
	cpuMilli := policy.CPUMilliPerJob
	if cpuMilli <= 0 {
		cpuMilli = DefaultCPUMilliPerJob
	}
	cpuMilli = clampInt(cpuMilli, v1.JobCapacityMinCPUMilli, v1.JobCapacityMaxCPUMilli)
	cpus := host.CPUs
	if cpus < 1 {
		cpus = 1
	}
	available := max(host.MemAvailableBytes, 0)
	reserve := hostReserve(host, policy)
	unused := int64(0)
	for _, usage := range runningUsage {
		unused = saturatingAdd(unused, max(0, perJob-max(usage, 0)))
	}
	free := available - reserve - unused
	newNow := int64(0)
	if free > 0 {
		newNow = free / perJob
	}
	active := int64(len(runningUsage))
	memorySlots := saturatingAdd(active, newNow)
	cpuSlots := int64(cpus) * 1000 / int64(cpuMilli)
	limitedBy, smallest := v1.JobCapacityLimitedByMemory, memorySlots
	if policy.OwnerCap != nil && int64(*policy.OwnerCap) <= smallest {
		limitedBy, smallest = v1.JobCapacityLimitedByOwnerCap, int64(*policy.OwnerCap)
	}
	if cpuSlots < smallest {
		limitedBy, smallest = v1.JobCapacityLimitedByCPU, cpuSlots
	}
	if smallest < 1 || host.MemorySource == MemoryUnreadable {
		limitedBy, smallest = v1.JobCapacityLimitedByMinimum, 1
	}
	slots := int(min(max(smallest, 1), MaxSlots))
	if policy.LoginCapped {
		limitedBy, slots = v1.JobCapacityLimitedByLogin, 1
	}
	return Capacity{Slots: slots, Wire: v1.JobCapacity{
		LimitedBy:            limitedBy,
		MemoryAvailableBytes: clampBytes(available),
		MemoryPerJobBytes:    clampBytes(perJob),
		HostReserveBytes:     clampBytes(reserve),
		CPUs:                 clampInt(cpus, 1, v1.JobCapacityMaxCPUs),
		CPUsPerJobMilli:      cpuMilli,
		OwnerCap:             wireOwnerCap(policy.OwnerCap),
	}}
}

func hostReserve(host Host, policy Policy) int64 {
	reserve := policy.HostReserveOverrideBytes
	if reserve <= 0 {
		reserve = max(MinimumHostReserveBytes, max(host.MemTotalBytes, 0)/10)
	}
	return saturatingAdd(reserve, max(policy.PreviewReserveBytes, 0))
}

func wireOwnerCap(cap *int) *int {
	if cap == nil {
		return nil
	}
	value := clampInt(*cap, 1, v1.JobCapacityMaxOwnerCap)
	return &value
}

func saturatingAdd(a, b int64) int64 {
	if a > (1<<63-1)-b {
		return 1<<63 - 1
	}
	return a + b
}

func clampBytes(value int64) int64 {
	return min(max(value, 0), v1.JobCapacityMaxBytes)
}

func clampInt(value, low, high int) int {
	return min(max(value, low), high)
}
