package remoteconfig

import (
	"strings"
	"testing"
)

func providerProxyConfig() map[string]any {
	config := dockerConfig()
	config["job_network"] = "provider_proxy"
	return config
}

func TestParseDeliveryAcceptsTheProviderProxyJobNetwork(t *testing.T) {
	delivery, err := ParseDelivery(encode(t, deliveryBody(providerProxyConfig())), testRunnerID)
	if err != nil {
		t.Fatal(err)
	}
	if delivery.Remote.JobNetwork != "provider_proxy" || delivery.Remote.JobNetworkName != "" || delivery.Remote.EgressPolicyID != "" {
		t.Fatalf("remote = %+v", delivery.Remote)
	}
	for key, value := range map[string]string{"job_network_name": "meltora-runner-jobs-dev", "egress_policy_id": "policy"} {
		config := providerProxyConfig()
		config[key] = value
		if _, err := ParseDelivery(encode(t, deliveryBody(config)), testRunnerID); err == nil || !strings.Contains(err.Error(), key) {
			t.Fatalf("%s with provider_proxy: err = %v", key, err)
		}
	}
	direct := directConfig()
	direct["job_network"] = "provider_proxy"
	if _, err := ParseDelivery(encode(t, deliveryBody(direct)), testRunnerID); err == nil || !strings.Contains(err.Error(), "direct") {
		t.Fatalf("provider_proxy under direct isolation: err = %v", err)
	}
}

func TestMergeCopiesTheProviderProxyJobNetwork(t *testing.T) {
	merged, err := Merge(testLocal(t), parsed(t, deliveryBody(providerProxyConfig())))
	if err != nil {
		t.Fatal(err)
	}
	if merged.Config.JobNetwork != "provider_proxy" || merged.Config.JobNetworkName != "" || merged.Config.EgressPolicyID != "" {
		t.Fatalf("config = %+v", merged.Config)
	}
}

func TestMergeDefaultsAnAbsentJobNetworkByProvider(t *testing.T) {
	for provider, want := range map[string]string{"claude": "provider_proxy", "codex": "provider_proxy", "opencode": "none"} {
		config := dockerConfig()
		delete(config, "job_network")
		config["provider"] = provider
		merged, err := Merge(testLocal(t), parsed(t, deliveryBody(config)))
		if err != nil {
			t.Fatalf("%s: %v", provider, err)
		}
		if merged.Config.JobNetwork != want {
			t.Fatalf("%s: job network = %q, want %q", provider, merged.Config.JobNetwork, want)
		}
	}
	local := testLocal(t)
	local.AcknowledgeDirect = true
	merged, err := Merge(local, parsed(t, deliveryBody(directConfig())))
	if err != nil {
		t.Fatal(err)
	}
	if merged.Config.JobNetwork != "none" {
		t.Fatalf("direct job network = %q", merged.Config.JobNetwork)
	}
}
