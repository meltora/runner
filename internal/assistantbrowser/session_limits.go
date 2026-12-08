package assistantbrowser

import v1 "github.com/example/app-runner/api/runner/v1"

type sessionLimits struct {
	maxActions         int
	maxSnapshotBytes   int
	maxLogEntries      int
	maxLogBytes        int
	maxScreenshotBytes int
	maxFullPageHeight  int
}

func newSessionLimits(limits v1.AssistantBrowserSessionLimits) sessionLimits {
	return sessionLimits{
		maxActions:         boundedLimit(limits.MaxActions, v1.AssistantBrowserMaxActions),
		maxSnapshotBytes:   boundedLimit(limits.MaxSnapshotBytes, v1.AssistantBrowserMaxSnapshotBytes),
		maxLogEntries:      boundedLimit(limits.MaxLogEntries, v1.AssistantBrowserMaxLogEntries),
		maxLogBytes:        boundedLimit(limits.MaxLogBytes, v1.AssistantBrowserMaxLogBytes),
		maxScreenshotBytes: boundedLimit(limits.MaxScreenshotBytes, v1.AssistantBrowserMaxScreenshotBytes),
		maxFullPageHeight:  boundedLimit(limits.MaxFullPageHeight, v1.AssistantBrowserMaxFullPageHeight),
	}
}

func boundedLimit(value, protocolMax int) int {
	if value <= 0 || value > protocolMax {
		return protocolMax
	}
	return value
}
