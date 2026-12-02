package isolation

import (
	"context"
	"slices"
	"strings"
	"testing"
)

var wantProxyEnvironment = []string{
	"-e", "HTTPS_PROXY=http://10.9.0.2:3128",
	"-e", "https_proxy=http://10.9.0.2:3128",
	"-e", "NO_PROXY=localhost,127.0.0.1,our-preview",
	"-e", "no_proxy=localhost,127.0.0.1,our-preview",
}

func TestDockerWrapPointsTheJobAtTheProviderProxy(t *testing.T) {
	_, args, err := Docker{}.Wrap("claude", nil, Policy{
		NetworkName: "meltora-job-proxy-abc-jobs", ProxyURL: "http://10.9.0.2:3128",
		RunnerID: "runner-1", AttemptID: "attempt-1", User: testJobUser,
	})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--network meltora-job-proxy-abc-jobs") || !strings.Contains(joined, strings.Join(wantProxyEnvironment, " ")) {
		t.Fatalf("args = %q", joined)
	}
}

func TestDockerWrapWithoutProxyAddsNoProxyEnvironment(t *testing.T) {
	_, args, err := Docker{}.Wrap("claude", nil, Policy{NetworkNone: true, RunnerID: "runner-1", AttemptID: "attempt-1", User: testJobUser})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(args, " "), "PROXY") {
		t.Fatalf("args = %q", args)
	}
}

func TestDockerWrapRejectsAnInvalidProxyURL(t *testing.T) {
	for _, proxy := range []string{"https://10.9.0.2:3128", "http://10.9.0.2", "http://user:pw@10.9.0.2:3128", "http://10.9.0.2:3128/path", "10.9.0.2:3128", "http://proxy.example.com:3128", "http://10.9.0.2:3128\n"} {
		_, _, err := Docker{}.Wrap("claude", nil, Policy{
			NetworkName: "meltora-job-proxy-abc-jobs", ProxyURL: proxy,
			RunnerID: "runner-1", AttemptID: "attempt-1", User: testJobUser,
		})
		if err == nil {
			t.Fatalf("%q accepted", proxy)
		}
	}
	if _, _, err := (Docker{}).Wrap("claude", nil, Policy{
		NetworkNone: true, ProxyURL: "http://10.9.0.2:3128",
		RunnerID: "runner-1", AttemptID: "attempt-1", User: testJobUser,
	}); err == nil {
		t.Fatal("a proxy without a network accepted")
	}
}

func TestRefreshLoginPointsTheHelperAtTheProviderProxy(t *testing.T) {
	var got []string
	ownership, _ := refreshTestOwnership(t, t.TempDir(), func(args []string) ([]byte, error) {
		got = append([]string(nil), args...)
		return nil, nil
	})
	grant := refreshTestGrant
	grant.Network = "meltora-job-proxy-abc-jobs"
	grant.ProxyURL = "http://10.9.0.2:3128"
	if _, err := ownership.RefreshLogin(context.Background(), grant); err != nil {
		t.Fatal(err)
	}
	image := slices.Index(got, testOwnershipImage)
	if image < 0 || !strings.Contains(strings.Join(got[:image], " "), strings.Join(wantProxyEnvironment, " ")) {
		t.Fatalf("argv = %q", got)
	}
	grant.ProxyURL = "http://user:pw@10.9.0.2:3128"
	if _, err := ownership.RefreshLogin(context.Background(), grant); err == nil {
		t.Fatal("invalid proxy accepted")
	}
}
