package assistantbrowser

import v1 "github.com/example/app-runner/api/runner/v1"

func reportedNetworkErrors(s *session) []v1.AssistantBrowserNetworkError {
	capture := networkCapture{entries: s.observations.networkErrors()}
	return capture.report(s.currentMasker().Result(), v1.AssistantBrowserMaxLogBytes).Entries
}

func reportedConsole(s *session) []v1.AssistantBrowserConsoleEntry {
	capture := consoleCapture{entries: s.observations.consoleEntries()}
	return capture.report(s.currentMasker().Result(), v1.AssistantBrowserMaxLogBytes).Entries
}
