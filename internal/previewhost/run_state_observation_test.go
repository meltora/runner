package previewhost

import (
	"slices"
	"testing"

	"github.com/example/app-runner/internal/journal"
)

func observed(statuses ...ContainerRunStatus) RunStateObservation {
	containers := make([]ObservedContainer, len(statuses))
	for index, status := range statuses {
		role := RunStateRoleService
		switch index {
		case 0:
			role = RunStateRoleGateway
		case len(statuses) - 1:
			role = RunStateRoleApp
		}
		containers[index] = ObservedContainer{Role: role, Status: status}
	}
	return RunStateObservation{PlanValid: true, Containers: containers}
}

const (
	cRun  = ContainerRunning
	cStop = ContainerStopped
	cMiss = ContainerMissing
	cFor  = ContainerForeign
	cErr  = ContainerError
)

func TestRunStateObservationFromJournalRunning(t *testing.T) {
	cases := []struct {
		name        string
		observation RunStateObservation
		want        journal.PreviewHostRunState
		class       string
	}{
		{"1 all running", observed(cRun, cRun, cRun, cRun), journal.PreviewHostRunning, "owned_running"},
		{"2 all stopped", observed(cStop, cStop, cStop, cStop), journal.PreviewHostStopped, "all_stopped"},
		{"3 partial app exited", observed(cRun, cRun, cRun, cStop), journal.PreviewHostRunning, "owned_running"},
		{"4 one service missing", observed(cStop, cMiss, cStop, cStop), journal.PreviewHostRunning, "incomplete"},
		{"5 all missing", observed(cMiss, cMiss, cMiss, cMiss), journal.PreviewHostRunning, "incomplete"},
		{"6 one foreign", observed(cStop, cStop, cFor, cStop), journal.PreviewHostRunning, "incomplete"},
		{"7 one error", observed(cStop, cErr, cStop, cStop), journal.PreviewHostRunning, "unobservable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.observation.Reconciled(journal.PreviewHostRunning); got != tc.want {
				t.Fatalf("Reconciled(running) = %q, want %q", got, tc.want)
			}
			if got := tc.observation.Classification(); got != tc.class {
				t.Fatalf("Classification = %q, want %q", got, tc.class)
			}
		})
	}
}

func TestRunStateObservationFromJournalStopped(t *testing.T) {
	cases := []struct {
		name        string
		observation RunStateObservation
		want        journal.PreviewHostRunState
	}{
		{"1 all running", observed(cRun, cRun, cRun), journal.PreviewHostRunning},
		{"2 partial one owned running", observed(cStop, cRun, cStop), journal.PreviewHostRunning},
		{"3 all stopped", observed(cStop, cStop, cStop), journal.PreviewHostStopped},
		{"4 one missing none running", observed(cStop, cMiss, cStop), journal.PreviewHostStopped},
		{"5 all missing", observed(cMiss, cMiss, cMiss), journal.PreviewHostStopped},
		{"6 foreign running owned stopped", observed(cFor, cStop, cStop), journal.PreviewHostStopped},
		{"7 owned running and foreign", observed(cFor, cRun, cStop), journal.PreviewHostRunning},
		{"8 owned running and error", observed(cRun, cErr, cStop), journal.PreviewHostStopped},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.observation.Reconciled(journal.PreviewHostStopped); got != tc.want {
				t.Fatalf("Reconciled(stopped) = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRunStateObservationNeedsAValidPlanAndContainers(t *testing.T) {
	noPlan := RunStateObservation{}
	for _, current := range []journal.PreviewHostRunState{journal.PreviewHostRunning, journal.PreviewHostStopped} {
		if got := noPlan.Reconciled(current); got != current {
			t.Fatalf("no plan Reconciled(%q) = %q", current, got)
		}
	}
	if noPlan.Classification() != "no_plan" || noPlan.ProvesStopped() || noPlan.ShowsOwnedRunning() {
		t.Fatalf("no plan observation = %+v", noPlan)
	}
	empty := RunStateObservation{PlanValid: true}
	if empty.ProvesStopped() || empty.ShowsOwnedRunning() {
		t.Fatal("an observation without containers proved a run state")
	}
	stopped := observed(cStop, cStop)
	stopped.PlanValid = false
	if stopped.ProvesStopped() {
		t.Fatal("an observation without a valid plan proved stopped")
	}
	if got := observed(cStop, cStop).Reconciled(""); got != "" {
		t.Fatalf("Reconciled of an unknown run state = %q", got)
	}
}

func TestRunStateObservationNamesIncompleteRolesOnly(t *testing.T) {
	observation := observed(cMiss, cStop, cFor, cRun)
	if roles := observation.IncompleteRoles(); !slices.Equal(roles, []RunStateRole{RunStateRoleGateway, RunStateRoleService}) {
		t.Fatalf("IncompleteRoles = %v", roles)
	}
	if !observation.ShowsOwnedRunning() || observation.Unobservable() {
		t.Fatalf("observation = %+v", observation)
	}
	if !observed(cRun, cErr).Unobservable() {
		t.Fatal("an inspect error was not unobservable")
	}
}
