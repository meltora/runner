package daemon

import (
	"runtime"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/hostcapacity"
	"github.com/example/app-runner/internal/isolation"
)

var readSystemJobHost = func() (hostcapacity.Host, error) {
	return hostcapacity.SystemReader().ReadHost()
}

func (d *Daemon) readJobHost() (hostcapacity.Host, error) {
	if d.jobHostReader != nil {
		return d.jobHostReader()
	}
	return readSystemJobHost()
}

func (d *Daemon) jobLoginCapped() bool {
	if d.jobLoginCapProbe != nil {
		return d.jobLoginCapProbe()
	}
	d.hotMu.RLock()
	provider := d.cfg.Provider
	d.hotMu.RUnlock()
	if !d.providerSubscriptionConfigured(provider) {
		return false
	}
	if provider != "claude" {
		return true
	}
	status, err := isolation.HostClaudeLogin(d.agentEnvironment(provider))
	return err != nil || status.Source == isolation.ClaudeLoginKeychain ||
		(status.Source == isolation.ClaudeLoginFile && status.HasRefresh)
}

func (d *Daemon) jobAdmissionPolicy() hostcapacity.Policy {
	d.hotMu.RLock()
	admission := d.cfg.JobAdmissionConfig
	d.hotMu.RUnlock()
	policy := hostcapacity.Policy{
		MemoryPerJobBytes:        admission.JobMemoryReservationBytes(),
		CPUMilliPerJob:           admission.JobCPUReservationMilli(),
		HostReserveOverrideBytes: admission.HostMemoryReserveBytes(),
		OwnerCap:                 admission.OwnerCap(),
		LoginCapped:              d.jobLoginCapped(),
	}
	if d.previewHostController != nil {
		policy.PreviewBudgetBytes = int64(d.previewHostMemoryBudgetMB()) << 20
	}
	return policy
}

func (d *Daemon) jobMemoryReservationMB() int {
	d.hotMu.RLock()
	defer d.hotMu.RUnlock()
	return int(d.cfg.JobMemoryReservationBytes() >> 20)
}

func (d *Daemon) jobOccupancyLocked() []int64 {
	usage := make([]int64, 0, len(d.activeJobs)+2)
	for _, jr := range d.activeJobs {
		usage = append(usage, jr.resources.memoryCurrent())
	}
	if d.agentConfigScanCancel != nil {
		usage = append(usage, 0)
	}
	if d.workIntakeProposalActive {
		usage = append(usage, 0)
	}
	return usage
}

func (d *Daemon) jobCapacityLocked() (hostcapacity.Capacity, int) {
	return d.jobCapacityForPolicyLocked(d.jobAdmissionPolicy())
}

func (d *Daemon) jobCapacityForPolicyLocked(policy hostcapacity.Policy) (hostcapacity.Capacity, int) {
	host := d.readJobHostLocked()
	usage := d.jobOccupancyLocked()
	return hostcapacity.Compute(host, policy, usage), len(usage)
}

func (d *Daemon) readJobHostLocked() hostcapacity.Host {
	host, err := d.readJobHost()
	if err != nil {
		d.logger.Debug("read host capacity; advertising one job", "err", err)
		host = hostcapacity.Host{CPUs: 1, MemorySource: hostcapacity.MemoryUnreadable}
	}
	d.noteHostMemorySourceLocked(host.MemorySource)
	return host
}

func (d *Daemon) recordHostMemorySourceAtStart() {
	d.jobMu.Lock()
	defer d.jobMu.Unlock()
	d.readJobHostLocked()
}

func (d *Daemon) noteHostMemorySourceLocked(source hostcapacity.MemorySource) {
	if source == "" || source == d.hostMemorySource {
		return
	}
	d.hostMemorySource = source
	if problem := hostcapacity.MemorySourceProblem(source, runtime.GOOS); problem != "" {
		d.logger.Warn("host memory", "source", string(source), "detail", problem)
	} else {
		d.logger.Info("host memory", "source", string(source))
	}
	if err := hostcapacity.RecordMemorySource(d.cfg.StateDir, source); err != nil {
		d.logger.Warn("record host memory source", "err", err)
	}
}

func (d *Daemon) admitsJobLocked() bool {
	capacity, occupied := d.jobCapacityLocked()
	return capacity.Admits(occupied)
}

func (d *Daemon) admitsStartJobLocked() bool {
	policy := d.jobAdmissionPolicy()
	capacity, occupied := d.jobCapacityForPolicyLocked(policy)
	if capacity.Admits(occupied) {
		return true
	}
	return len(d.activeJobs) < d.advertisedJobSlots && occupied < policy.HardLimit()
}

func (d *Daemon) recordAdvertisedJobSlots(payload v1.HeartbeatPayload) {
	d.jobMu.Lock()
	d.advertisedJobSlots = payload.JobSlots
	d.jobMu.Unlock()
}
