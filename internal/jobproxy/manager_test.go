package jobproxy

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/previewhost"
)

const testRunnerID = "runner-1"

func testManager(engine *fakeEngine) *Manager {
	return &Manager{
		Engine: engine, RunnerID: testRunnerID, Provider: "claude",
		EnsureImage: func(context.Context) (string, error) { return "our-preview-gateway:0123456789abcdef", nil },
	}
}

func TestEnsureCreatesAnInternalJobNetworkAnEdgeNetworkAndTheProxy(t *testing.T) {
	engine := newFakeEngine()
	manager := testManager(engine)
	endpoint, err := manager.Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	names := NamesFor(testRunnerID)
	internal, edge := engine.networks[names.Internal], engine.networks[names.Edge]
	if !internal.spec.Internal || internal.spec.Labels[LabelJobProxy] != testRunnerID || internal.spec.Labels[LabelJobProxyRole] != "internal" ||
		internal.spec.Options["com.docker.network.enable_ipv6"] != "false" {
		t.Fatalf("internal network = %+v", internal.spec)
	}
	if edge.spec.Internal || edge.spec.Labels[LabelJobProxy] != testRunnerID || edge.spec.Labels[LabelJobProxyRole] != "edge" {
		t.Fatalf("edge network = %+v", edge.spec)
	}
	if len(engine.started) != 1 {
		t.Fatalf("started = %+v", engine.started)
	}
	spec := engine.started[0]
	if spec.Name != names.Container || spec.Network != names.Edge || spec.User != "65534:65534" || !spec.ReadOnly ||
		spec.MemoryMB != 64 || spec.PidsLimit != 64 || spec.CPUs != 0.25 || spec.Env["GOMEMLIMIT"] != "48MiB" || spec.PublishPort != 0 ||
		spec.Labels["com.ourplatform.runner-id"] != "" || spec.Labels[LabelJobProxy] != testRunnerID {
		t.Fatalf("proxy spec = %+v", spec)
	}
	wantCommand := []string{
		"--egress-listen", ":3128", "--connect-only",
		"--allow", "api.anthropic.com", "--allow", "platform.claude.com", "--allow", "console.anthropic.com", "--allow", "claude.ai",
		"--egress-source", internal.subnets[0].String(),
	}
	if !slices.Equal(spec.Command, wantCommand) {
		t.Fatalf("command = %v", spec.Command)
	}
	if !slices.Equal(engine.connected, []string{names.Internal + " " + names.Container + " " + ProxyAlias}) {
		t.Fatalf("connected = %v", engine.connected)
	}
	if endpoint.InternalNetwork != names.Internal || endpoint.ProxyURL() != "http://"+internal.subnets[0].Addr().Next().Next().String()+":3128" {
		t.Fatalf("endpoint = %+v url = %s", endpoint, endpoint.ProxyURL())
	}
	if len(engine.removed) != 1 || !slices.Equal(engine.removed[0].Containers, []string{names.Container, names.Probe}) {
		t.Fatalf("removed = %+v", engine.removed)
	}
}

func TestEnsureReusesNetworksWithMatchingLabels(t *testing.T) {
	engine := newFakeEngine()
	if _, err := testManager(engine).Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	before := engine.networks[NamesFor(testRunnerID).Internal].subnets
	if _, err := testManager(engine).Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if after := engine.networks[NamesFor(testRunnerID).Internal].subnets; !slices.Equal(before, after) || len(engine.networks) != 2 {
		t.Fatalf("networks were recreated: %v -> %v", before, after)
	}
	if len(engine.started) != 2 || len(engine.removedNets) != 0 {
		t.Fatalf("started = %d removed networks = %v", len(engine.started), engine.removedNets)
	}
}

func TestEnsureReplacesALabelledJobNetworkThatIsNotInternal(t *testing.T) {
	engine := newFakeEngine()
	names := NamesFor(testRunnerID)
	if err := engine.CreateNetwork(context.Background(), previewhost.NetworkSpec{Name: names.Internal, Labels: networkLabels(testRunnerID, roleInternal)}); err != nil {
		t.Fatal(err)
	}
	if _, err := testManager(engine).Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !engine.networks[names.Internal].spec.Internal || !slices.Equal(engine.removedNets, []string{names.Internal}) {
		t.Fatalf("network = %+v removed = %v", engine.networks[names.Internal].spec, engine.removedNets)
	}
}

func TestEnsureRefusesAProviderWithoutAnAllowlist(t *testing.T) {
	engine := newFakeEngine()
	manager := testManager(engine)
	manager.Provider = "opencode"
	if _, err := manager.Ensure(context.Background()); err == nil || len(engine.networks) != 0 {
		t.Fatalf("err = %v networks = %v", err, engine.networks)
	}
}

func TestEnsureReportsAProxyThatDoesNotStart(t *testing.T) {
	engine := newFakeEngine()
	engine.startErr = errors.New("image missing")
	if _, err := testManager(engine).Ensure(context.Background()); err == nil || !strings.Contains(err.Error(), "image missing") {
		t.Fatalf("err = %v", err)
	}
}

func TestHealthyNeedsTheRunningProxyAtTheSameAddress(t *testing.T) {
	engine := newFakeEngine()
	manager := testManager(engine)
	if err := manager.Healthy(context.Background()); err == nil {
		t.Fatal("health passed before the proxy started")
	}
	if _, err := manager.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := manager.Healthy(context.Background()); err != nil {
		t.Fatal(err)
	}
	engine.addresses[NamesFor(testRunnerID).Container+"@"+NamesFor(testRunnerID).Internal] = engine.networks[NamesFor(testRunnerID).Internal].subnets[0].Addr().Next()
	if err := manager.Healthy(context.Background()); err == nil || !strings.Contains(err.Error(), "address") {
		t.Fatalf("moved address err = %v", err)
	}
	engine.stop(NamesFor(testRunnerID).Container)
	if err := manager.Healthy(context.Background()); err == nil || !strings.Contains(err.Error(), "not running") {
		t.Fatalf("stopped proxy err = %v", err)
	}
}

func TestVerifyRunsTheProbeOnTheInternalNetwork(t *testing.T) {
	engine := newFakeEngine()
	manager := testManager(engine)
	if err := manager.Verify(context.Background()); err == nil {
		t.Fatal("verify passed before the proxy started")
	}
	endpoint, err := manager.Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
	names := NamesFor(testRunnerID)
	probe := engine.probes[0]
	wantCommand := []string{"job-proxy-probe", "--proxy", endpoint.Address(), "--allowed", "api.anthropic.com", "--blocked", "registry.npmjs.org"}
	if probe.Name != names.Probe || probe.Network != names.Internal || probe.Entrypoint != "/our-preview-gateway" ||
		!slices.Equal(probe.Command, wantCommand) || probe.User != "65534:65534" || !probe.ReadOnly ||
		probe.Labels["com.ourplatform.runner-id"] != "" || probe.Labels[LabelJobProxy] != testRunnerID {
		t.Fatalf("probe = %+v", probe)
	}
	engine.probeErr = errors.New("exit status 1")
	if err := manager.Verify(context.Background()); err == nil || !strings.Contains(err.Error(), "probe output") {
		t.Fatalf("err = %v", err)
	}
}
