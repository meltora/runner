package assistantbrowser

import (
	"slices"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/browsermask"
)

const invalidReportedHost = "invalid"

type consoleCapture struct {
	entries []consoleObservation
	dropped bool
}

type networkCapture struct {
	entries []networkObservation
	dropped bool
}

func (c *consoleCapture) report(mask *browsermask.Result, maxBytes int) *v1.AssistantBrowserConsole {
	console := &v1.AssistantBrowserConsole{Entries: []v1.AssistantBrowserConsoleEntry{}, Truncated: c.dropped}
	total := 0
	for index := len(c.entries) - 1; index >= 0; index-- {
		entry := c.entries[index]
		text, cut, ok := entry.text.report(mask, v1.AssistantBrowserMaxLogEntryBytes)
		if !ok {
			console.Truncated = true
			break
		}
		path := reportPath(mask, entry.path)
		if total+len(text) > maxBytes {
			console.Truncated = true
			break
		}
		total += len(text)
		console.Truncated = console.Truncated || cut
		console.Entries = append(console.Entries, v1.AssistantBrowserConsoleEntry{Level: entry.level, Text: text, Path: path})
	}
	slices.Reverse(console.Entries)
	return console
}

func (c *networkCapture) report(mask *browsermask.Result, maxBytes int) *v1.AssistantBrowserNetworkErrors {
	network := &v1.AssistantBrowserNetworkErrors{Entries: []v1.AssistantBrowserNetworkError{}, Truncated: c.dropped}
	total := 0
	for index := len(c.entries) - 1; index >= 0; index-- {
		entry := c.entries[index]
		host, _, ok := entry.host.report(mask, v1.AssistantBrowserMaxHostLength)
		if !ok {
			network.Truncated = true
			break
		}
		if !reportableHost.MatchString(host) {
			host = invalidReportedHost
		}
		path := reportPath(mask, entry.path)
		if total+len(host)+len(path) > maxBytes {
			network.Truncated = true
			break
		}
		total += len(host) + len(path)
		network.Entries = append(network.Entries, entry.reported(host, path))
	}
	slices.Reverse(network.Entries)
	return network
}

func (entry networkObservation) reported(host, path string) v1.AssistantBrowserNetworkError {
	method := entry.method
	if !reportableMethod.MatchString(method) {
		method = "GET"
	}
	reported := v1.AssistantBrowserNetworkError{Method: method, Host: host, Path: path}
	switch {
	case entry.status >= minimumReportedHTTPStatus && entry.status <= 599:
		reported.Status = entry.status
	case entry.code != "":
		reported.ErrorCode = entry.code
	default:
		reported.ErrorCode = networkCodeConnection
	}
	return reported
}
