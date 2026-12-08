package assistantbrowser

import (
	"sync"
	"unicode/utf8"

	v1 "github.com/example/app-runner/api/runner/v1"
)

type observations struct {
	mu             sync.Mutex
	console        []v1.AssistantBrowserConsoleEntry
	consoleDropped bool
	network        []v1.AssistantBrowserNetworkError
	networkDropped bool
}

func consoleEntry(level, text, path string) v1.AssistantBrowserConsoleEntry {
	return v1.AssistantBrowserConsoleEntry{
		Level: level,
		Text:  truncateUTF8(text, v1.AssistantBrowserMaxLogEntryBytes),
		Path:  truncateUTF8(path, v1.AssistantBrowserMaxPathBytes),
	}
}

func (o *observations) addConsole(entry v1.AssistantBrowserConsoleEntry) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.console = append(o.console, entry)
	if len(o.console) > v1.AssistantBrowserMaxLogEntries {
		o.console = append([]v1.AssistantBrowserConsoleEntry(nil), o.console[1:]...)
		o.consoleDropped = true
	}
}

func (o *observations) addNetworkError(entry v1.AssistantBrowserNetworkError) {
	entry.Path = truncateUTF8(entry.Path, v1.AssistantBrowserMaxPathBytes)
	o.mu.Lock()
	defer o.mu.Unlock()
	o.network = append(o.network, entry)
	if len(o.network) > v1.AssistantBrowserMaxLogEntries {
		o.network = append([]v1.AssistantBrowserNetworkError(nil), o.network[1:]...)
		o.networkDropped = true
	}
}

func (o *observations) consoleEntries() []v1.AssistantBrowserConsoleEntry {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]v1.AssistantBrowserConsoleEntry(nil), o.console...)
}

func (o *observations) networkErrors() []v1.AssistantBrowserNetworkError {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]v1.AssistantBrowserNetworkError(nil), o.network...)
}

func (o *observations) consoleTruncated() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.consoleDropped
}

func (o *observations) networkTruncated() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.networkDropped
}

func truncateUTF8(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}
