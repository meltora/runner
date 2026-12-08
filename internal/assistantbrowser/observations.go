package assistantbrowser

import (
	"sync"
	"unicode/utf8"

	v1 "github.com/example/app-runner/api/runner/v1"
)

type consoleObservation struct {
	level string
	text  capturedText
	path  capturedText
}

type networkObservation struct {
	method string
	host   capturedText
	path   capturedText
	status int
	code   string
}

type observations struct {
	mu             sync.Mutex
	maxEntries     int
	console        []consoleObservation
	consoleDropped bool
	network        []networkObservation
	networkDropped bool
}

func consoleEntry(level, text, path string) consoleObservation {
	return consoleObservation{
		level: level,
		text:  captureText(cleanText(text), v1.AssistantBrowserMaxLogEntryBytes),
		path:  captureText(path, v1.AssistantBrowserMaxPathBytes),
	}
}

func networkEntry(method, host, path string, status int, code string) networkObservation {
	return networkObservation{
		method: method,
		host:   captureText(host, v1.AssistantBrowserMaxHostLength),
		path:   captureText(path, v1.AssistantBrowserMaxPathBytes),
		status: status,
		code:   code,
	}
}

func (o *observations) limit() int {
	if o.maxEntries <= 0 || o.maxEntries > v1.AssistantBrowserMaxLogEntries {
		return v1.AssistantBrowserMaxLogEntries
	}
	return o.maxEntries
}

func (o *observations) addConsole(entry consoleObservation) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.console = append(o.console, entry)
	if len(o.console) > o.limit() {
		o.console = append([]consoleObservation(nil), o.console[len(o.console)-o.limit():]...)
		o.consoleDropped = true
	}
}

func (o *observations) addNetworkError(entry networkObservation) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.network = append(o.network, entry)
	if len(o.network) > o.limit() {
		o.network = append([]networkObservation(nil), o.network[len(o.network)-o.limit():]...)
		o.networkDropped = true
	}
}

func (o *observations) consoleEntries() []consoleObservation {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]consoleObservation(nil), o.console...)
}

func (o *observations) networkErrors() []networkObservation {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]networkObservation(nil), o.network...)
}

func (o *observations) consoleTruncated() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.consoleDropped
}

func (o *observations) takeConsole() ([]consoleObservation, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	entries, dropped := o.console, o.consoleDropped
	o.console, o.consoleDropped = nil, false
	return entries, dropped
}

func (o *observations) takeNetworkErrors() ([]networkObservation, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	entries, dropped := o.network, o.networkDropped
	o.network, o.networkDropped = nil, false
	return entries, dropped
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
