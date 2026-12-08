package capability

import v1 "github.com/example/app-runner/api/runner/v1"

func withAssistantBrowser(m *v1.CapabilityManifest, maxSessions int, goos string) {
	if goos != "linux" || maxSessions < 1 || maxSessions > v1.AssistantBrowserMaxSessions {
		return
	}
	m.AssistantBrowserTransportVersion = v1.AssistantBrowserTransportVersion
	m.AssistantBrowserEngines = []string{v1.AssistantBrowserEngineChromium}
	m.AssistantBrowserMaxSessions = maxSessions
}
