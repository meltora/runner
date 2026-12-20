package v1

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

const (
	ProtocolFeatureJobSpecAgentLimits = "job_spec_agent_limits"

	AgentLimitsMaxStepCeiling      = 12
	AgentLimitsMaxWallClockMinutes = 90
	AgentLimitsMaxRetryCeiling     = 2
)

type AgentLimits struct {
	NodeID           string `json:"node_id"`
	VisitID          string `json:"visit_id"`
	StepCeiling      int    `json:"step_ceiling"`
	StepIndex        int    `json:"step_index"`
	WallClockMinutes int    `json:"wall_clock_minutes"`
	RetryCeiling     *int   `json:"retry_ceiling,omitempty"`
}

func (limits *AgentLimits) UnmarshalJSON(data []byte) error {
	type wireAgentLimits AgentLimits
	var decoded wireAgentLimits
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return fmt.Errorf("decode agent limits: %w", err)
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return fmt.Errorf("decode agent limits: trailing JSON")
	}
	*limits = AgentLimits(decoded)
	return nil
}
