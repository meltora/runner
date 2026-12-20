package v1

import "sort"

const (
	ProtocolFeatureJobSpecProviderAuthMode        = "job_spec_provider_auth_mode"
	ProtocolFeatureJobSpecVisitID                 = "job_spec_visit_id"
	ProtocolFeatureProviderAuthPreferSubscription = "provider_auth_prefer_subscription"

	ProviderAuthModeSubscription = "subscription"
	ProviderAuthModeAPIKey       = "api_key"
)

var supportedProtocolFeatures = []string{
	ProtocolFeatureAgentConfigContentCapture,
	ProtocolFeatureJobSpecAgentLimits,
	ProtocolFeatureJobSpecProviderAuthMode,
	ProtocolFeatureJobSpecVisitID,
	ProtocolFeatureJobSpecWorkAttachments,
	ProtocolFeatureProviderAuthPreferSubscription,
	ProtocolFeatureRunNetworkEgressRules,
	ProtocolFeatureRunNetworkLayerRefusals,
}

func SupportedProtocolFeatures() []string {
	features := append([]string(nil), supportedProtocolFeatures...)
	sort.Strings(features)
	return features
}
