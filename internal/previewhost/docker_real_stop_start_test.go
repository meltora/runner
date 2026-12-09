package previewhost

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/repo"
)

const realStopStartRunner = "runner-real-15r"

func randomSuffix(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(raw)
}

func buildRealServiceImage(t *testing.T, base string) string {
	t.Helper()
	tag := "runner-15r-test-service:" + randomSuffix(t)
	dockerfile := "FROM " + base + "\n" +
		`CMD ["sh", "-c", "mkdir -p /data && touch /data/ready && trap 'exit 0' TERM && while :; do sleep 1; done"]` + "\n"
	cmd := exec.Command("docker", "build", "--quiet", "--label", "com.ourplatform.test-image=runner-15r", "--tag", tag, "-")
	cmd.Stdin = strings.NewReader(dockerfile)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("docker build: %v: %s", err, output)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", "--force", tag).Run() })
	return tag
}

func dockerInspect(t *testing.T, format, name string) string {
	t.Helper()
	output, err := exec.Command("docker", "container", "inspect", "--format", format, name).CombinedOutput()
	if err != nil {
		t.Fatalf("docker inspect %s: %v: %s", name, err, strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output))
}

func securitySnapshot(t *testing.T, name string) string {
	t.Helper()
	return dockerInspect(t, `{{json .Id}} {{json (index .HostConfig "CapDrop")}} {{json (index .HostConfig "CapAdd")}} `+
		`{{json (index .HostConfig "SecurityOpt")}} {{json (index .HostConfig "ReadonlyRootfs")}} `+
		`{{json (index .HostConfig "PidsLimit")}} {{json (index .HostConfig "Tmpfs")}} {{json .Mounts}} `+
		`{{range $name, $network := .NetworkSettings.Networks}}{{$name}} {{end}}`, name)
}

func envDigest(t *testing.T, name string) string {
	t.Helper()
	digest := sha256.Sum256([]byte(dockerInspect(t, "{{json .Config.Env}}", name)))
	return hex.EncodeToString(digest[:])
}

func gatewayGet(t *testing.T, ctx context.Context, cli DockerCLI, gateway string) (int, string) {
	t.Helper()
	port, err := cli.HostPort(ctx, gateway, gatewayIngressPort)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Get("http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) + "/index.html")
	if err != nil {
		t.Fatalf("gateway is not reachable: %v", err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	return response.StatusCode, string(body)
}

func TestRealDockerStopStartKeepsEveryObjectAndState(t *testing.T) {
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
		RunnerID: realStopStartRunner, StateDir: state, Lease: time.Hour,
		HealthInterval: 200 * time.Millisecond, TeardownTimeout: time.Minute,
		JobUID: os.Getuid(), JobGID: os.Getgid(), GatewayExecutable: runner,
	}, Dependencies{
		Engine: cli, Workspaces: manager,
		Repositories: localRepositories{"site": source},
	})
	if err != nil {
		t.Fatal(err)
	}
	content := v1.PreviewBlueprintContentV1{
		SchemaVersion: 1,
		App: v1.PreviewBlueprintAppV1{
			Image: image, WorkingDirectory: "site",
			Install: []string{"test -f index.html"},
			Start:   "exec httpd -f -p 8080 -h /workspace/site", Port: 8080,
			HealthChecks: []v1.PreviewBlueprintHealthCheckV1{
				{ID: "root", Path: "/index.html", ExpectedStatus: 200},
				{ID: "home", Path: "/index.html", ExpectedStatus: 200},
			},
			Env: map[string]v1.PreviewBlueprintEnvEntryV1{
				"PUBLIC_URL": generated("preview_url"), "APP_SECRET": generated("random_secret"),
			},
		},
		Services: []v1.PreviewBlueprintServiceV1{{
			Name: "db", Role: "database", Image: serviceImage,
			Health: &v1.PreviewBlueprintServiceHealthV1{Command: []string{"test", "-f", "/data/ready"}, IntervalSeconds: 1},
		}},
		Limits: v1.PreviewBlueprintLimitsV1{MemoryMB: 128, CPUs: 0.5, MaxLifetimeMinutes: 30},
		Egress: v1.PreviewBlueprintEgressV1{Mode: v1.PreviewBlueprintEgressNone},
	}
	operation := testOperation()
	operation.PreviewID = "preview-ss-" + randomSuffix(t)
	operation.CommitSet = []v1.PreviewObservationCommit{{RepositoryID: "site", CommitSHA: sha}}
	t.Cleanup(func() {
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
		State: journal.PreviewHostDeployed, RestartPlan: plan,
	}
	apply := func(action v1.PreviewLifecycleAction, desired *time.Time) LifecycleResult {
		t.Helper()
		lifecycle := lifecycleOperation(action, host.ExpiresAt, desired)
		lifecycle.PreviewID = operation.PreviewID
		actionCtx, actionCancel := context.WithTimeout(ctx, 2*time.Minute)
		defer actionCancel()
		return controller.ApplyLifecycle(actionCtx, LifecycleRequest{Operation: lifecycle, Host: host})
	}
	prefix := ResourcePrefix(realStopStartRunner, operation.PreviewID)
	gateway, service, app := gatewayName(prefix), prefix+"-svc-db", controller.appName(operation.PreviewID)
	containers := []string{gateway, service, app}
	if _, err := cli.Exec(ctx, service, []string{"sh", "-c", "echo row-1 >> /data/rows"}); err != nil {
		t.Fatal(err)
	}
	security := map[string]string{}
	envs := map[string]string{}
	for _, name := range containers {
		security[name] = securitySnapshot(t, name)
		envs[name] = envDigest(t, name)
	}
	labels := PreviewLabels(realStopStartRunner, operation.PreviewID)
	before, err := cli.List(ctx, labels)
	if err != nil {
		t.Fatal(err)
	}
	portBefore, err := cli.HostPort(ctx, gateway, gatewayIngressPort)
	if err != nil {
		t.Fatal(err)
	}

	stopped := apply(v1.PreviewLifecycleStop, nil)
	if stopped.Outcome.Kind != v1.PreviewLifecycleSucceeded || stopped.Outcome.ResourceState.Kind != v1.PreviewLifecycleResourceStopped ||
		stopped.RunState != journal.PreviewHostStopped {
		t.Fatalf("stop = %+v", stopped)
	}
	for _, name := range containers {
		if status := dockerInspect(t, "{{.State.Status}}", name); status != "exited" {
			t.Fatalf("%s status after stop = %q", name, status)
		}
	}
	afterStop, err := cli.List(ctx, labels)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(afterStop.Containers, before.Containers) || !slices.Equal(afterStop.Networks, before.Networks) ||
		!slices.Equal(afterStop.Volumes, before.Volumes) || len(afterStop.Networks) < 2 {
		t.Fatalf("objects changed by stop: before %+v after %+v", before, afterStop)
	}
	if _, err := os.Stat(filepath.Join(controller.previewDir(operation.PreviewID), "workspace")); err != nil {
		t.Fatalf("workspace after stop: %v", err)
	}
	if again := apply(v1.PreviewLifecycleStop, nil); again.Outcome.Kind != v1.PreviewLifecycleSucceeded {
		t.Fatalf("second stop = %+v", again)
	}

	desired := host.ExpiresAt.Add(time.Hour)
	extended := apply(v1.PreviewLifecycleExtend, &desired)
	if extended.Outcome.Kind != v1.PreviewLifecycleSucceeded || extended.Outcome.ResourceState.Kind != v1.PreviewLifecycleResourceActive {
		t.Fatalf("extend of stopped = %+v", extended)
	}
	if status := dockerInspect(t, "{{.State.Status}}", app); status != "exited" {
		t.Fatalf("extend started the app: %q", status)
	}

	began := time.Now().UTC().Truncate(time.Millisecond)
	started := apply(v1.PreviewLifecycleStart, nil)
	finished := time.Now().UTC()
	resource, checks := started.Outcome.ResourceState, []string{}
	if started.Outcome.Kind != v1.PreviewLifecycleSucceeded || resource == nil || resource.Kind != v1.PreviewLifecycleResourceStarted ||
		started.RunState != journal.PreviewHostRunning {
		t.Fatalf("start = %+v", started)
	}
	for _, check := range resource.Checks {
		checks = append(checks, check.CheckID)
		if check.Status != v1.PreviewLifecycleStartCheckPassed || check.ObservedAt.Before(began) || check.ObservedAt.After(finished) {
			t.Fatalf("check = %+v (window %s..%s)", check, began, finished)
		}
	}
	if !slices.Equal(checks, []string{"home", "root"}) {
		t.Fatalf("checks = %v", checks)
	}
	for _, name := range containers {
		if snapshot := securitySnapshot(t, name); snapshot != security[name] {
			t.Fatalf("%s container changed across stop and start:\nbefore %s\nafter  %s", name, security[name], snapshot)
		}
		if envDigest(t, name) != envs[name] {
			t.Fatalf("%s environment changed across stop and start", name)
		}
	}
	rows, err := cli.Exec(ctx, service, []string{"cat", "/data/rows"})
	if err != nil || strings.TrimSpace(rows) != "row-1" {
		t.Fatalf("service rows after start = %q err = %v", rows, err)
	}
	if status, body := gatewayGet(t, ctx, cli, gateway); status != 200 || body != "preview ok\n" {
		t.Fatalf("gateway after start = %d %q", status, body)
	}
	portAfter, err := cli.HostPort(ctx, gateway, gatewayIngressPort)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("gateway host port before %d after %d", portBefore, portAfter)
	afterStart, err := cli.List(ctx, labels)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(afterStart.Containers, before.Containers) || !slices.Equal(afterStart.Volumes, before.Volumes) {
		t.Fatalf("start created objects: before %+v after %+v", before, afterStart)
	}

	if stoppedAgain := apply(v1.PreviewLifecycleStop, nil); stoppedAgain.Outcome.Kind != v1.PreviewLifecycleSucceeded {
		t.Fatalf("stop before destroy = %+v", stoppedAgain)
	}
	if destroyed := apply(v1.PreviewLifecycleDestroy, nil); destroyed.Outcome.Kind != v1.PreviewLifecycleSucceeded {
		t.Fatalf("destroy of stopped = %+v", destroyed)
	}
	remaining, err := cli.List(ctx, labels)
	if err != nil {
		t.Fatal(err)
	}
	if !remaining.Empty() {
		t.Fatalf("destroy of a stopped preview left %+v", remaining)
	}
	if _, err := os.Stat(controller.previewDir(operation.PreviewID)); !os.IsNotExist(err) {
		t.Fatalf("preview directory after destroy: %v", err)
	}
}

func TestRealDockerRecoverRemovesAStoppedPreview(t *testing.T) {
	if os.Getenv("RUN_PREVIEW_HOST_DOCKER") != "1" {
		t.Skip("set RUN_PREVIEW_HOST_DOCKER=1 to run against a real Docker daemon")
	}
	runner := staticRunner(t)
	image := pinnedBusybox(t)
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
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
		Limits: v1.PreviewBlueprintLimitsV1{MemoryMB: 128, CPUs: 0.5, MaxLifetimeMinutes: 30},
		Egress: v1.PreviewBlueprintEgressV1{Mode: v1.PreviewBlueprintEgressNone},
	}
	operation := testOperation()
	operation.PreviewID = "preview-sr-" + randomSuffix(t)
	operation.CommitSet = []v1.PreviewObservationCommit{{RepositoryID: "site", CommitSHA: sha}}
	t.Cleanup(func() { _ = controller.teardownDetached(context.Background(), operation.PreviewID) })
	if outcome := controller.Deploy(ctx, DeployRequest{Operation: operation, Content: content}).Outcome; outcome.Kind != v1.PreviewDeployDeployed {
		t.Fatalf("deploy outcome = %+v", outcome)
	}
	plan, err := NewRestartPlan(content).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	host := journal.PreviewHost{
		PreviewID: operation.PreviewID, ExpiresAt: operation.ExpiresAt, OriginalExpiresAt: operation.ExpiresAt,
		State: journal.PreviewHostDeployed, RestartPlan: plan,
	}
	lifecycle := lifecycleOperation(v1.PreviewLifecycleStop, host.ExpiresAt, nil)
	lifecycle.PreviewID = operation.PreviewID
	if result := controller.ApplyLifecycle(ctx, LifecycleRequest{Operation: lifecycle, Host: host}); result.Outcome.Kind != v1.PreviewLifecycleSucceeded {
		t.Fatalf("stop = %+v", result)
	}
	if err := controller.Recover(ctx, host); err != nil {
		t.Fatal(err)
	}
	remaining, err := cli.List(ctx, PreviewLabels(realStopStartRunner, operation.PreviewID))
	if err != nil || !remaining.Empty() {
		t.Fatalf("recover of a stopped preview left %+v err = %v", remaining, err)
	}
	if _, err := os.Stat(controller.previewDir(operation.PreviewID)); !os.IsNotExist(err) {
		t.Fatalf("preview directory after recover: %v", err)
	}
}

func TestRealDockerStopAndStartNeverTouchAForeignContainer(t *testing.T) {
	if os.Getenv("RUN_PREVIEW_HOST_DOCKER") != "1" {
		t.Skip("set RUN_PREVIEW_HOST_DOCKER=1 to run against a real Docker daemon")
	}
	image := pinnedBusybox(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	state := t.TempDir()
	cli := DockerCLI{TempDir: filepath.Join(state, "tmp")}
	controller, err := New(Config{RunnerID: realStopStartRunner, StateDir: state, Lease: time.Hour, GatewayExecutable: "/bin/true"},
		Dependencies{Engine: cli, Workspaces: repo.NewManager(t.TempDir()), Repositories: localRepositories{}})
	if err != nil {
		t.Fatal(err)
	}
	previewID := "preview-sf-" + randomSuffix(t)
	foreign := gatewayName(ResourcePrefix(realStopStartRunner, previewID))
	marker := "com.ourplatform.test-foreign=" + randomSuffix(t)
	if output, err := exec.Command("docker", "run", "--detach", "--name", foreign, "--label", marker,
		"--network", "none", image, "sleep", "300").CombinedOutput(); err != nil {
		t.Fatalf("docker run: %v: %s", err, output)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "--force", foreign).Run() })
	id := dockerInspect(t, "{{.Id}}", foreign)
	plan, err := NewRestartPlan(v1.PreviewBlueprintContentV1{
		SchemaVersion: 1,
		App:           v1.PreviewBlueprintAppV1{HealthChecks: []v1.PreviewBlueprintHealthCheckV1{{ID: "root", Path: "/", ExpectedStatus: 200}}},
	}).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(time.Hour)
	host := journal.PreviewHost{PreviewID: previewID, ExpiresAt: expires, OriginalExpiresAt: expires, State: journal.PreviewHostDeployed, RestartPlan: plan}
	for _, action := range []v1.PreviewLifecycleAction{v1.PreviewLifecycleStop, v1.PreviewLifecycleStart} {
		lifecycle := lifecycleOperation(action, expires, nil)
		lifecycle.PreviewID = previewID
		result := controller.ApplyLifecycle(ctx, LifecycleRequest{Operation: lifecycle, Host: host})
		if result.Outcome.Kind != v1.PreviewLifecyclePermanent || result.Outcome.Code != v1.PreviewLifecycleResourceNotFound {
			t.Fatalf("%s outcome = %+v", action, result.Outcome)
		}
		if status := dockerInspect(t, "{{.State.Status}}", foreign); status != "running" {
			t.Fatalf("%s touched the foreign container: %q", action, status)
		}
		if current := dockerInspect(t, "{{.Id}}", foreign); current != id {
			t.Fatalf("%s replaced the foreign container", action)
		}
	}
}
