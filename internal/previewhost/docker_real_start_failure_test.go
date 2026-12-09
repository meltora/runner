package previewhost

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/repo"
)

type realStartFailurePreview struct {
	controller *Docker
	cli        DockerCLI
	ctx        context.Context
	previewID  string
	host       journal.PreviewHost
	containers []string
	labels     map[string]string
}

func deployRealStartFailurePreview(t *testing.T, appStart string, plan v1.PreviewBlueprintContentV1) realStartFailurePreview {
	t.Helper()
	if os.Getenv("RUN_PREVIEW_HOST_DOCKER") != "1" {
		t.Skip("set RUN_PREVIEW_HOST_DOCKER=1 to run against a real Docker daemon")
	}
	runner := staticRunner(t)
	image := pinnedBusybox(t)
	serviceImage := buildRealServiceImage(t, image)
	source := t.TempDir()
	gitCommand(t, source, "init", "--quiet")
	if err := os.MkdirAll(filepath.Join(source, "site"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "site", "index.html"), []byte("preview ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCommand(t, source, "add", ".")
	gitCommand(t, source, "commit", "--quiet", "-m", "site")
	sha := gitCommand(t, source, "rev-parse", "HEAD")
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	t.Cleanup(cancel)
	manager := repo.NewManager(t.TempDir())
	manager.AllowLocal = true
	if _, err := manager.Register(ctx, source); err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	cli := DockerCLI{TempDir: filepath.Join(state, "tmp")}
	controller, err := New(Config{
		RunnerID: realStopStartRunner, StateDir: state, Lease: time.Hour,
		HealthInterval: 200 * time.Millisecond, TeardownTimeout: time.Minute,
		PhaseTimeouts: map[v1.PreviewDeployPhase]time.Duration{
			v1.PreviewDeployPhaseServices: 8 * time.Second,
			v1.PreviewDeployPhaseHealth:   8 * time.Second,
		},
		JobUID: os.Getuid(), JobGID: os.Getgid(), GatewayExecutable: runner,
	}, Dependencies{Engine: cli, Workspaces: manager, Repositories: localRepositories{"site": source}})
	if err != nil {
		t.Fatal(err)
	}
	content := v1.PreviewBlueprintContentV1{
		SchemaVersion: 1,
		App: v1.PreviewBlueprintAppV1{
			Image: image, WorkingDirectory: "site", Install: []string{"test -f index.html"},
			Start: appStart, Port: 8080,
			HealthChecks: []v1.PreviewBlueprintHealthCheckV1{{ID: "root", Path: "/index.html", ExpectedStatus: 200}},
		},
		Services: []v1.PreviewBlueprintServiceV1{{
			Name: "db", Role: "database", Image: serviceImage,
			Health: &v1.PreviewBlueprintServiceHealthV1{Command: []string{"test", "-f", "/data/ready"}, IntervalSeconds: 1},
		}},
		Limits: v1.PreviewBlueprintLimitsV1{MemoryMB: 128, CPUs: 0.5, MaxLifetimeMinutes: 30},
		Egress: v1.PreviewBlueprintEgressV1{Mode: v1.PreviewBlueprintEgressNone},
	}
	operation := testOperation()
	operation.PreviewID = "preview-sx-" + randomSuffix(t)
	operation.CommitSet = []v1.PreviewObservationCommit{{RepositoryID: "site", CommitSHA: sha}}
	t.Cleanup(func() { _ = controller.teardownDetached(context.Background(), operation.PreviewID) })
	if outcome := controller.Deploy(ctx, DeployRequest{Operation: operation, Content: content}).Outcome; outcome.Kind != v1.PreviewDeployDeployed {
		t.Fatalf("deploy outcome = %+v", outcome)
	}
	if plan.SchemaVersion == 0 {
		plan = content
	}
	raw, err := NewRestartPlan(plan).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	prefix := ResourcePrefix(realStopStartRunner, operation.PreviewID)
	return realStartFailurePreview{
		controller: controller, cli: cli, ctx: ctx, previewID: operation.PreviewID,
		host: journal.PreviewHost{
			PreviewID: operation.PreviewID, ExpiresAt: operation.ExpiresAt, OriginalExpiresAt: operation.ExpiresAt,
			State: journal.PreviewHostDeployed, RestartPlan: raw,
		},
		containers: []string{gatewayName(prefix), prefix + "-svc-db", controller.appName(operation.PreviewID)},
		labels:     PreviewLabels(realStopStartRunner, operation.PreviewID),
	}
}

func (p realStartFailurePreview) apply(t *testing.T, action v1.PreviewLifecycleAction) LifecycleResult {
	t.Helper()
	lifecycle := lifecycleOperation(action, p.host.ExpiresAt, nil)
	lifecycle.PreviewID = p.previewID
	actionCtx, cancel := context.WithTimeout(p.ctx, 2*time.Minute)
	defer cancel()
	return p.controller.ApplyLifecycle(actionCtx, LifecycleRequest{Operation: lifecycle, Host: p.host})
}

func (p realStartFailurePreview) objects(t *testing.T) Objects {
	t.Helper()
	resources, err := p.cli.List(p.ctx, p.labels)
	if err != nil {
		t.Fatal(err)
	}
	return resources
}

func (p realStartFailurePreview) stop(t *testing.T) Objects {
	t.Helper()
	before := p.objects(t)
	if stopped := p.apply(t, v1.PreviewLifecycleStop); stopped.Outcome.Kind != v1.PreviewLifecycleSucceeded {
		t.Fatalf("stop = %+v", stopped)
	}
	return before
}

func assertStartedWithChecks(t *testing.T, result LifecycleResult, began, finished time.Time, want map[string]v1.PreviewLifecycleStartCheckStatus) {
	t.Helper()
	resource := result.Outcome.ResourceState
	if result.Outcome.Kind != v1.PreviewLifecycleSucceeded || resource == nil || resource.Kind != v1.PreviewLifecycleResourceStarted ||
		result.RunState != journal.PreviewHostRunning {
		t.Fatalf("start = %+v", result)
	}
	ids := []string{}
	for _, check := range resource.Checks {
		ids = append(ids, check.CheckID)
		if check.Status != want[check.CheckID] {
			t.Fatalf("check %s = %s, want %s", check.CheckID, check.Status, want[check.CheckID])
		}
		if check.ObservedAt.Before(began) || check.ObservedAt.After(finished) {
			t.Fatalf("check %+v outside %s..%s", check, began, finished)
		}
	}
	if len(ids) != len(want) || !slices.IsSorted(ids) {
		t.Fatalf("checks = %v, want one per plan check sorted by id", ids)
	}
}

func assertNothingTornDown(t *testing.T, p realStartFailurePreview, before Objects) {
	t.Helper()
	after := p.objects(t)
	if !slices.Equal(after.Containers, before.Containers) || !slices.Equal(after.Networks, before.Networks) ||
		!slices.Equal(after.Volumes, before.Volumes) {
		t.Fatalf("start changed objects: before %+v after %+v", before, after)
	}
	if _, err := os.Stat(filepath.Join(p.controller.previewDir(p.previewID), "workspace")); err != nil {
		t.Fatalf("workspace after start: %v", err)
	}
}

func TestRealDockerStopStartReportsFailedChecksWithoutTearingDown(t *testing.T) {
	plan := v1.PreviewBlueprintContentV1{
		SchemaVersion: 1,
		App: v1.PreviewBlueprintAppV1{
			HealthChecks: []v1.PreviewBlueprintHealthCheckV1{
				{ID: "root", Path: "/index.html", ExpectedStatus: 200},
				{ID: "missing", Path: "/missing.html", ExpectedStatus: 200},
			},
		},
		Services: []v1.PreviewBlueprintServiceV1{{
			Name: "db", Role: "database",
			Health: &v1.PreviewBlueprintServiceHealthV1{Command: []string{"test", "-f", "/data/never-ready"}, IntervalSeconds: 1},
		}},
	}
	preview := deployRealStartFailurePreview(t, "exec httpd -f -p 8080 -h /workspace/site", plan)
	before := preview.stop(t)
	began := time.Now().UTC().Truncate(time.Millisecond)
	started := preview.apply(t, v1.PreviewLifecycleStart)
	finished := time.Now().UTC()
	assertStartedWithChecks(t, started, began, finished, map[string]v1.PreviewLifecycleStartCheckStatus{
		"missing": v1.PreviewLifecycleStartCheckFailed, "root": v1.PreviewLifecycleStartCheckPassed,
	})
	for _, name := range preview.containers {
		if status := dockerInspect(t, "{{.State.Status}}", name); status != "running" {
			t.Fatalf("%s status after start with a failed check = %q", name, status)
		}
	}
	assertNothingTornDown(t, preview, before)
}

func TestRealDockerStopStartWithAnAppThatExitsReportsEveryCheckFailed(t *testing.T) {
	preview := deployRealStartFailurePreview(t,
		"test ! -f /workspace/site/exit-on-start || exit 3; exec httpd -f -p 8080 -h /workspace/site",
		v1.PreviewBlueprintContentV1{})
	before := preview.stop(t)
	marker := filepath.Join(preview.controller.previewDir(preview.previewID), "workspace", "site", "exit-on-start")
	if err := os.WriteFile(marker, []byte("exit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	began := time.Now().UTC().Truncate(time.Millisecond)
	started := preview.apply(t, v1.PreviewLifecycleStart)
	finished := time.Now().UTC()
	assertStartedWithChecks(t, started, began, finished, map[string]v1.PreviewLifecycleStartCheckStatus{
		"root": v1.PreviewLifecycleStartCheckFailed,
	})
	app := preview.containers[2]
	if status := dockerInspect(t, "{{.State.Status}}", app); status != "exited" {
		t.Fatalf("app status after start = %q", status)
	}
	if code := dockerInspect(t, "{{.State.ExitCode}}", app); code != "3" {
		t.Fatalf("app exit code = %s", code)
	}
	for _, name := range preview.containers[:2] {
		if status := dockerInspect(t, "{{.State.Status}}", name); status != "running" {
			t.Fatalf("%s status after start = %q", name, status)
		}
	}
	assertNothingTornDown(t, preview, before)
}
