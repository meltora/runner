package daemon

import (
	"fmt"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func (jr *jobRunner) startWallClockDeadline() func() {
	limits := jr.job.AgentLimits
	if limits == nil || limits.WallClockMinutes <= 0 {
		return func() {}
	}
	minutes := limits.WallClockMinutes
	timer := time.AfterFunc(time.Duration(minutes)*time.Minute, func() {
		jr.enforceWallClockDeadline(minutes)
	})
	return func() { timer.Stop() }
}

func (jr *jobRunner) enforceWallClockDeadline(minutes int) {
	jr.procMu.Lock()
	if jr.wallClockFailure != nil {
		jr.procMu.Unlock()
		return
	}
	jr.wallClockFailure = &tokenBudgetFailure{
		code:    v1.JobFailureAgentWallClockLimit,
		message: fmt.Sprintf("%s: %d minutes", v1.JobFailureAgentWallClockLimit, minutes),
	}
	proc := jr.proc
	jr.procMu.Unlock()
	jr.logger.Warn("stopping provider at wall-clock limit", "failure_code", string(v1.JobFailureAgentWallClockLimit), "wall_clock_minutes", minutes)
	if proc != nil {
		_ = proc.Kill()
	}
}

func (jr *jobRunner) publishWallClockStatus() {
	limits := jr.job.AgentLimits
	if limits == nil || limits.WallClockMinutes <= 0 {
		return
	}
	jr.publishRunnerStatus(
		fmt.Sprintf("The agent reached its time limit (%d minutes).", limits.WallClockMinutes),
		"Raise \"Wall-clock minutes\" on this step of the workflow.")
}

func (jr *jobRunner) currentWallClockFailure() (tokenBudgetFailure, bool) {
	jr.procMu.Lock()
	defer jr.procMu.Unlock()
	if jr.wallClockFailure == nil {
		return tokenBudgetFailure{}, false
	}
	return *jr.wallClockFailure, true
}
