package config

import (
	"strings"
	"testing"
)

func TestProviderProxyIsTheDefaultJobNetworkForProxiedProviders(t *testing.T) {
	if Default().JobNetwork != "provider_proxy" {
		t.Fatalf("default job network = %q", Default().JobNetwork)
	}
	for provider, want := range map[string]string{"codex": "provider_proxy", "claude": "provider_proxy", "opencode": "none"} {
		cfg := Normalize(Config{Provider: provider})
		if cfg.JobNetwork != want {
			t.Fatalf("%s: job network = %q, want %q", provider, cfg.JobNetwork, want)
		}
	}
	if cfg := Normalize(Config{Provider: "claude", JobNetwork: "none"}); cfg.JobNetwork != "none" {
		t.Fatalf("explicit none replaced by %q", cfg.JobNetwork)
	}
}

func TestProviderProxyJobNetworkValidation(t *testing.T) {
	for _, provider := range []string{"codex", "claude"} {
		cfg := productionConfig()
		cfg.Provider = provider
		cfg.JobNetwork = "provider_proxy"
		if err := cfg.Validate(); err != nil {
			t.Fatalf("%s: provider_proxy rejected: %v", provider, err)
		}
	}
	cases := map[string]func(*Config){
		"network name": func(c *Config) { c.JobNetworkName = "runner-egress" },
		"policy":       func(c *Config) { c.EgressPolicyID = "provider-v1" },
		"opencode":     func(c *Config) { c.Provider = "opencode" },
	}
	for name, mutate := range cases {
		cfg := productionConfig()
		cfg.JobNetwork = "provider_proxy"
		mutate(&cfg)
		err := cfg.Validate()
		if err == nil || !strings.Contains(err.Error(), "job_network") && !strings.Contains(err.Error(), "provider_proxy") {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
}
