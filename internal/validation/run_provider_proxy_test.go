package validation

import (
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func TestRunNetworkPolicyEventAcceptsTheProviderProxyNetwork(t *testing.T) {
	if v1.RunJobNetworkProviderProxy != "provider_proxy" {
		t.Fatalf("constant = %q", v1.RunJobNetworkProviderProxy)
	}
	value := validRunNetworkPolicy(v1.RunIsolationDocker, v1.RunJobNetworkProviderProxy, nil)
	if err := RunNetworkPolicyEvent(value); err != nil {
		t.Fatal(err)
	}
	value.AgentSandboxNetwork = v1.AgentSandboxNetworkPreviewOnly
	value.ContentDigestSHA256 = v1.RunNetworkPolicyContentDigest(value)
	if err := RunNetworkPolicyEvent(value); err != nil {
		t.Fatalf("preview_only rejected: %v", err)
	}
	policyID := "egress-dev"
	if err := RunNetworkPolicyEvent(validRunNetworkPolicy(v1.RunIsolationDocker, v1.RunJobNetworkProviderProxy, &policyID)); err == nil {
		t.Fatal("provider_proxy with an egress policy accepted")
	}
	if err := RunNetworkPolicyEvent(withEgressRules(validRunNetworkPolicy(v1.RunIsolationDocker, v1.RunJobNetworkProviderProxy, nil), validEgressRules())); err == nil {
		t.Fatal("provider_proxy with egress rules accepted")
	}
	if err := RunNetworkPolicyEvent(validRunNetworkPolicy(v1.RunIsolationDirect, v1.RunJobNetworkProviderProxy, nil)); err == nil {
		t.Fatal("direct isolation with provider_proxy accepted")
	}
}
