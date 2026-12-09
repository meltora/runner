package previewhost

import (
	"context"
	"errors"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
)

func twoServicePlan(t *testing.T) []byte {
	t.Helper()
	content := testContent()
	content.Services = content.Services[:2]
	plan, err := NewRestartPlan(content).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func observedNames() []string {
	prefix := runStatePrefix()
	return []string{prefix + "-gateway", prefix + "-svc-db", prefix + "-svc-cache", prefix + "-app"}
}

func (h *harness) observableHost() journal.PreviewHost {
	h.t.Helper()
	host, _ := h.deployForRunState()
	host.RestartPlan = twoServicePlan(h.t)
	return host
}

func (h *harness) observe(ctx context.Context, host journal.PreviewHost) (RunStateObservation, []string) {
	h.t.Helper()
	mark := len(h.engine.Events())
	observation := h.controller.ObserveRunState(ctx, host)
	return observation, h.engine.Events()[mark:]
}

func roleStatuses(roles []RunStateRole, statuses ...ContainerRunStatus) []ObservedContainer {
	containers := make([]ObservedContainer, len(roles))
	for index, role := range roles {
		containers[index] = ObservedContainer{Role: role, Status: statuses[index]}
	}
	return containers
}

var observedRoles = []RunStateRole{RunStateRoleGateway, RunStateRoleService, RunStateRoleService, RunStateRoleApp}

func assertInspectOnly(t *testing.T, events []string) {
	t.Helper()
	for _, event := range events {
		if !strings.HasPrefix(event, "inspect ") {
			t.Fatalf("observation issued %q; events = %v", event, events)
		}
	}
}

func TestObserveRunStateInspectsGatewayPlanServicesAndAppInOrderOnly(t *testing.T) {
	h := newHarness(t)
	host := h.observableHost()
	observation, events := h.observe(context.Background(), host)
	if !slices.Equal(events, withVerb("inspect", observedNames())) {
		t.Fatalf("events = %v", events)
	}
	want := RunStateObservation{PlanValid: true, Containers: roleStatuses(observedRoles, cRun, cRun, cRun, cRun)}
	if !reflect.DeepEqual(observation, want) {
		t.Fatalf("observation = %+v", observation)
	}
}

func TestObserveRunStateClassifiesEveryContainer(t *testing.T) {
	foreignLabels := func(h *harness, name string) {
		spec := h.engine.containers[name]
		labels := maps.Clone(spec.Labels)
		labels[LabelPreviewHost] = "another-runner"
		spec.Labels = labels
		h.engine.containers[name] = spec
	}
	otherPreview := func(h *harness, name string) {
		spec := h.engine.containers[name]
		labels := maps.Clone(spec.Labels)
		labels[LabelPreviewID] = "preview-other"
		spec.Labels = labels
		h.engine.containers[name] = spec
	}
	names := observedNames()
	cases := []struct {
		name   string
		mutate func(h *harness)
		want   []ContainerRunStatus
	}{
		{"all stopped", func(h *harness) {
			for _, name := range names {
				h.engine.stopped[name] = true
			}
		}, []ContainerRunStatus{cStop, cStop, cStop, cStop}},
		{"app exited", func(h *harness) { h.engine.stopped[names[3]] = true }, []ContainerRunStatus{cRun, cRun, cRun, cStop}},
		{"app missing", func(h *harness) { delete(h.engine.containers, names[3]) }, []ContainerRunStatus{cRun, cRun, cRun, cMiss}},
		{"service of another runner", func(h *harness) { foreignLabels(h, names[1]) }, []ContainerRunStatus{cRun, cFor, cRun, cRun}},
		{"gateway of another preview", func(h *harness) { otherPreview(h, names[0]) }, []ContainerRunStatus{cFor, cRun, cRun, cRun}},
		{"service inspect error stops inspecting", func(h *harness) {
			h.engine.inspectErrs = map[string]error{names[1]: errors.New("docker daemon unavailable")}
		}, []ContainerRunStatus{cRun, cErr, cErr, cErr}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			host := h.observableHost()
			tc.mutate(h)
			observation, events := h.observe(context.Background(), host)
			assertInspectOnly(t, events)
			if !observation.PlanValid || !reflect.DeepEqual(observation.Containers, roleStatuses(observedRoles, tc.want...)) {
				t.Fatalf("observation = %+v", observation)
			}
			if tc.want[1] == cErr && !slices.Equal(events, withVerb("inspect", names[:2])) {
				t.Fatalf("inspected after an error: %v", events)
			}
		})
	}
}

func TestObserveRunStateWithoutAValidPlanMakesNoEngineCall(t *testing.T) {
	for _, plan := range [][]byte{nil, []byte(`{"schema_version":2,"services":[],"health_checks":[]}`), []byte(`{`), []byte(`null`)} {
		h := newHarness(t)
		host, _ := h.deployForRunState()
		host.RestartPlan = plan
		observation, events := h.observe(context.Background(), host)
		if len(events) != 0 {
			t.Fatalf("plan %q issued %v", plan, events)
		}
		if observation.PlanValid || len(observation.Containers) != 0 || observation.Classification() != "no_plan" {
			t.Fatalf("plan %q observation = %+v", plan, observation)
		}
	}
}

func TestObserveRunStateTimeoutMarksTheContainerAndStopsInspecting(t *testing.T) {
	h := newHarness(t)
	host := h.observableHost()
	names := observedNames()
	h.engine.inspectFn = func(ctx context.Context, name string) error {
		if name != names[1] {
			return nil
		}
		<-ctx.Done()
		return ctx.Err()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	observation, events := h.observe(ctx, host)
	if !slices.Equal(events, withVerb("inspect", names[:2])) {
		t.Fatalf("events = %v", events)
	}
	if !reflect.DeepEqual(observation.Containers, roleStatuses(observedRoles, cRun, cErr, cErr, cErr)) {
		t.Fatalf("observation = %+v", observation)
	}
	if observation.Reconciled(journal.PreviewHostRunning) != journal.PreviewHostRunning ||
		observation.Reconciled(journal.PreviewHostStopped) != journal.PreviewHostStopped {
		t.Fatal("a timed out observation changed the run state")
	}
}

func TestObserveRunStateInspectsOnlyDerivedNames(t *testing.T) {
	h := newHarness(t)
	host := h.observableHost()
	for _, name := range observedNames() {
		h.engine.stopped[name] = true
	}
	foreign := observedNames()[3]
	spec := h.engine.containers[foreign]
	spec.Labels = map[string]string{LabelPreviewHost: "another-runner", LabelPreviewID: testPreviewID}
	h.engine.containers[foreign] = spec
	h.engine.stopped[foreign] = false
	observation, events := h.observe(context.Background(), host)
	assertInspectOnly(t, events)
	for _, event := range events {
		if !slices.Contains(observedNames(), strings.TrimPrefix(event, "inspect ")) {
			t.Fatalf("inspected a name that is not derived: %q", event)
		}
	}
	if observation.Reconciled(journal.PreviewHostRunning) != journal.PreviewHostRunning {
		t.Fatal("a foreign container proved stopped")
	}
	if observation.Reconciled(journal.PreviewHostStopped) != journal.PreviewHostStopped {
		t.Fatal("a running foreign container moved the row to running")
	}
	if running, _ := h.engine.Running(context.Background(), foreign); !running {
		t.Fatal("the foreign container was stopped")
	}
}

func TestObservedStoppedPreviewIsRemovedCompletelyByRecover(t *testing.T) {
	h := newHarness(t)
	host := h.observableHost()
	for _, name := range runStateNames() {
		h.engine.stopped[name] = true
	}
	if observation, _ := h.observe(context.Background(), host); !observation.ProvesStopped() {
		t.Fatalf("observation = %+v", observation)
	}
	if err := h.controller.Recover(context.Background(), host); err != nil {
		t.Fatal(err)
	}
	if remaining := h.live(); !remaining.Empty() {
		t.Fatalf("recover left %+v", remaining)
	}
	if _, err := os.Stat(h.controller.previewDir(testPreviewID)); !os.IsNotExist(err) {
		t.Fatalf("workspace after recover: %v", err)
	}
}

func TestLifecycleAfterAnUncorrectedRebootStopsNothingAndStartsEverything(t *testing.T) {
	h := newHarness(t)
	host, _ := h.deployForRunState()
	for _, name := range runStateNames() {
		h.engine.stopped[name] = true
	}
	mark := len(h.engine.Events())
	stopped := h.runState(v1.PreviewLifecycleStop, host)
	if stopped.Outcome.Kind != v1.PreviewLifecycleSucceeded || stopped.RunState != journal.PreviewHostStopped {
		t.Fatalf("stop = %+v", stopped)
	}
	if stops := eventsSince(h, mark, "stop"); len(stops) != 0 {
		t.Fatalf("stop of exited containers issued %v", stops)
	}
	mark = len(h.engine.Events())
	started := h.runState(v1.PreviewLifecycleStart, host)
	if started.Outcome.Kind != v1.PreviewLifecycleSucceeded || started.Outcome.ResourceState == nil ||
		len(started.Outcome.ResourceState.Checks) != 2 {
		t.Fatalf("start = %+v", started)
	}
	if starts := eventsSince(h, mark, "start"); !slices.Equal(starts, withVerb("start", runStateNames())) {
		t.Fatalf("starts = %v", starts)
	}
}
