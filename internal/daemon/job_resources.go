package daemon

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/example/app-runner/internal/hostcapacity"
	"github.com/example/app-runner/internal/isolation"
)

const jobResourceSampleInterval = 10 * time.Second

type jobResources struct {
	tracker hostcapacity.PeakTracker
	current atomic.Int64
}

func (r *jobResources) memoryCurrent() int64 {
	if r == nil {
		return 0
	}
	return r.current.Load()
}

func (r *jobResources) observe(sample hostcapacity.ProcessResources) {
	r.tracker.Observe(sample)
	r.current.Store(max(sample.MemoryCurrentBytes, 0))
}

func (d *Daemon) readJobResources(ctx context.Context, attemptID string) (hostcapacity.ProcessResources, error) {
	if d.jobResourceReader != nil {
		return d.jobResourceReader(ctx, attemptID)
	}
	pid, err := isolation.ContainerPID(ctx, isolation.ContainerName(d.runnerID, attemptID))
	if err != nil {
		return hostcapacity.ProcessResources{}, err
	}
	return hostcapacity.SystemReader().ReadProcessResources(pid)
}

func (jr *jobRunner) sampleJobResourcesOnce(ctx context.Context) {
	if jr.resources == nil || (jr.d.cfg.Isolation != "docker" && jr.d.jobResourceReader == nil) {
		return
	}
	sampleCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	sample, err := jr.d.readJobResources(sampleCtx, jr.job.AttemptID)
	if err != nil {
		return
	}
	jr.resources.observe(sample)
}

func (jr *jobRunner) sampleJobResources(ctx context.Context) {
	interval := jr.d.jobResourceSampleInterval
	if interval <= 0 {
		interval = jobResourceSampleInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		jr.sampleJobResourcesOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (jr *jobRunner) logJobResourcePeak() {
	if jr.resources == nil {
		return
	}
	peak, ok := jr.resources.tracker.Result()
	if !ok {
		return
	}
	source := "sampled"
	if peak.PeakFromKernel {
		source = "memory.peak"
	}
	jr.d.logger.Info("job_resource_peak",
		"attempt_id", jr.job.AttemptID,
		"provider", jr.d.cfg.Provider,
		"job_kind", string(jr.job.Kind),
		"memory_peak_bytes", peak.MemoryPeakBytes,
		"memory_peak_source", source,
		"cpu_usage_usec", peak.CPUUsageMicros,
	)
}
