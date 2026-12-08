package capability

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func TestPreviewBlueprintDraftTokenFollowsTheOptionAndTheScanCapability(t *testing.T) {
	cases := []struct {
		name         string
		enabled      bool
		repositories []string
		git          bool
		want         bool
	}{
		{name: "off by default", repositories: []string{"repository-1"}, git: true},
		{name: "on with one repository", enabled: true, repositories: []string{"repository-1"}, git: true, want: true},
		{name: "on with two repositories", enabled: true, repositories: []string{"repository-b", "repository-a"}, git: true, want: true},
		{name: "on with zero repositories", enabled: true, repositories: []string{}, git: true},
		{name: "on without scan repositories", enabled: true, git: true},
		{name: "on without the scan transport", enabled: true, repositories: []string{"repository-1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := fakeDetector()
			d.PreviewBlueprintDraft = tc.enabled
			d.AgentConfigScanRepositoryIDs = tc.repositories
			if !tc.git {
				d.LookPath = func(string) (string, error) { return "", errors.New("missing") }
			}
			m := d.Collect(context.Background())
			has := slices.Contains(m.ProtocolFeatures, v1.PreviewBlueprintDraftProtocolFeature)
			if has != tc.want {
				t.Fatalf("token advertised=%v want %v: %v", has, tc.want, m.ProtocolFeatures)
			}
			if has && (m.AgentConfigScanTransportVersion != v1.AgentConfigScanTransportVersion || len(m.AgentConfigScanRepositoryIDs) == 0) {
				t.Fatal("token advertised without the scan capability")
			}
			if !slices.IsSorted(m.ProtocolFeatures) || len(slices.Compact(slices.Clone(m.ProtocolFeatures))) != len(m.ProtocolFeatures) {
				t.Fatalf("features not sorted and unique: %v", m.ProtocolFeatures)
			}
			static := v1.SupportedProtocolFeatures()
			if slices.Contains(static, v1.PreviewBlueprintDraftProtocolFeature) {
				t.Fatal("static feature list advertises the draft")
			}
			for _, feature := range static {
				if !slices.Contains(m.ProtocolFeatures, feature) {
					t.Fatalf("static feature %s lost", feature)
				}
			}
		})
	}
}

func TestPreviewBlueprintDraftTokenIsCoveredByTheManifestSignature(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signed := func(enabled bool) ([]byte, v1.CapabilityManifest) {
		d := fakeDetector()
		d.AgentConfigScanRepositoryIDs = []string{"repository-1"}
		d.PreviewBlueprintDraft = enabled
		m := d.Collect(context.Background())
		m.CollectedAt = m.CollectedAt.Truncate(0)
		if err := d.Sign(&m, key); err != nil {
			t.Fatal(err)
		}
		signature, err := base64.StdEncoding.DecodeString(m.Signature)
		if err != nil {
			t.Fatal(err)
		}
		unsigned := m
		unsigned.Signature = ""
		payload, err := json.Marshal(&unsigned)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(payload)
		if !ecdsa.VerifyASN1(&key.PublicKey, sum[:], signature) {
			t.Fatal("signature does not verify over the payload")
		}
		return payload, m
	}
	onPayload, on := signed(true)
	offPayload, off := signed(false)
	if !slices.Contains(on.ProtocolFeatures, v1.PreviewBlueprintDraftProtocolFeature) || slices.Contains(off.ProtocolFeatures, v1.PreviewBlueprintDraftProtocolFeature) {
		t.Fatal("turning the option off did not remove the token")
	}
	if sha256.Sum256(onPayload) == sha256.Sum256(offPayload) {
		t.Fatal("signed payload digest did not change with the option")
	}
}
