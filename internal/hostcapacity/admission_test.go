package hostcapacity

import (
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const gib = int64(1) << 30

func intPointer(value int) *int { return &value }

func defaultPolicy() Policy {
	return Policy{MemoryPerJobBytes: 2 * gib, CPUMilliPerJob: 1000}
}

func TestHardLimitKeepsOnlyTheOwnerAndLoginLimits(t *testing.T) {
	cases := []struct {
		name   string
		policy Policy
		want   int
	}{
		{"none", Policy{}, MaxSlots},
		{"owner cap", Policy{OwnerCap: intPointer(3)}, 3},
		{"login", Policy{OwnerCap: intPointer(3), LoginCapped: true}, 1},
		{"owner cap above the maximum", Policy{OwnerCap: intPointer(MaxSlots + 5)}, MaxSlots},
	}
	for _, tc := range cases {
		if got := tc.policy.HardLimit(); got != tc.want {
			t.Fatalf("%s: HardLimit() = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestComputeFollowsMemoryOnAnIdleEightGiBHost(t *testing.T) {
	got := Compute(Host{MemTotalBytes: 8 * gib, MemAvailableBytes: 7 * gib, CPUs: 4}, defaultPolicy(), nil)
	if got.Slots != 3 || got.Wire.LimitedBy != v1.JobCapacityLimitedByMemory {
		t.Fatalf("capacity = %+v", got)
	}
	want := v1.JobCapacity{LimitedBy: v1.JobCapacityLimitedByMemory, MemoryAvailableBytes: 7 * gib, MemoryPerJobBytes: 2 * gib, HostReserveBytes: gib, CPUs: 4, CPUsPerJobMilli: 1000}
	if got.Wire != want {
		t.Fatalf("wire = %+v, want %+v", got.Wire, want)
	}
	if err := got.Wire.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestComputeFollowsCPUsOnALargeHost(t *testing.T) {
	got := Compute(Host{MemTotalBytes: 64 * gib, MemAvailableBytes: 60 * gib, CPUs: 16}, defaultPolicy(), nil)
	if got.Slots != 16 || got.Wire.LimitedBy != v1.JobCapacityLimitedByCPU {
		t.Fatalf("capacity = %+v", got)
	}
	if got.Wire.HostReserveBytes != 64*gib/10 {
		t.Fatalf("reserve = %d", got.Wire.HostReserveBytes)
	}
}

func TestComputeAdvertisesOneWhenNothingFits(t *testing.T) {
	got := Compute(Host{MemTotalBytes: 8 * gib, MemAvailableBytes: 2 * gib, CPUs: 4}, defaultPolicy(), nil)
	if got.Slots != 1 || got.Wire.LimitedBy != v1.JobCapacityLimitedByMinimum {
		t.Fatalf("capacity = %+v", got)
	}
	got = Compute(Host{MemTotalBytes: 8 * gib, MemAvailableBytes: 0, CPUs: 1}, Policy{MemoryPerJobBytes: 2 * gib, CPUMilliPerJob: 2000}, nil)
	if got.Slots != 1 || got.Wire.LimitedBy != v1.JobCapacityLimitedByMinimum {
		t.Fatalf("capacity = %+v", got)
	}
}

func TestComputeCountsRunningJobsByTheirUnusedReservation(t *testing.T) {
	got := Compute(Host{MemTotalBytes: 8 * gib, MemAvailableBytes: 5 * gib, CPUs: 4}, defaultPolicy(), []int64{gib / 2, gib / 2})
	if got.Slots != 2 || got.Wire.LimitedBy != v1.JobCapacityLimitedByMemory {
		t.Fatalf("capacity = %+v", got)
	}
	got = Compute(Host{MemTotalBytes: 8 * gib, MemAvailableBytes: 5 * gib, CPUs: 4}, defaultPolicy(), []int64{3 * gib})
	if got.Slots != 3 {
		t.Fatalf("a job above its reservation must not count negative unused memory: %+v", got)
	}
}

func TestComputeKeepsRunningJobsWhenMemoryFalls(t *testing.T) {
	got := Compute(Host{MemTotalBytes: 8 * gib, MemAvailableBytes: gib / 2, CPUs: 4}, defaultPolicy(), []int64{gib, gib, gib})
	if got.Slots != 3 || got.Wire.LimitedBy != v1.JobCapacityLimitedByMemory {
		t.Fatalf("capacity = %+v", got)
	}
	if got.Admits(3) {
		t.Fatal("a full runner must refuse another job")
	}
}

func TestComputeAppliesTheOwnerCap(t *testing.T) {
	policy := defaultPolicy()
	policy.OwnerCap = intPointer(2)
	got := Compute(Host{MemTotalBytes: 64 * gib, MemAvailableBytes: 60 * gib, CPUs: 16}, policy, nil)
	if got.Slots != 2 || got.Wire.LimitedBy != v1.JobCapacityLimitedByOwnerCap || got.Wire.OwnerCap == nil || *got.Wire.OwnerCap != 2 {
		t.Fatalf("capacity = %+v", got)
	}
	policy.OwnerCap = intPointer(16)
	got = Compute(Host{MemTotalBytes: 64 * gib, MemAvailableBytes: 60 * gib, CPUs: 16}, policy, nil)
	if got.Slots != 16 || got.Wire.LimitedBy != v1.JobCapacityLimitedByOwnerCap {
		t.Fatalf("an owner cap equal to the CPU limit is reported first: %+v", got)
	}
}

func TestComputeAppliesTheLoginCapOnAnyHost(t *testing.T) {
	policy := defaultPolicy()
	policy.LoginCapped = true
	policy.OwnerCap = intPointer(4)
	for _, host := range []Host{
		{MemTotalBytes: 64 * gib, MemAvailableBytes: 60 * gib, CPUs: 16},
		{MemTotalBytes: 4 * gib, MemAvailableBytes: 0, CPUs: 1},
	} {
		got := Compute(host, policy, nil)
		if got.Slots != 1 || got.Wire.LimitedBy != v1.JobCapacityLimitedByLogin {
			t.Fatalf("capacity = %+v", got)
		}
	}
}

func TestComputeAddsThePreviewReserveAndHonoursTheReserveOverride(t *testing.T) {
	policy := defaultPolicy()
	policy.PreviewReserveBytes = 2 * gib
	got := Compute(Host{MemTotalBytes: 8 * gib, MemAvailableBytes: 7 * gib, CPUs: 4}, policy, nil)
	if got.Wire.HostReserveBytes != 3*gib || got.Slots != 2 {
		t.Fatalf("capacity = %+v", got)
	}
	policy.HostReserveOverrideBytes = gib / 2
	got = Compute(Host{MemTotalBytes: 8 * gib, MemAvailableBytes: 7 * gib, CPUs: 4}, policy, nil)
	if got.Wire.HostReserveBytes != 5*gib/2 {
		t.Fatalf("reserve = %d", got.Wire.HostReserveBytes)
	}
}

func TestComputeHalfCPUReservation(t *testing.T) {
	policy := Policy{MemoryPerJobBytes: gib, CPUMilliPerJob: 500}
	got := Compute(Host{MemTotalBytes: 64 * gib, MemAvailableBytes: 60 * gib, CPUs: 4}, policy, nil)
	if got.Slots != 8 || got.Wire.LimitedBy != v1.JobCapacityLimitedByCPU || got.Wire.CPUsPerJobMilli != 500 {
		t.Fatalf("capacity = %+v", got)
	}
}

func TestComputeNeverExceedsTheWireLimits(t *testing.T) {
	got := Compute(Host{MemTotalBytes: 1 << 60, MemAvailableBytes: 1 << 60, CPUs: 100000}, Policy{MemoryPerJobBytes: gib, CPUMilliPerJob: 100}, nil)
	if got.Slots != 1024 {
		t.Fatalf("slots = %d", got.Slots)
	}
	if err := got.Wire.Validate(); err != nil {
		t.Fatalf("wire = %+v: %v", got.Wire, err)
	}
	got = Compute(Host{MemTotalBytes: -1, MemAvailableBytes: -5, CPUs: 0}, Policy{}, nil)
	if got.Slots != 1 {
		t.Fatalf("slots = %d", got.Slots)
	}
	if err := got.Wire.Validate(); err != nil {
		t.Fatalf("wire = %+v: %v", got.Wire, err)
	}
}

func TestAdmitsAlwaysTheFirstJob(t *testing.T) {
	capacity := Capacity{Slots: 1}
	if !capacity.Admits(0) || capacity.Admits(1) {
		t.Fatalf("capacity = %+v", capacity)
	}
	if !(Capacity{}).Admits(0) {
		t.Fatal("an idle runner must admit its first job")
	}
	if !(Capacity{Slots: 3}).Admits(2) || (Capacity{Slots: 3}).Admits(3) {
		t.Fatal("admission must follow the slots")
	}
}
