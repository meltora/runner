package daemon

import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/example/app-runner/internal/isolation"
)

const (
	jobLimitEventDrain    = time.Second
	jobLimitEventsMaxLine = 4096
)

type jobOOMWatch struct {
	seen   atomic.Bool
	cancel context.CancelFunc
	done   sync.WaitGroup
}

func (jr *jobRunner) startJobOOMWatch(ctx context.Context) *jobOOMWatch {
	watch := &jobOOMWatch{}
	if jr.d.cfg.Isolation != "docker" {
		return watch
	}
	container := isolation.ContainerName(jr.d.runnerID, jr.job.AttemptID)
	watchCtx, cancel := context.WithCancel(ctx)
	watch.cancel = cancel
	watch.done.Add(1)
	go func() {
		defer watch.done.Done()
		watch.follow(watchCtx, container)
	}()
	return watch
}

func (w *jobOOMWatch) stop(agentFailed bool) {
	if w.cancel == nil {
		return
	}
	if agentFailed && !w.seen.Load() {
		time.Sleep(jobLimitEventDrain)
	}
	w.cancel()
	w.done.Wait()
}

func (w *jobOOMWatch) follow(ctx context.Context, container string) {
	// #nosec G204 -- executable/flags are fixed and container is a runner-derived container name passed as one argv item.
	cmd := exec.CommandContext(ctx, "docker", "events",
		"--filter", "container="+container, "--filter", "event=oom", "--format", "{{.Action}}")
	cmd.Env = isolation.DockerEnvironment()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	if err := cmd.Start(); err != nil {
		return
	}
	stopClosing := context.AfterFunc(ctx, func() { _ = out.Close() })
	defer stopClosing()
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 0, 256), jobLimitEventsMaxLine)
	for scanner.Scan() {
		if strings.TrimSpace(scanner.Text()) == "oom" {
			w.seen.Store(true)
		}
	}
	_ = cmd.Wait()
}

func (jr *jobRunner) resourceLimitFailure(oom *jobOOMWatch, directCauseKnown bool) (string, bool) {
	var oomKills, pidsHits int64
	if jr.resources != nil {
		if peak, ok := jr.resources.tracker.Result(); ok {
			oomKills, pidsHits = peak.MemoryOOMKills, peak.PIDsLimitHits
		}
	}
	memoryMB, pids := jr.d.cfg.JobMemoryMB, jr.d.cfg.JobPIDs
	switch {
	case (oom != nil && oom.seen.Load()) || oomKills > 0:
		jr.publishRunnerStatus(
			fmt.Sprintf("The job ran out of memory (limit %d MB).", memoryMB),
			"Raise \"Memory for each job\" on the runner's page.")
		return fmt.Sprintf("job_memory_limit_reached: %d MB", memoryMB), true
	case pidsHits > 0 && !directCauseKnown:
		jr.publishRunnerStatus(
			fmt.Sprintf("The job started more processes than it may (limit %d).", pids),
			"Raise \"Processes for each job\" on the runner's page.")
		return fmt.Sprintf("job_process_limit_reached: %d", pids), true
	default:
		return "", false
	}
}
