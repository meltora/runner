package previewhost

import (
	"slices"

	"github.com/example/app-runner/internal/journal"
)

type RunStateRole string

const (
	RunStateRoleGateway RunStateRole = "gateway"
	RunStateRoleService RunStateRole = "service"
	RunStateRoleApp     RunStateRole = "app"
)

type ContainerRunStatus string

const (
	ContainerRunning ContainerRunStatus = "running"
	ContainerStopped ContainerRunStatus = "stopped"
	ContainerMissing ContainerRunStatus = "missing"
	ContainerForeign ContainerRunStatus = "foreign"
	ContainerError   ContainerRunStatus = "error"
)

type ObservedContainer struct {
	Role   RunStateRole
	Status ContainerRunStatus
}

type RunStateObservation struct {
	PlanValid  bool
	Containers []ObservedContainer
}

func (o RunStateObservation) has(status ContainerRunStatus) bool {
	return slices.ContainsFunc(o.Containers, func(container ObservedContainer) bool { return container.Status == status })
}

func (o RunStateObservation) Unobservable() bool {
	return o.has(ContainerError)
}

func (o RunStateObservation) ProvesStopped() bool {
	if !o.PlanValid || len(o.Containers) == 0 {
		return false
	}
	return !slices.ContainsFunc(o.Containers, func(container ObservedContainer) bool { return container.Status != ContainerStopped })
}

func (o RunStateObservation) ShowsOwnedRunning() bool {
	return o.PlanValid && o.has(ContainerRunning) && !o.Unobservable()
}

func (o RunStateObservation) Reconciled(current journal.PreviewHostRunState) journal.PreviewHostRunState {
	switch {
	case current == journal.PreviewHostRunning && o.ProvesStopped():
		return journal.PreviewHostStopped
	case current == journal.PreviewHostStopped && o.ShowsOwnedRunning():
		return journal.PreviewHostRunning
	}
	return current
}

func (o RunStateObservation) Classification() string {
	switch {
	case !o.PlanValid:
		return "no_plan"
	case o.Unobservable():
		return "unobservable"
	case o.has(ContainerRunning):
		return "owned_running"
	case o.ProvesStopped():
		return "all_stopped"
	}
	return "incomplete"
}

func (o RunStateObservation) IncompleteRoles() []RunStateRole {
	var roles []RunStateRole
	for _, container := range o.Containers {
		if container.Status != ContainerMissing && container.Status != ContainerForeign {
			continue
		}
		if !slices.Contains(roles, container.Role) {
			roles = append(roles, container.Role)
		}
	}
	return roles
}
