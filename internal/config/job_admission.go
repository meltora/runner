package config

import (
	"errors"
	"fmt"
	"strconv"

	"gopkg.in/yaml.v3"
)

const (
	MinMaxJobs                    = 1
	MaxMaxJobs                    = 1024
	DefaultJobMemoryReservationMB = 2048
	MinJobMemoryReservationMB     = 1024
	MaxJobMemoryReservationMB     = 1 << 20
	DefaultJobCPUReservation      = 1.0
	MinJobCPUReservation          = 0.5
	MaxJobCPUReservation          = 64.0
	MaxHostMemoryReserveMB        = 1 << 23
)

var errMaxJobs = fmt.Errorf("max_jobs must be a whole number from %d to %d", MinMaxJobs, MaxMaxJobs)

type MaxJobs int

func (m *MaxJobs) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!int" {
		return errMaxJobs
	}
	value, err := strconv.Atoi(node.Value)
	if err != nil || value < MinMaxJobs || value > MaxMaxJobs {
		return errMaxJobs
	}
	*m = MaxJobs(value)
	return nil
}

type JobAdmissionConfig struct {
	MaxJobs                *MaxJobs `yaml:"max_jobs,omitempty"`
	JobMemoryReservationMB int      `yaml:"job_memory_reservation_mb,omitempty"`
	JobCPUReservation      float64  `yaml:"job_cpu_reservation,omitempty"`
	HostMemoryReserveMB    int      `yaml:"host_memory_reserve_mb,omitempty"`
}

func (c JobAdmissionConfig) Validate() error {
	if c.MaxJobs != nil && (*c.MaxJobs < MinMaxJobs || *c.MaxJobs > MaxMaxJobs) {
		return errMaxJobs
	}
	if c.JobMemoryReservationMB != 0 && (c.JobMemoryReservationMB < MinJobMemoryReservationMB || c.JobMemoryReservationMB > MaxJobMemoryReservationMB) {
		return fmt.Errorf("job_memory_reservation_mb must be from %d to %d", MinJobMemoryReservationMB, MaxJobMemoryReservationMB)
	}
	if c.JobCPUReservation != 0 && (c.JobCPUReservation < MinJobCPUReservation || c.JobCPUReservation > MaxJobCPUReservation) {
		return fmt.Errorf("job_cpu_reservation must be from %g to %g", MinJobCPUReservation, MaxJobCPUReservation)
	}
	if c.HostMemoryReserveMB < 0 || c.HostMemoryReserveMB > MaxHostMemoryReserveMB {
		return errors.New("host_memory_reserve_mb must be from 0 to 8388608")
	}
	return nil
}

func (c JobAdmissionConfig) OwnerCap() *int {
	if c.MaxJobs == nil {
		return nil
	}
	value := int(*c.MaxJobs)
	return &value
}

func (c JobAdmissionConfig) JobMemoryReservationBytes() int64 {
	if c.JobMemoryReservationMB == 0 {
		return int64(DefaultJobMemoryReservationMB) << 20
	}
	return int64(c.JobMemoryReservationMB) << 20
}

func (c JobAdmissionConfig) JobCPUReservationMilli() int {
	if c.JobCPUReservation == 0 {
		return int(DefaultJobCPUReservation * 1000)
	}
	return int(c.JobCPUReservation * 1000)
}

func (c JobAdmissionConfig) HostMemoryReserveBytes() int64 {
	return int64(c.HostMemoryReserveMB) << 20
}

func (c JobAdmissionConfig) clone() JobAdmissionConfig {
	out := c
	if c.MaxJobs != nil {
		value := *c.MaxJobs
		out.MaxJobs = &value
	}
	return out
}
