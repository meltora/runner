package previewhost

import (
	"context"
	"errors"

	"github.com/example/app-runner/internal/journal"
)

func (d *Docker) ObserveRunState(ctx context.Context, host journal.PreviewHost) RunStateObservation {
	plan, err := ParseRestartPlan(host.RestartPlan)
	if err != nil {
		return RunStateObservation{}
	}
	names := d.restartContainerNames(host.PreviewID, plan)
	containers := make([]ObservedContainer, len(names))
	failed := false
	for index, name := range names {
		containers[index].Role = runStateRole(index, len(names))
		if failed {
			containers[index].Status = ContainerError
			continue
		}
		containers[index].Status = d.observeContainer(ctx, host.PreviewID, name)
		failed = containers[index].Status == ContainerError
	}
	return RunStateObservation{PlanValid: true, Containers: containers}
}

func runStateRole(index, count int) RunStateRole {
	switch index {
	case 0:
		return RunStateRoleGateway
	case count - 1:
		return RunStateRoleApp
	}
	return RunStateRoleService
}

func (d *Docker) observeContainer(ctx context.Context, previewID, name string) ContainerRunStatus {
	state, err := d.engine.InspectContainer(ctx, name)
	switch {
	case errors.Is(err, ErrContainerMissing) && ctx.Err() == nil:
		return ContainerMissing
	case err != nil:
		return ContainerError
	case !d.ownsContainer(state, previewID):
		return ContainerForeign
	case state.Running:
		return ContainerRunning
	}
	return ContainerStopped
}
