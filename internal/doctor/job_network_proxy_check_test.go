package doctor

import (
	"context"
	"errors"
	"testing"
)

type fakeProxyVerifier struct{ err error }

func (f fakeProxyVerifier) Verify(context.Context) error { return f.err }

func stubAttachJobProxy(t *testing.T, attachErr, verifyErr error) *[]string {
	t.Helper()
	var calls []string
	previous := attachJobProxy
	attachJobProxy = func(_ context.Context, stateDir, runnerID, provider string) (jobProxyVerifier, error) {
		calls = append(calls, stateDir+" "+runnerID+" "+provider)
		if attachErr != nil {
			return nil, attachErr
		}
		return fakeProxyVerifier{err: verifyErr}, nil
	}
	t.Cleanup(func() { attachJobProxy = previous })
	return &calls
}

func proxyDoctorOptions() Options {
	return Options{Isolation: "docker", JobNetwork: "provider_proxy", Provider: "claude", StateDir: "/var/lib/meltora-runner", RunnerID: "runner-1"}
}

func TestJobNetworkProxyCheckPassesWithOnePlainLine(t *testing.T) {
	calls := stubAttachJobProxy(t, nil, nil)
	check := checkJobNetworkProxy(context.Background(), proxyDoctorOptions())
	want := "jobs can reach only Claude Code's hosts (api.anthropic.com, platform.claude.com, console.anthropic.com, claude.ai) through the runner's proxy; everything else, including package registries such as npm and PyPI, is blocked"
	if check.Name != "job-network-proxy" || check.Status != OK || check.Detail != want {
		t.Fatalf("check = %+v", check)
	}
	if len(*calls) != 1 || (*calls)[0] != "/var/lib/meltora-runner runner-1 claude" {
		t.Fatalf("calls = %v", *calls)
	}
}

func TestJobNetworkProxyCheckFailsWithTheRestartCommand(t *testing.T) {
	for name, tc := range map[string]struct {
		attachErr, verifyErr error
		want                 string
	}{
		"proxy down":   {attachErr: errors.New("the provider proxy container is not running"), want: "the runner's provider proxy is not working (the provider proxy container is not running); restart the runner with: sudo systemctl restart meltora-runner"},
		"probe failed": {verifyErr: errors.New("CONNECT api.anthropic.com:443 through the proxy returned 403"), want: "the runner's provider proxy is not working (CONNECT api.anthropic.com:443 through the proxy returned 403); restart the runner with: sudo systemctl restart meltora-runner"},
	} {
		t.Run(name, func(t *testing.T) {
			stubAttachJobProxy(t, tc.attachErr, tc.verifyErr)
			check := checkJobNetworkProxy(context.Background(), proxyDoctorOptions())
			if check.Status != Fail || check.Detail != tc.want {
				t.Fatalf("check = %+v", check)
			}
		})
	}
}

func TestJobNetworkProxyCheckNeedsDockerAndTheRunnerID(t *testing.T) {
	calls := stubAttachJobProxy(t, nil, nil)
	opts := proxyDoctorOptions()
	opts.Isolation = "direct"
	if check := checkJobNetworkProxy(context.Background(), opts); check.Status != Fail {
		t.Fatalf("direct check = %+v", check)
	}
	opts = proxyDoctorOptions()
	opts.RunnerID = ""
	if check := checkJobNetworkProxy(context.Background(), opts); check.Status != Fail {
		t.Fatalf("unenrolled check = %+v", check)
	}
	if len(*calls) != 0 {
		t.Fatalf("calls = %v", *calls)
	}
}

func TestNetworkChecksUseTheProxyCheckForProviderProxy(t *testing.T) {
	stubAttachJobProxy(t, nil, nil)
	check := checkJobNetwork(context.Background(), proxyDoctorOptions())
	if check.Name != "job-network-proxy" || check.Status != OK {
		t.Fatalf("check = %+v", check)
	}
	if check := checkJobNetwork(context.Background(), Options{JobNetwork: "none"}); check.Name != "restricted-egress" || check.Status != OK {
		t.Fatalf("none check = %+v", check)
	}
}
