package main

import (
	"net/netip"
	"slices"
	"testing"
)

func TestParsePreviewGatewayFlagsEgressOnly(t *testing.T) {
	cfg, err := parsePreviewGatewayFlags([]string{
		"--egress-listen", ":3128", "--connect-only", "--allow", "api.anthropic.com", "--egress-source", "10.9.0.0/24",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.IngressListen != "" || cfg.IngressTarget != "" || !cfg.ConnectOnly || cfg.EgressListen != ":3128" ||
		!slices.Equal(cfg.Allow, []string{"api.anthropic.com"}) || !slices.Equal(cfg.EgressSources, []netip.Prefix{netip.MustParsePrefix("10.9.0.0/24")}) {
		t.Fatalf("cfg = %+v", cfg)
	}
	for name, args := range map[string][]string{
		"nothing":                 {},
		"connect only, no egress": {"--ingress-listen", ":8080", "--ingress-target", "app:3000", "--connect-only"},
		"target without listen":   {"--ingress-target", "app:3000", "--egress-listen", ":3128", "--egress-source", "10.9.0.0/24"},
		"listen without target":   {"--ingress-listen", ":8080", "--egress-listen", ":3128", "--egress-source", "10.9.0.0/24"},
	} {
		if _, err := parsePreviewGatewayFlags(args); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}
