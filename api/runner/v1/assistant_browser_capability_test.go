package v1

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

var appPinnedCapabilityManifestOrder = []string{
	"agent_config_scan_transport_version",
	"agent_config_scan_repository_ids",
	"runner_id",
	"collected_at",
	"os",
	"arch",
	"cpus",
	"memory_bytes",
	"disk_free_bytes",
	"git_version",
	"container_engine",
	"container_rootless",
	"kvm",
	"agents",
	"supervisors",
	"labels",
	"runner_version",
	"protocol_version",
	"agent_pack_delivery_authority_version",
	"agent_pack_revocation_eviction_version",
	"trusted_agent_pack_key_ids",
	"agent_pack_trust_chain_version",
	"agent_pack_trust_root_key_ids",
	"source_publication_transport_version",
	"source_publication_providers",
	"preview_observation_transport_version",
	"preview_observation_profiles",
	"preview_lifecycle_transport_version",
	"preview_lifecycle_profiles",
	"preview_hosting_transport_version",
	"preview_hosting",
	"preview_tunnel_transport_version",
	"reviewer_identity_verification_transport_version",
	"reviewer_identity_verification_providers",
	"reviewer_identity_verification_installations",
	"provider_reviewer_assignment_transport_version",
	"provider_reviewer_assignment_providers",
	"provider_reviewer_assignment_installations",
	"provider_reviewer_assignment_reconciliation_transport_version",
	"provider_reviewer_assignment_reconciliation_providers",
	"provider_reviewer_assignment_reconciliation_installations",
	"provider_review_observation_transport_version",
	"provider_review_observation_providers",
	"provider_review_observation_installations",
	"provider_review_feedback_content_transport_version",
	"provider_review_feedback_content_providers",
	"provider_review_feedback_content_installations",
	"provider_pull_request_transport_version",
	"provider_pull_request_providers",
	"provider_pull_request_installations",
	"agent_run_transport_version",
	"human_change_request_transport_version",
	"work_intake_proposal_transport_version",
	"work_intake_proposal_adapter",
	"work_intake_proposal_model",
	"work_intake_proposal_prompt_template_digest",
	"work_intake_proposal_policy_digest",
	"work_intake_proposal_model_execution_config_digest",
	"approved_plan_transport_version",
	"agent_activity_transport_version",
	"agent_guidance_transport_version",
	"run_guardrail_transport_version",
	"elevated_capability_transport_version",
	"assistant_model_step_transport_version",
	"assistant_model_step_agents",
	"assistant_model_step_max_concurrent",
	"assistant_browser_transport_version",
	"assistant_browser_engines",
	"assistant_browser_max_sessions",
	"protocol_features",
	"runner_configuration_digest",
	"job_network_modes",
	"job_network_verified",
	"signature",
}

func capabilityManifestJSONKeys() []string {
	manifestType := reflect.TypeFor[CapabilityManifest]()
	keys := make([]string, 0, manifestType.NumField())
	for index := range manifestType.NumField() {
		name, _, _ := strings.Cut(manifestType.Field(index).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			keys = append(keys, name)
		}
	}
	return keys
}

func TestCapabilityManifestKeyOrderMatchesTheAppPinnedOrder(t *testing.T) {
	runnerKeys := capabilityManifestJSONKeys()
	for _, key := range []string{"assistant_browser_transport_version", "assistant_browser_engines", "assistant_browser_max_sessions"} {
		if !slices.Contains(runnerKeys, key) {
			t.Fatalf("runner manifest lacks %s", key)
		}
	}
	var appKeysTheRunnerHas []string
	for _, key := range appPinnedCapabilityManifestOrder {
		if slices.Contains(runnerKeys, key) {
			appKeysTheRunnerHas = append(appKeysTheRunnerHas, key)
		}
	}
	var runnerKeysTheAppPins []string
	for _, key := range runnerKeys {
		if slices.Contains(appPinnedCapabilityManifestOrder, key) {
			runnerKeysTheAppPins = append(runnerKeysTheAppPins, key)
		}
	}
	if !slices.Equal(appKeysTheRunnerHas, runnerKeysTheAppPins) {
		t.Fatalf("runner key order differs from the app:\nrunner %v\n   app %v", runnerKeysTheAppPins, appKeysTheRunnerHas)
	}
	if len(runnerKeysTheAppPins) != len(runnerKeys) {
		t.Fatalf("runner has manifest keys the app does not pin")
	}
}

func TestAssistantBrowserCapabilityIsAllOrNone(t *testing.T) {
	full := CapabilityManifest{
		AssistantBrowserTransportVersion: AssistantBrowserTransportVersion,
		AssistantBrowserEngines:          []string{AssistantBrowserEngineChromium},
		AssistantBrowserMaxSessions:      2,
	}
	if err := ValidateAssistantBrowserCapability(full); err != nil {
		t.Fatalf("full capability refused: %v", err)
	}
	if err := ValidateAssistantBrowserCapability(CapabilityManifest{}); err != nil {
		t.Fatalf("absent capability refused: %v", err)
	}
	for _, maxSessions := range []int{1, 4} {
		manifest := full
		manifest.AssistantBrowserMaxSessions = maxSessions
		if err := ValidateAssistantBrowserCapability(manifest); err != nil {
			t.Fatalf("max sessions %d refused: %v", maxSessions, err)
		}
	}
	cases := map[string]struct {
		mutate func(*CapabilityManifest)
		path   string
		rule   string
	}{
		"without version":      {func(m *CapabilityManifest) { m.AssistantBrowserTransportVersion = 0 }, "assistant_browser", AssistantBrowserRuleAllOrNone},
		"without engines":      {func(m *CapabilityManifest) { m.AssistantBrowserEngines = nil }, "assistant_browser", AssistantBrowserRuleAllOrNone},
		"empty engines":        {func(m *CapabilityManifest) { m.AssistantBrowserEngines = []string{} }, "assistant_browser", AssistantBrowserRuleAllOrNone},
		"without max sessions": {func(m *CapabilityManifest) { m.AssistantBrowserMaxSessions = 0 }, "assistant_browser", AssistantBrowserRuleAllOrNone},
		"version 2":            {func(m *CapabilityManifest) { m.AssistantBrowserTransportVersion = 2 }, "assistant_browser_transport_version", AssistantBrowserRuleLiteral},
		"firefox":              {func(m *CapabilityManifest) { m.AssistantBrowserEngines = []string{"firefox"} }, "assistant_browser_engines", AssistantBrowserRuleLiteral},
		"chromium twice":       {func(m *CapabilityManifest) { m.AssistantBrowserEngines = []string{"chromium", "chromium"} }, "assistant_browser_engines", AssistantBrowserRuleLiteral},
		"five sessions":        {func(m *CapabilityManifest) { m.AssistantBrowserMaxSessions = 5 }, "assistant_browser_max_sessions", AssistantBrowserRuleOutOfRange},
		"negative sessions":    {func(m *CapabilityManifest) { m.AssistantBrowserMaxSessions = -1 }, "assistant_browser_max_sessions", AssistantBrowserRuleOutOfRange},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			manifest := full
			manifest.AssistantBrowserEngines = slices.Clone(full.AssistantBrowserEngines)
			test.mutate(&manifest)
			assertAssistantBrowserRefusal(t, ValidateAssistantBrowserCapability(manifest), test.path, test.rule)
		})
	}
}
