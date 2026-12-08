package v1

import "slices"

func ValidateAssistantBrowserCapability(manifest CapabilityManifest) error {
	present := 0
	for _, set := range []bool{
		manifest.AssistantBrowserTransportVersion != 0,
		len(manifest.AssistantBrowserEngines) > 0,
		manifest.AssistantBrowserMaxSessions != 0,
	} {
		if set {
			present++
		}
	}
	switch present {
	case 0:
		return nil
	case 3:
	default:
		return assistantBrowserRefuse("assistant_browser", AssistantBrowserRuleAllOrNone)
	}
	if manifest.AssistantBrowserTransportVersion != AssistantBrowserTransportVersion {
		return assistantBrowserRefuse("assistant_browser_transport_version", AssistantBrowserRuleLiteral)
	}
	if !slices.Equal(manifest.AssistantBrowserEngines, []string{AssistantBrowserEngineChromium}) {
		return assistantBrowserRefuse("assistant_browser_engines", AssistantBrowserRuleLiteral)
	}
	if manifest.AssistantBrowserMaxSessions < 1 || manifest.AssistantBrowserMaxSessions > AssistantBrowserMaxSessions {
		return assistantBrowserRefuse("assistant_browser_max_sessions", AssistantBrowserRuleOutOfRange)
	}
	return nil
}
