package previewhost

import (
	"context"
	"errors"
	"net"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
)

func runStatePrefix() string {
	return ResourcePrefix(testRunnerID, testPreviewID)
}

func runStateNames() []string {
	prefix := runStatePrefix()
	return []string{
		prefix + "-gateway", prefix + "-svc-db", prefix + "-svc-cache", prefix + "-svc-mail", prefix + "-svc-search", prefix + "-app",
	}
}

func (h *harness) deployForRunState() (journal.PreviewHost, v1.PreviewDeployOperation) {
	h.t.Helper()
	operation := testOperation()
	if outcome := h.deploy(context.Background(), testContent(), operation); outcome.Kind != v1.PreviewDeployDeployed {
		h.t.Fatalf("deploy outcome = %+v", outcome)
	}
	plan, err := NewRestartPlan(testContent()).Marshal()
	if err != nil {
		h.t.Fatal(err)
	}
	host := testHost(operation.ExpiresAt)
	host.RestartPlan = plan
	return host, operation
}

func (h *harness) runState(action v1.PreviewLifecycleAction, host journal.PreviewHost) LifecycleResult {
	h.t.Helper()
	return h.controller.ApplyLifecycle(context.Background(), LifecycleRequest{
		Operation: lifecycleOperation(action, host.ExpiresAt, nil), Host: host,
	})
}

func eventsSince(h *harness, mark int, verbs ...string) []string {
	var selected []string
	for _, event := range h.engine.Events()[mark:] {
		for _, verb := range verbs {
			if strings.HasPrefix(event, verb+" ") {
				selected = append(selected, event)
			}
		}
	}
	return selected
}

func withVerb(verb string, names []string) []string {
	events := make([]string, len(names))
	for index, name := range names {
		events[index] = verb + " " + name
	}
	return events
}

func TestStopStopsAppThenServicesInReverseThenGatewayAndKeepsEveryObject(t *testing.T) {
	h := newHarness(t)
	host, _ := h.deployForRunState()
	before := h.live()
	networks := h.engine.Networks()
	mark := len(h.engine.Events())
	result := h.runState(v1.PreviewLifecycleStop, host)
	if result.Outcome.Kind != v1.PreviewLifecycleSucceeded || result.Outcome.ResourceState == nil ||
		!reflect.DeepEqual(*result.Outcome.ResourceState, v1.PreviewLifecycleResourceState{Kind: v1.PreviewLifecycleResourceStopped}) {
		t.Fatalf("outcome = %+v", result.Outcome)
	}
	if result.RunState != journal.PreviewHostStopped {
		t.Fatalf("run state = %q", result.RunState)
	}
	names := runStateNames()
	slices.Reverse(names)
	if stops := eventsSince(h, mark, "stop"); !slices.Equal(stops, withVerb("stop", names)) {
		t.Fatalf("stops = %v", stops)
	}
	if other := eventsSince(h, mark, "start", "remove", "detached", "once", "rmnet"); len(other) != 0 {
		t.Fatalf("stop touched more than stop: %v", other)
	}
	if after := h.live(); !reflect.DeepEqual(after, before) {
		t.Fatalf("objects after stop = %+v, before = %+v", after, before)
	}
	if !reflect.DeepEqual(h.engine.Networks(), networks) {
		t.Fatal("stop changed the preview networks")
	}
	for _, name := range runStateNames() {
		if running, _ := h.engine.Running(context.Background(), name); running {
			t.Fatalf("%s is still running", name)
		}
	}
}

func TestStopSkipsContainersThatAreAlreadyStopped(t *testing.T) {
	h := newHarness(t)
	host, _ := h.deployForRunState()
	h.engine.stopped[runStatePrefix()+"-app"] = true
	mark := len(h.engine.Events())
	if result := h.runState(v1.PreviewLifecycleStop, host); result.Outcome.Kind != v1.PreviewLifecycleSucceeded {
		t.Fatalf("outcome = %+v", result.Outcome)
	}
	if stops := eventsSince(h, mark, "stop"); slices.Contains(stops, "stop "+runStatePrefix()+"-app") || len(stops) != 5 {
		t.Fatalf("stops = %v", stops)
	}
}

func TestStartStartsGatewayServicesThenAppAndReportsSortedChecks(t *testing.T) {
	h := newHarness(t)
	host, _ := h.deployForRunState()
	created := len(h.engine.Created())
	if result := h.runState(v1.PreviewLifecycleStop, host); result.Outcome.Kind != v1.PreviewLifecycleSucceeded {
		t.Fatalf("stop = %+v", result.Outcome)
	}
	mark := len(h.engine.Events())
	received := time.Now().UTC()
	result := h.runState(v1.PreviewLifecycleStart, host)
	finished := time.Now().UTC()
	if result.Outcome.Kind != v1.PreviewLifecycleSucceeded || result.RunState != journal.PreviewHostRunning {
		t.Fatalf("outcome = %+v run state = %q", result.Outcome, result.RunState)
	}
	state := result.Outcome.ResourceState
	if state == nil || state.Kind != v1.PreviewLifecycleResourceStarted || state.Blueprint != nil || state.ExpiresAt != nil ||
		len(state.CommitSet) != 0 || state.Disposition != "" || len(state.Checks) != 2 {
		t.Fatalf("state = %+v", state)
	}
	for index, id := range []string{"api", "root"} {
		check := state.Checks[index]
		if check.CheckID != id || check.Status != v1.PreviewLifecycleStartCheckPassed ||
			!check.ObservedAt.Equal(check.ObservedAt.Truncate(time.Millisecond)) ||
			check.ObservedAt.Before(received.Truncate(time.Millisecond)) || check.ObservedAt.After(finished) {
			t.Fatalf("check %d = %+v", index, check)
		}
	}
	prefix := runStatePrefix()
	want := []string{
		"start " + prefix + "-gateway", "start " + prefix + "-svc-db", "exec " + fakeContainerID(prefix+"-svc-db") + " pg_isready -U preview",
		"start " + prefix + "-svc-cache", "start " + prefix + "-svc-mail", "start " + prefix + "-svc-search", "start " + prefix + "-app",
	}
	if got := eventsSince(h, mark, "start", "exec"); !slices.Equal(got, want) {
		t.Fatalf("start events = %v", got)
	}
	if other := eventsSince(h, mark, "detached", "once", "remove", "pull", "rmnet"); len(other) != 0 || len(h.engine.Created()) != created {
		t.Fatalf("start created or removed objects: %v", other)
	}
	for _, name := range runStateNames() {
		if running, _ := h.engine.Running(context.Background(), name); !running {
			t.Fatalf("%s is not running", name)
		}
	}
}

func TestStartOfARunningPreviewReprobesWithFreshChecks(t *testing.T) {
	h := newHarness(t)
	host, _ := h.deployForRunState()
	first := h.runState(v1.PreviewLifecycleStart, host)
	time.Sleep(2 * time.Millisecond)
	second := h.runState(v1.PreviewLifecycleStart, host)
	for _, result := range []LifecycleResult{first, second} {
		if result.Outcome.Kind != v1.PreviewLifecycleSucceeded || len(result.Outcome.ResourceState.Checks) != 2 {
			t.Fatalf("outcome = %+v", result.Outcome)
		}
	}
	if !second.Outcome.ResourceState.Checks[0].ObservedAt.After(first.Outcome.ResourceState.Checks[0].ObservedAt) {
		t.Fatalf("second start reused old checks: %+v %+v", first.Outcome.ResourceState.Checks, second.Outcome.ResourceState.Checks)
	}
}

func TestStartReportsAFailingCheckAsFailedWithoutTearingDown(t *testing.T) {
	h := newHarness(t)
	h.cfg.PhaseTimeouts[v1.PreviewDeployPhaseHealth] = 150 * time.Millisecond
	host, _ := h.deployForRunState()
	h.status["/"].Store(500)
	mark := len(h.engine.Events())
	result := h.runState(v1.PreviewLifecycleStart, host)
	if result.Outcome.Kind != v1.PreviewLifecycleSucceeded || result.RunState != journal.PreviewHostRunning {
		t.Fatalf("outcome = %+v", result.Outcome)
	}
	checks := result.Outcome.ResourceState.Checks
	if len(checks) != 2 || checks[0].CheckID != "api" || checks[0].Status != v1.PreviewLifecycleStartCheckPassed ||
		checks[1].CheckID != "root" || checks[1].Status != v1.PreviewLifecycleStartCheckFailed {
		t.Fatalf("checks = %+v", checks)
	}
	if removed := eventsSince(h, mark, "remove", "stop"); len(removed) != 0 {
		t.Fatalf("failed check tore down: %v", removed)
	}
}

func TestStartReportsEveryCheckFailedWhenTheAppIsDownOrUnreachable(t *testing.T) {
	cases := map[string]func(h *harness){
		"app exits": func(h *harness) {
			h.status["/"].Store(502)
			h.status["/api/health"].Store(502)
		},
		"transport error": func(h *harness) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				h.t.Fatal(err)
			}
			_, port, _ := net.SplitHostPort(listener.Addr().String())
			_ = listener.Close()
			h.engine.hostPort, _ = strconv.Atoi(port)
		},
		"no host port": func(h *harness) {
			h.engine.mu.Lock()
			spec := h.engine.containers[runStatePrefix()+"-gateway"]
			spec.PublishPort = 0
			h.engine.containers[runStatePrefix()+"-gateway"] = spec
			h.engine.mu.Unlock()
		},
	}
	for name, breakApp := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.cfg.PhaseTimeouts[v1.PreviewDeployPhaseHealth] = 100 * time.Millisecond
			host, _ := h.deployForRunState()
			breakApp(h)
			started := time.Now().UTC().Truncate(time.Millisecond)
			result := h.runState(v1.PreviewLifecycleStart, host)
			if result.Outcome.Kind != v1.PreviewLifecycleSucceeded || result.RunState != journal.PreviewHostRunning {
				t.Fatalf("outcome = %+v", result.Outcome)
			}
			checks := result.Outcome.ResourceState.Checks
			if len(checks) != 2 {
				t.Fatalf("checks = %+v", checks)
			}
			for _, check := range checks {
				if check.Status != v1.PreviewLifecycleStartCheckFailed || check.ObservedAt.Before(started) {
					t.Fatalf("check = %+v", check)
				}
			}
		})
	}
}

func TestStartHealthWindowEndsBeforeTheCommandDeadline(t *testing.T) {
	h := newHarness(t)
	h.cfg.PhaseTimeouts[v1.PreviewDeployPhaseHealth] = time.Minute
	host, _ := h.deployForRunState()
	h.status["/"].Store(500)
	ctx, cancel := context.WithTimeout(context.Background(), runStateResultMargin+300*time.Millisecond)
	defer cancel()
	result := h.controller.ApplyLifecycle(ctx, LifecycleRequest{
		Operation: lifecycleOperation(v1.PreviewLifecycleStart, host.ExpiresAt, nil), Host: host,
	})
	if ctx.Err() != nil {
		t.Fatal("start ran past the command deadline")
	}
	if result.Outcome.Kind != v1.PreviewLifecycleSucceeded || result.Outcome.ResourceState.Checks[1].Status != v1.PreviewLifecycleStartCheckFailed {
		t.Fatalf("outcome = %+v", result.Outcome)
	}
}

func TestStartDoesNotRefuseWhenAServiceStaysUnhealthy(t *testing.T) {
	h := newHarness(t)
	host, _ := h.deployForRunState()
	h.cfg.PhaseTimeouts[v1.PreviewDeployPhaseServices] = 50 * time.Millisecond
	h.build()
	h.engine.exec = func(context.Context, string, []string) (string, error) { return "", errors.New("not ready") }
	result := h.runState(v1.PreviewLifecycleStart, host)
	if result.Outcome.Kind != v1.PreviewLifecycleSucceeded || result.RunState != journal.PreviewHostRunning {
		t.Fatalf("outcome = %+v", result.Outcome)
	}
}

func TestStartCancelledInItsHealthWindowIsUncertainButRunning(t *testing.T) {
	h := newHarness(t)
	h.cfg.PhaseTimeouts[v1.PreviewDeployPhaseHealth] = time.Minute
	host, _ := h.deployForRunState()
	h.status["/"].Store(500)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	result := h.controller.ApplyLifecycle(ctx, LifecycleRequest{
		Operation: lifecycleOperation(v1.PreviewLifecycleStart, host.ExpiresAt, nil), Host: host,
	})
	if result.Outcome.Kind != v1.PreviewLifecycleUncertain || result.Outcome.Code != v1.PreviewLifecycleControllerTimeout ||
		result.Outcome.ResourceState != nil || result.RunState != journal.PreviewHostRunning {
		t.Fatalf("result = %+v", result)
	}
}

func TestStopAndStartWithoutAUsableRestartPlanRequireRedeploy(t *testing.T) {
	for _, action := range []v1.PreviewLifecycleAction{v1.PreviewLifecycleStop, v1.PreviewLifecycleStart} {
		for name, plan := range map[string][]byte{"absent": nil, "invalid": []byte(`{"schema_version":2}`)} {
			t.Run(string(action)+" "+name, func(t *testing.T) {
				h := newHarness(t)
				host, _ := h.deployForRunState()
				host.RestartPlan = plan
				mark := len(h.engine.Events())
				result := h.runState(action, host)
				if result.Outcome.Kind != v1.PreviewLifecyclePermanent || result.Outcome.Code != v1.PreviewLifecycleRedeployRequired ||
					result.RunState != "" || result.NoStartIssued != (action == v1.PreviewLifecycleStart) {
					t.Fatalf("result = %+v", result)
				}
				if events := h.engine.Events()[mark:]; len(events) != 0 {
					t.Fatalf("engine events = %v", events)
				}
			})
		}
	}
}

func TestStopAndStartNeverTouchAForeignOrMissingContainer(t *testing.T) {
	foreign := func(h *harness) {
		name := runStatePrefix() + "-svc-cache"
		h.engine.mu.Lock()
		spec := h.engine.containers[name]
		spec.Labels = PreviewLabels("runner-2", testPreviewID)
		h.engine.containers[name] = spec
		h.engine.mu.Unlock()
	}
	missing := func(h *harness) {
		h.engine.mu.Lock()
		delete(h.engine.containers, runStatePrefix()+"-app")
		h.engine.mu.Unlock()
	}
	for _, action := range []v1.PreviewLifecycleAction{v1.PreviewLifecycleStop, v1.PreviewLifecycleStart} {
		for name, mutate := range map[string]func(*harness){"foreign": foreign, "missing": missing} {
			t.Run(string(action)+" "+name, func(t *testing.T) {
				h := newHarness(t)
				host, _ := h.deployForRunState()
				mutate(h)
				mark := len(h.engine.Events())
				result := h.runState(action, host)
				if result.Outcome.Kind != v1.PreviewLifecyclePermanent || result.Outcome.Code != v1.PreviewLifecycleResourceNotFound ||
					result.RunState != "" || result.NoStartIssued != (action == v1.PreviewLifecycleStart) {
					t.Fatalf("result = %+v", result)
				}
				if touched := eventsSince(h, mark, "stop", "start", "exec", "remove"); len(touched) != 0 {
					t.Fatalf("touched = %v", touched)
				}
			})
		}
	}
}

func TestStopAndStartOnlyEverAddressContainersByTheirInspectedID(t *testing.T) {
	h := newHarness(t)
	host, _ := h.deployForRunState()
	mark := len(h.engine.Events())
	h.runState(v1.PreviewLifecycleStop, host)
	h.runState(v1.PreviewLifecycleStart, host)
	inspected := eventsSince(h, mark, "inspect")
	for _, event := range eventsSince(h, mark, "stop", "start") {
		name := event[strings.Index(event, " ")+1:]
		if strings.HasPrefix(name, "unknown-") || !slices.Contains(inspected, "inspect "+name) ||
			!strings.HasPrefix(name, runStatePrefix()+"-") {
			t.Fatalf("event %q addressed an uninspected container", event)
		}
	}
}

func TestStopAndStartDockerFailuresAreRetryableAndARetriedStopFinishes(t *testing.T) {
	for _, action := range []v1.PreviewLifecycleAction{v1.PreviewLifecycleStop, v1.PreviewLifecycleStart} {
		t.Run(string(action)+" inspect", func(t *testing.T) {
			h := newHarness(t)
			host, _ := h.deployForRunState()
			h.engine.inspectErr = errors.New("cannot connect to the docker daemon")
			result := h.runState(action, host)
			if result.Outcome.Kind != v1.PreviewLifecycleRetryable || result.Outcome.Code != v1.PreviewLifecycleControllerUnavailable ||
				result.RunState != "" || result.NoStartIssued != (action == v1.PreviewLifecycleStart) {
				t.Fatalf("result = %+v", result)
			}
		})
	}
	h := newHarness(t)
	host, _ := h.deployForRunState()
	failing := "stop " + runStatePrefix() + "-svc-mail"
	h.engine.runStateFn = func(_ context.Context, event string) error {
		if event == failing {
			return errors.New("cannot connect to the docker daemon")
		}
		return nil
	}
	partial := h.runState(v1.PreviewLifecycleStop, host)
	if partial.Outcome.Kind != v1.PreviewLifecycleRetryable || partial.Outcome.Code != v1.PreviewLifecycleControllerUnavailable ||
		partial.RunState != "" {
		t.Fatalf("partial stop = %+v", partial)
	}
	if running, _ := h.engine.Running(context.Background(), runStatePrefix()+"-app"); running {
		t.Fatal("app was not stopped before the failure")
	}
	h.engine.runStateFn = nil
	mark := len(h.engine.Events())
	retried := h.runState(v1.PreviewLifecycleStop, host)
	if retried.Outcome.Kind != v1.PreviewLifecycleSucceeded || retried.RunState != journal.PreviewHostStopped {
		t.Fatalf("retried stop = %+v", retried)
	}
	prefix := runStatePrefix()
	if stops := eventsSince(h, mark, "stop"); !slices.Equal(stops, withVerb("stop", []string{prefix + "-svc-mail", prefix + "-svc-cache", prefix + "-svc-db", prefix + "-gateway"})) {
		t.Fatalf("retried stops = %v", stops)
	}
	start := "start " + prefix + "-svc-cache"
	h.engine.runStateFn = func(_ context.Context, event string) error {
		if event == start {
			return errors.New("cannot connect to the docker daemon")
		}
		return nil
	}
	if result := h.runState(v1.PreviewLifecycleStart, host); result.Outcome.Kind != v1.PreviewLifecycleRetryable ||
		result.Outcome.Code != v1.PreviewLifecycleControllerUnavailable || result.RunState != journal.PreviewHostRunning ||
		result.NoStartIssued {
		t.Fatalf("failed start = %+v", result)
	}
	h.engine.runStateFn = nil
	mark = len(h.engine.Events())
	if stopped := h.runState(v1.PreviewLifecycleStop, host); stopped.Outcome.Kind != v1.PreviewLifecycleSucceeded {
		t.Fatalf("stop after the failed start = %+v", stopped)
	}
	if stops := eventsSince(h, mark, "stop"); !slices.Equal(stops, withVerb("stop", []string{prefix + "-svc-db", prefix + "-gateway"})) {
		t.Fatalf("stops after the failed start = %v", stops)
	}
}

func TestStartReportsNoStartIssuedOnlyBeforeAnyContainerStart(t *testing.T) {
	gatewayFails := func(h *harness) {
		failing := "start " + runStatePrefix() + "-gateway"
		h.engine.runStateFn = func(_ context.Context, event string) error {
			if event == failing {
				return errors.New("cannot connect to the docker daemon")
			}
			return nil
		}
	}
	inspectFails := func(h *harness) { h.engine.inspectErr = errors.New("cannot connect to the docker daemon") }
	for name, tc := range map[string]struct {
		mutate        func(*harness)
		noStartIssued bool
		runState      journal.PreviewHostRunState
	}{
		"inspect failure":       {mutate: inspectFails, noStartIssued: true},
		"gateway start failure": {mutate: gatewayFails, runState: journal.PreviewHostRunning},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			host, _ := h.deployForRunState()
			h.runState(v1.PreviewLifecycleStop, host)
			tc.mutate(h)
			result := h.runState(v1.PreviewLifecycleStart, host)
			if result.Outcome.Kind != v1.PreviewLifecycleRetryable || result.NoStartIssued != tc.noStartIssued ||
				result.RunState != tc.runState {
				t.Fatalf("result = %+v", result)
			}
		})
	}
}

func TestStopCancelledWhileStoppingIsUncertain(t *testing.T) {
	h := newHarness(t)
	host, _ := h.deployForRunState()
	ctx, cancel := context.WithCancel(context.Background())
	h.engine.runStateFn = func(ctx context.Context, _ string) error {
		cancel()
		return ctx.Err()
	}
	result := h.controller.ApplyLifecycle(ctx, LifecycleRequest{
		Operation: lifecycleOperation(v1.PreviewLifecycleStop, host.ExpiresAt, nil), Host: host,
	})
	if result.Outcome.Kind != v1.PreviewLifecycleUncertain || result.Outcome.Code != v1.PreviewLifecycleControllerTimeout {
		t.Fatalf("result = %+v", result)
	}
}
