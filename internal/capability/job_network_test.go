package capability

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestCollectAdvertisesJobNetworkModesAndVerification(t *testing.T) {
	detector := previewTunnelDetector(false, false)
	modes := []string{"none", "provider_proxy", "restricted"}
	detector.JobNetworkModes = modes
	detector.JobNetworkVerified = true
	manifest := detector.Collect(context.Background())
	modes[0] = "changed"
	if !slices.Equal(manifest.JobNetworkModes, []string{"none", "provider_proxy", "restricted"}) || !manifest.JobNetworkVerified {
		t.Fatalf("manifest modes=%v verified=%v", manifest.JobNetworkModes, manifest.JobNetworkVerified)
	}
	encoded, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"job_network_modes":["none","provider_proxy","restricted"]`) || !strings.Contains(string(encoded), `"job_network_verified":true`) {
		t.Fatalf("encoded = %s", encoded)
	}
}

func TestCollectOmitsUnsetJobNetworkFields(t *testing.T) {
	encoded, err := json.Marshal(previewTunnelDetector(false, false).Collect(context.Background()))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "job_network") {
		t.Fatalf("encoded = %s", encoded)
	}
}
