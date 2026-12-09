package previewhost

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/repo"
)

const realRunStateRunner = "runner-real-056o"

func dockerCommand(t *testing.T, args ...string) {
	t.Helper()
	if output, err := exec.Command("docker", args...).CombinedOutput(); err != nil {
		t.Fatalf("docker %v: %v: %s", args, err, output)
	}
}

func TestRealDockerObserveRunStateAfterAnOutOfBandReboot(t *testing.T) {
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
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	manager := repo.NewManager(t.TempDir())
	manager.AllowLocal = true
	if _, err := manager.Register(ctx, source); err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	cli := DockerCLI{TempDir: filepath.Join(state, "tmp")}
	controller, err := New(Config{
		RunnerID: realRunStateRunner, StateDir: state, Lease: time.Hour,
		HealthInterval: 200 * time.Millisecond, TeardownTimeout: time.Minute,
		JobUID: os.Getuid(), JobGID: os.Getgid(), GatewayExecutable: runner,
	}, Dependencies{Engine: cli, Workspaces: manager, Repositories: localRepositories{"site": source}})
	if err != nil {
		t.Fatal(err)
	}
	content := v1.PreviewBlueprintContentV1{
		SchemaVersion: 1,
		App: v1.PreviewBlueprintAppV1{
			Image: image, WorkingDirectory: "site", Install: []string{"test -f index.html"},
			Start: "exec httpd -f -p 8080 -h /workspace/site", Port: 8080,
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
	operation.PreviewID = "preview-ro-" + randomSuffix(t)
	operation.CommitSet = []v1.PreviewObservationCommit{{RepositoryID: "site", CommitSHA: sha}}
	prefix := ResourcePrefix(realRunStateRunner, operation.PreviewID)
	gateway, service, app := gatewayName(prefix), prefix+"-svc-db", controller.appName(operation.PreviewID)
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "--force", app).Run()
		_ = controller.teardownDetached(context.Background(), operation.PreviewID)
	})
	if outcome := controller.Deploy(ctx, DeployRequest{Operation: operation, Content: content}).Outcome; outcome.Kind != v1.PreviewDeployDeployed {
		t.Fatalf("deploy outcome = %+v", outcome)
	}
	plan, err := NewRestartPlan(content).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	host := journal.PreviewHost{
		PreviewID: operation.PreviewID, ExpiresAt: operation.ExpiresAt, OriginalExpiresAt: operation.ExpiresAt,
		State: journal.PreviewHostDeployed, RestartPlan: plan, RunState: journal.PreviewHostRunning,
	}
	containers := []string{gateway, service, app}
	ids := map[string]string{}
	for _, name := range containers {
		ids[name] = dockerInspect(t, "{{.Id}}", name)
	}
	roles := []RunStateRole{RunStateRoleGateway, RunStateRoleService, RunStateRoleApp}
	expect := func(step string, statuses ...ContainerRunStatus) RunStateObservation {
		t.Helper()
		observeCtx, observeCancel := context.WithTimeout(ctx, 30*time.Second)
		defer observeCancel()
		observed := controller.ObserveRunState(observeCtx, host)
		want := RunStateObservation{PlanValid: true, Containers: roleStatuses(roles, statuses...)}
		if !reflect.DeepEqual(observed, want) {
			t.Fatalf("%s: observation = %+v", step, observed)
		}
		return observed
	}

	if observed := expect("all running", cRun, cRun, cRun); observed.Reconciled(journal.PreviewHostStopped) != journal.PreviewHostRunning {
		t.Fatal("all running did not reconcile to running")
	}
	dockerCommand(t, append([]string{"stop", "--time", "5"}, containers...)...)
	if observed := expect("docker stop", cStop, cStop, cStop); observed.Reconciled(journal.PreviewHostRunning) != journal.PreviewHostStopped {
		t.Fatal("stopped containers did not reconcile to stopped")
	}
	dockerCommand(t, append([]string{"start"}, containers...)...)
	expect("restarted", cRun, cRun, cRun)
	dockerCommand(t, append([]string{"kill"}, containers...)...)
	for _, name := range containers {
		if code := dockerInspect(t, "{{.State.ExitCode}}", name); code != "137" {
			t.Fatalf("%s exit code after kill = %s", name, code)
		}
	}
	expect("docker kill", cStop, cStop, cStop)
	dockerCommand(t, "start", gateway)
	if observed := expect("gateway only", cRun, cStop, cStop); observed.Reconciled(journal.PreviewHostRunning) != journal.PreviewHostRunning ||
		observed.Reconciled(journal.PreviewHostStopped) != journal.PreviewHostRunning {
		t.Fatal("a running gateway did not keep or restore running")
	}

	dockerCommand(t, "stop", "--time", "5", gateway)
	expect("rebooted again", cStop, cStop, cStop)
	host.RunState = journal.PreviewHostStopped
	lifecycle := lifecycleOperation(v1.PreviewLifecycleStart, host.ExpiresAt, nil)
	lifecycle.PreviewID = operation.PreviewID
	startCtx, startCancel := context.WithTimeout(ctx, 2*time.Minute)
	started := controller.ApplyLifecycle(startCtx, LifecycleRequest{Operation: lifecycle, Host: host})
	startCancel()
	resource := started.Outcome.ResourceState
	if started.Outcome.Kind != v1.PreviewLifecycleSucceeded || resource == nil || resource.Kind != v1.PreviewLifecycleResourceStarted ||
		started.RunState != journal.PreviewHostRunning || len(resource.Checks) != 1 || resource.Checks[0].Status != v1.PreviewLifecycleStartCheckPassed {
		t.Fatalf("start after reboot = %+v", started)
	}
	for _, name := range containers {
		if id := dockerInspect(t, "{{.Id}}", name); id != ids[name] {
			t.Fatalf("%s was replaced by start", name)
		}
	}
	if status, body := gatewayGet(t, ctx, cli, gateway); status != 200 || body != "preview ok\n" {
		t.Fatalf("gateway after start = %d %q", status, body)
	}
	expect("started", cRun, cRun, cRun)

	dockerCommand(t, "rm", "--force", app)
	if observed := expect("app removed", cRun, cRun, cMiss); !slices.Equal(observed.IncompleteRoles(), []RunStateRole{RunStateRoleApp}) {
		t.Fatalf("incomplete roles = %v", observed.IncompleteRoles())
	}
	dockerCommand(t, "run", "--detach", "--name", app, "--network", "none",
		"--label", LabelPreviewHost+"=another-runner", "--label", LabelPreviewID+"="+operation.PreviewID, image, "sleep", "300")
	foreignID := dockerInspect(t, "{{.Id}}", app)
	dockerCommand(t, "stop", "--time", "5", gateway, service)
	if observed := expect("foreign app", cStop, cStop, cFor); observed.Reconciled(journal.PreviewHostRunning) != journal.PreviewHostRunning {
		t.Fatal("a foreign container proved stopped")
	}
	if status := dockerInspect(t, "{{.State.Status}}", app); status != "running" || dockerInspect(t, "{{.Id}}", app) != foreignID {
		t.Fatalf("the foreign container was touched: %q", status)
	}
	dockerCommand(t, "rm", "--force", app)
	if err := controller.Recover(ctx, host); err != nil {
		t.Fatal(err)
	}
	remaining, err := cli.List(ctx, PreviewLabels(realRunStateRunner, operation.PreviewID))
	if err != nil || !remaining.Empty() {
		t.Fatalf("recover left %+v err = %v", remaining, err)
	}
}
