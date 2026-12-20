package validation

import (
	"fmt"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func AgentLimits(limits v1.AgentLimits) error {
	if err := ID("agent_limits.node_id", limits.NodeID); err != nil {
		return err
	}
	if err := ID("agent_limits.visit_id", limits.VisitID); err != nil {
		return err
	}
	if limits.StepCeiling < 1 || limits.StepCeiling > v1.AgentLimitsMaxStepCeiling {
		return fmt.Errorf("agent_limits step_ceiling is out of range")
	}
	if limits.StepIndex < 1 {
		return fmt.Errorf("agent_limits step_index is out of range")
	}
	if limits.WallClockMinutes < 1 || limits.WallClockMinutes > v1.AgentLimitsMaxWallClockMinutes {
		return fmt.Errorf("agent_limits wall_clock_minutes is out of range")
	}
	if limits.RetryCeiling != nil && (*limits.RetryCeiling < 0 || *limits.RetryCeiling > v1.AgentLimitsMaxRetryCeiling) {
		return fmt.Errorf("agent_limits retry_ceiling is out of range")
	}
	return nil
}
