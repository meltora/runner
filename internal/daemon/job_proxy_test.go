package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/netip"
	"slices"
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/config"
	"github.com/example/app-runner/internal/identity"
	"github.com/example/app-runner/internal/jobproxy"
	"github.com/example/app-runner/internal/validation"
)

type fakeJobProxy struct {
	healthErr error
	verifyErr error
	endpoint  jobproxy.Endpoint
	shutdowns int
}

func (f *fakeJobProxy) Shutdown(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	f.shutdowns++
	return nil
}

func TestStopJobProxyRemovesTheProxyWithAFreshContext(t *testing.T) {
	proxy := &fakeJobProxy{endpoint: testProxyEndpoint}
	d := &Daemon{jobProxy: proxy, logger: slog.New(slog.DiscardHandler)}
	d.jobNetworkVerified.Store(true)
	d.stopJobProxy()
	if proxy.shutdowns != 1 {
		t.Fatalf("shutdowns = %d", proxy.shutdowns)
	}
	if d.jobNetworkVerified.Load() {
		t.Fatal("the proxy is still reported as verified after it was removed")
	}
	(&Daemon{}).stopJobProxy()
}

func (f *fakeJobProxy) Healthy(context.Context) error { return f.healthErr }
func (f *fakeJobProxy) Verify(context.Context) error  { return f.verifyErr }
func (f *fakeJobProxy) Endpoint() jobproxy.Endpoint   { return f.endpoint }

var testProxyEndpoint = jobproxy.Endpoint{
	InternalNetwork: "meltora-job-proxy-abc-jobs", Container: "meltora-job-proxy-abc", IP: netip.MustParseAddr("10.9.1.2"),
}

func stubJobProxy(t *testing.T, proxy *fakeJobProxy, startErr error) *int {
	t.Helper()
	starts := 0
	previous := startJobProxy
	startJobProxy = func(_ context.Context, cfg config.Config, runnerID string) (jobProxy, error) {
		starts++
		if cfg.JobNetwork != "provider_proxy" || runnerID != "runner-1" {
			t.Errorf("start cfg network=%q runner=%q", cfg.JobNetwork, runnerID)
		}
		if startErr != nil {
			return nil, startErr
		}
		return proxy, nil
	}
	t.Cleanup(func() { startJobProxy = previous })
	return &starts
}

func enrolledProviderProxyDockerConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := enrolledRestrictedDockerConfig(t)
	cfg.JobNetwork = "provider_proxy"
	cfg.JobNetworkName = ""
	cfg.EgressPolicyID = ""
	return config.Normalize(cfg)
}

func TestNewStartsAndVerifiesTheProviderProxy(t *testing.T) {
	installRestrictedNetworkDocker(t, "")
	starts := stubJobProxy(t, &fakeJobProxy{endpoint: testProxyEndpoint}, nil)
	d, err := New(enrolledProviderProxyDockerConfig(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeConstructedDaemon(d)
	if *starts != 1 || d.jobProxy == nil || !d.jobNetworkVerified.Load() {
		t.Fatalf("starts=%d proxy=%v verified=%v", *starts, d.jobProxy, d.jobNetworkVerified.Load())
	}
}

func TestNewKeepsRunningButUnverifiedWhenTheProxyCheckFails(t *testing.T) {
	installRestrictedNetworkDocker(t, "")
	stubJobProxy(t, &fakeJobProxy{endpoint: testProxyEndpoint, verifyErr: errors.New("CONNECT refused")}, nil)
	d, err := New(enrolledProviderProxyDockerConfig(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeConstructedDaemon(d)
	if d.jobProxy == nil || d.jobNetworkVerified.Load() {
		t.Fatalf("proxy=%v verified=%v", d.jobProxy, d.jobNetworkVerified.Load())
	}
}

func TestNewRefusesToStartWhenTheProviderProxyCannotStart(t *testing.T) {
	installRestrictedNetworkDocker(t, "")
	stubJobProxy(t, nil, errors.New("network create failed"))
	d, err := New(enrolledProviderProxyDockerConfig(t), nil)
	if err == nil {
		closeConstructedDaemon(d)
		t.Fatal("daemon started without its provider proxy")
	}
	if !strings.Contains(err.Error(), "provider proxy") || !strings.Contains(err.Error(), "network create failed") {
		t.Fatalf("err = %v", err)
	}
}

func TestNewStartsNoProviderProxyForOtherNetworks(t *testing.T) {
	installRestrictedNetworkDocker(t, restrictedNetworkJSON("bridge", "local", "true", "local-dev-egress-not-enforced"))
	starts := stubJobProxy(t, &fakeJobProxy{}, nil)
	d, err := New(enrolledRestrictedDockerConfig(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeConstructedDaemon(d)
	if *starts != 0 || d.jobProxy != nil {
		t.Fatalf("starts=%d", *starts)
	}
}

func TestProviderProxyEndpointFailsTheJobWhenTheProxyIsDead(t *testing.T) {
	d := &Daemon{}
	if _, err := d.providerProxyEndpoint(context.Background()); err == nil || err.Error() != jobproxy.DeadProxyJobFailure {
		t.Fatalf("no proxy err = %v", err)
	}
	proxy := &fakeJobProxy{endpoint: testProxyEndpoint}
	d.jobProxy = proxy
	d.jobNetworkVerified.Store(true)
	endpoint, err := d.providerProxyEndpoint(context.Background())
	if err != nil || endpoint != testProxyEndpoint || !d.jobNetworkVerified.Load() {
		t.Fatalf("endpoint=%+v err=%v verified=%v", endpoint, err, d.jobNetworkVerified.Load())
	}
	proxy.healthErr = errors.New("the provider proxy container is not running")
	if _, err := d.providerProxyEndpoint(context.Background()); err == nil || err.Error() != jobproxy.DeadProxyJobFailure {
		t.Fatalf("dead proxy err = %v", err)
	}
	if d.jobNetworkVerified.Load() {
		t.Fatal("a dead proxy stayed verified")
	}
}

func TestAgentJobNetworkPerMode(t *testing.T) {
	for _, tc := range []struct {
		network string
		proxy   jobProxy
		want    agentJobNetwork
		wantErr bool
	}{
		{network: "none", want: agentJobNetwork{None: true}},
		{network: "restricted", want: agentJobNetwork{Name: "meltora-runner-jobs-dev"}},
		{network: "provider_proxy", proxy: &fakeJobProxy{endpoint: testProxyEndpoint}, want: agentJobNetwork{Name: testProxyEndpoint.InternalNetwork, ProxyURL: "http://10.9.1.2:3128"}},
		{network: "provider_proxy", proxy: &fakeJobProxy{healthErr: errors.New("gone")}, wantErr: true},
	} {
		d := &Daemon{cfg: config.Config{Isolation: "docker", JobNetwork: tc.network, JobNetworkName: "meltora-runner-jobs-dev"}, jobProxy: tc.proxy}
		if tc.network != "restricted" {
			d.cfg.JobNetworkName = ""
		}
		got, err := d.agentJobNetwork(context.Background())
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Fatalf("%s: got %+v err %v", tc.network, got, err)
		}
	}
}

func TestCheckCommandsStayOfflineUnderTheProviderProxy(t *testing.T) {
	jr := &jobRunner{d: &Daemon{cfg: config.Config{Isolation: "docker", JobNetwork: "provider_proxy"}}}
	policy := jr.commandPolicy("/w", "/w", "/h", "attempt-1", true)
	if !policy.NetworkNone || policy.NetworkName != "" || policy.ProxyURL != "" {
		t.Fatalf("policy = %+v", policy)
	}
	if !jr.offlineInstall() || jr.installNetwork() != installNetworkNone {
		t.Fatalf("offline=%v network=%v", jr.offlineInstall(), jr.installNetwork())
	}
}

func TestClaudeLoginRefresherUsesTheProviderProxyNetwork(t *testing.T) {
	helper := &fakeRefreshHelper{}
	d := &Daemon{ownership: helper, runnerID: "runner-1", cfg: config.Config{Isolation: "docker", JobNetwork: "provider_proxy"}}
	refresh := d.claudeLoginRefresher()
	if _, err := refresh(context.Background(), "fake-r0", []string{"user:inference"}); err == nil || err.Error() != jobproxy.DeadProxyJobFailure {
		t.Fatalf("err = %v without a proxy", err)
	}
	d.jobProxy = &fakeJobProxy{endpoint: testProxyEndpoint}
	if _, err := refresh(context.Background(), "fake-r0", []string{"user:inference"}); err != nil {
		t.Fatal(err)
	}
	if len(helper.requests) != 1 || helper.requests[0].Network != testProxyEndpoint.InternalNetwork || helper.requests[0].ProxyURL != "http://10.9.1.2:3128" {
		t.Fatalf("requests = %+v", helper.requests)
	}
}

func TestRunNetworkPolicyReportsTheProviderProxy(t *testing.T) {
	for _, reach := range []bool{false, true} {
		jr, events := guardrailsJobRunner(t, &v1.RunGuardrailsPolicy{SchemaVersion: 1, MaxRefusedRequests: 10})
		jr.d.cfg.JobNetwork = "provider_proxy"
		jr.previewReachOpen.Store(reach)
		jr.publishRunNetworkPolicy(context.Background())
		published := events.byKind(v1.EventKindRunNetworkPolicy)
		if len(published) != 1 {
			t.Fatalf("published=%v", published)
		}
		raw, _ := json.Marshal(published[0])
		var event v1.RunNetworkPolicyEvent
		if err := json.Unmarshal(raw, &event); err != nil {
			t.Fatal(err)
		}
		want := v1.AgentSandboxNetworkDenyAll
		if reach {
			want = v1.AgentSandboxNetworkPreviewOnly
		}
		if event.JobNetwork != v1.RunJobNetworkProviderProxy || event.EgressPolicyID != nil || event.AgentSandboxNetwork != want {
			t.Fatalf("event=%#v", event)
		}
		if err := validation.RunNetworkPolicyEvent(event); err != nil {
			t.Fatalf("published invalid event: %v", err)
		}
	}
}

func TestPreviewJobNetworkAcceptsTheProviderProxy(t *testing.T) {
	jr := &jobRunner{d: &Daemon{cfg: config.Config{Isolation: "docker", JobNetwork: "provider_proxy"}}}
	if !jr.previewJobNetworkConfigured() {
		t.Fatal("provider_proxy cannot host previews")
	}
	jr.d.cfg.JobNetwork = "none"
	if jr.previewJobNetworkConfigured() {
		t.Fatal("network none hosts previews")
	}
}

func publishedJobNetworkManifest(t *testing.T, isolationMode string, verified bool) v1.CapabilityManifest {
	t.Helper()
	stateDir := t.TempDir()
	events := &capturedEvents{}
	d := &Daemon{
		cfg:      config.Config{StateDir: stateDir, ControlPlaneHTTPURL: "https://control.example.test", Isolation: isolationMode, JobNetwork: "provider_proxy", Provider: "codex"},
		store:    identity.NewStore(stateDir),
		runnerID: "runner-1", logger: slog.Default(), eventSink: events.sink,
	}
	d.jobNetworkVerified.Store(verified)
	if _, err := d.store.EnsureKey(); err != nil {
		t.Fatal(err)
	}
	if err := d.publishCapability(context.Background()); err != nil {
		t.Fatal(err)
	}
	published := events.byKind("capability_manifest")
	if len(published) != 1 {
		t.Fatalf("events = %v", events.events)
	}
	manifest, ok := published[0]["manifest"].(v1.CapabilityManifest)
	if !ok {
		t.Fatalf("manifest = %#v", published[0]["manifest"])
	}
	return manifest
}

func TestPublishCapabilityAdvertisesJobNetworkModesAndProxyVerification(t *testing.T) {
	want := []string{"none", "provider_proxy", "restricted"}
	for _, tc := range []struct {
		isolation string
		verified  bool
		want      bool
	}{{"docker", true, true}, {"docker", false, false}, {"direct", true, false}} {
		manifest := publishedJobNetworkManifest(t, tc.isolation, tc.verified)
		if !slices.Equal(manifest.JobNetworkModes, want) || manifest.JobNetworkVerified != tc.want {
			t.Fatalf("%+v: modes=%v verified=%v", tc, manifest.JobNetworkModes, manifest.JobNetworkVerified)
		}
	}
}

func TestDeadProxyJobFailureNamesTheRestartCommand(t *testing.T) {
	if !strings.Contains(jobproxy.DeadProxyJobFailure, "sudo systemctl restart meltora-runner") {
		t.Fatal(jobproxy.DeadProxyJobFailure)
	}
}
