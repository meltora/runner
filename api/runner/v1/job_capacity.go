package v1

import (
	"bytes"
	"encoding/json"
	"fmt"
)

type JobCapacityLimitedBy string

const (
	JobCapacityLimitedByMemory   JobCapacityLimitedBy = "memory"
	JobCapacityLimitedByCPU      JobCapacityLimitedBy = "cpu"
	JobCapacityLimitedByOwnerCap JobCapacityLimitedBy = "owner_cap"
	JobCapacityLimitedByLogin    JobCapacityLimitedBy = "login"
	JobCapacityLimitedByMinimum  JobCapacityLimitedBy = "minimum"
)

const (
	JobCapacityMaxBytes         int64 = 1 << 53
	JobCapacityMaxCPUs                = 4096
	JobCapacityMinCPUMilli            = 100
	JobCapacityMaxCPUMilli            = 64000
	JobCapacityMaxOwnerCap            = 1024
	jobCapacityRequiredKeyCount       = 7
)

type JobCapacity struct {
	LimitedBy            JobCapacityLimitedBy `json:"limited_by"`
	MemoryAvailableBytes int64                `json:"memory_available_bytes"`
	MemoryPerJobBytes    int64                `json:"memory_per_job_bytes"`
	HostReserveBytes     int64                `json:"host_reserve_bytes"`
	CPUs                 int                  `json:"cpus"`
	CPUsPerJobMilli      int                  `json:"cpus_per_job_milli"`
	OwnerCap             *int                 `json:"owner_cap"`
}

type jobCapacityFields JobCapacity

func (c *JobCapacity) UnmarshalJSON(raw []byte) error {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		return fmt.Errorf("job_capacity must be an object: %w", err)
	}
	for _, key := range []string{
		"limited_by", "memory_available_bytes", "memory_per_job_bytes", "host_reserve_bytes",
		"cpus", "cpus_per_job_milli", "owner_cap",
	} {
		if _, ok := keys[key]; !ok {
			return fmt.Errorf("job_capacity.%s is required", key)
		}
	}
	if len(keys) != jobCapacityRequiredKeyCount {
		return fmt.Errorf("job_capacity has an unknown key")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var fields jobCapacityFields
	if err := decoder.Decode(&fields); err != nil {
		return fmt.Errorf("job_capacity: %w", err)
	}
	*c = JobCapacity(fields)
	return nil
}

func (c JobCapacity) Validate() error {
	switch c.LimitedBy {
	case JobCapacityLimitedByMemory, JobCapacityLimitedByCPU, JobCapacityLimitedByOwnerCap,
		JobCapacityLimitedByLogin, JobCapacityLimitedByMinimum:
	default:
		return fmt.Errorf("job_capacity.limited_by %q is not supported", c.LimitedBy)
	}
	for name, value := range map[string]int64{
		"memory_available_bytes": c.MemoryAvailableBytes,
		"memory_per_job_bytes":   c.MemoryPerJobBytes,
		"host_reserve_bytes":     c.HostReserveBytes,
	} {
		if value < 0 || value > JobCapacityMaxBytes {
			return fmt.Errorf("job_capacity.%s is out of range", name)
		}
	}
	if c.CPUs < 1 || c.CPUs > JobCapacityMaxCPUs {
		return fmt.Errorf("job_capacity.cpus is out of range")
	}
	if c.CPUsPerJobMilli < JobCapacityMinCPUMilli || c.CPUsPerJobMilli > JobCapacityMaxCPUMilli {
		return fmt.Errorf("job_capacity.cpus_per_job_milli is out of range")
	}
	if c.OwnerCap != nil && (*c.OwnerCap < 1 || *c.OwnerCap > JobCapacityMaxOwnerCap) {
		return fmt.Errorf("job_capacity.owner_cap is out of range")
	}
	return nil
}
