package previewhost

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/validation"
)

const RestartPlanSchemaVersion = 1

type RestartPlan struct {
	SchemaVersion int                                `json:"schema_version"`
	Services      []RestartPlanService               `json:"services"`
	HealthChecks  []v1.PreviewBlueprintHealthCheckV1 `json:"health_checks"`
}

type RestartPlanService struct {
	Name   string                              `json:"name"`
	Health *v1.PreviewBlueprintServiceHealthV1 `json:"health,omitempty"`
}

func NewRestartPlan(content v1.PreviewBlueprintContentV1) RestartPlan {
	services := make([]RestartPlanService, 0, len(content.Services))
	for _, service := range content.Services {
		planned := RestartPlanService{Name: service.Name}
		if service.Health != nil {
			planned.Health = &v1.PreviewBlueprintServiceHealthV1{
				Command:         slices.Clone(service.Health.Command),
				IntervalSeconds: service.Health.IntervalSeconds,
			}
		}
		services = append(services, planned)
	}
	return RestartPlan{
		SchemaVersion: RestartPlanSchemaVersion,
		Services:      services,
		HealthChecks:  slices.Clone(content.App.HealthChecks),
	}
}

func (plan RestartPlan) Validate() error {
	if plan.SchemaVersion != RestartPlanSchemaVersion {
		return fmt.Errorf("restart plan schema version %d is not supported", plan.SchemaVersion)
	}
	if plan.Services == nil {
		return errors.New("restart plan services are required")
	}
	names := make([]string, len(plan.Services))
	for index, service := range plan.Services {
		names[index] = service.Name
		if service.Health != nil {
			if err := validation.PreviewRestartPlanServiceHealth(*service.Health); err != nil {
				return fmt.Errorf("restart plan service %d health: %w", index, err)
			}
		}
	}
	if err := validation.PreviewRestartPlanServiceNames(names); err != nil {
		return fmt.Errorf("restart plan services: %w", err)
	}
	if err := validation.PreviewRestartPlanHealthChecks(plan.HealthChecks); err != nil {
		return fmt.Errorf("restart plan health checks: %w", err)
	}
	return nil
}

func (plan RestartPlan) Marshal() ([]byte, error) {
	if err := plan.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(plan)
}

func ParseRestartPlan(raw []byte) (RestartPlan, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var plan *RestartPlan
	if err := decoder.Decode(&plan); err != nil {
		return RestartPlan{}, fmt.Errorf("decode restart plan: %w", err)
	}
	if plan == nil {
		return RestartPlan{}, errors.New("restart plan is null")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return RestartPlan{}, errors.New("restart plan has trailing data")
	}
	if err := plan.Validate(); err != nil {
		return RestartPlan{}, err
	}
	return *plan, nil
}
