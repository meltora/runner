package previewhost

import (
	"context"
	"net/netip"
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

var embeddedSiteLocalAndZonedForms = []string{
	"::127.0.0.1",
	"::10.0.0.1",
	"::ffff:0:127.0.0.1",
	"fec0::1",
	"::ffff:93.184.216.34%eth0",
	"::ffff:10.0.0.1%eth0",
	"64:ff9b::808:808",
	"2002:808:808::1",
}

func pulled(h *harness) bool {
	for _, event := range h.engine.Events() {
		if strings.HasPrefix(event, "pull ") {
			return true
		}
	}
	return false
}

func TestDeployRefusesARegistryThatResolvesToAnEmbeddedSiteLocalOrZonedForm(t *testing.T) {
	for _, address := range embeddedSiteLocalAndZonedForms {
		t.Run(address, func(t *testing.T) {
			h := newHarness(t)
			h.build().lookup = func(context.Context, string) ([]netip.Addr, error) {
				return []netip.Addr{netip.MustParseAddr(address)}, nil
			}
			assertFailedAndTornDown(t, h, h.deploy(context.Background(), testContent(), testOperation()), v1.PreviewDeployPhasePull)
			if pulled(h) {
				t.Fatalf("pulled from a registry that resolves to %s: %v", address, h.engine.Events())
			}
		})
	}
}

func TestDeployPullsFromARegistryWithAPublicIPv4OrIPv6Address(t *testing.T) {
	for _, address := range []string{"93.184.216.34", "2606:4700::1111"} {
		t.Run(address, func(t *testing.T) {
			h := newHarness(t)
			h.build().lookup = func(context.Context, string) ([]netip.Addr, error) {
				return []netip.Addr{netip.MustParseAddr(address)}, nil
			}
			if outcome := h.deploy(context.Background(), testContent(), testOperation()); outcome.Kind != v1.PreviewDeployDeployed {
				t.Fatalf("outcome = %+v", outcome)
			}
			if !pulled(h) {
				t.Fatalf("no image was pulled: %v", h.engine.Events())
			}
		})
	}
}

func TestCheckRegistryHostAppliesThePreviewPolicy(t *testing.T) {
	for _, address := range embeddedSiteLocalAndZonedForms {
		lookup := func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr(address)}, nil
		}
		if err := checkRegistryHost(context.Background(), lookup, "registry.example.com"); err == nil {
			t.Errorf("checkRegistryHost(%s) accepted", address)
		}
	}
	for _, address := range []string{"93.184.216.34", "2606:4700::1111", "::ffff:93.184.216.34"} {
		lookup := func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr(address)}, nil
		}
		if err := checkRegistryHost(context.Background(), lookup, "registry.example.com"); err != nil {
			t.Errorf("checkRegistryHost(%s) = %v", address, err)
		}
	}
}
