package capability

import (
	"slices"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func withPreviewBlueprintDraftFeature(m *v1.CapabilityManifest, enabled bool) {
	if !enabled || m.AgentConfigScanTransportVersion != v1.AgentConfigScanTransportVersion || len(m.AgentConfigScanRepositoryIDs) == 0 {
		return
	}
	if slices.Contains(m.ProtocolFeatures, v1.PreviewBlueprintDraftProtocolFeature) {
		return
	}
	features := append(slices.Clone(m.ProtocolFeatures), v1.PreviewBlueprintDraftProtocolFeature)
	slices.Sort(features)
	m.ProtocolFeatures = features
}
