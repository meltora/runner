package assistantbrowser

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func assertScreenshot(t *testing.T, shot *v1.AssistantBrowserScreenshot, width, height int) []byte {
	t.Helper()
	if shot == nil {
		t.Fatal("no screenshot")
	}
	data, err := base64.StdEncoding.DecodeString(shot.DataBase64)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	gotWidth, gotHeight, err := pngDimensions(data)
	if err != nil || shot.MediaType != "image/png" || shot.SHA256 != hex.EncodeToString(digest[:]) || shot.Width != width || shot.Height != height || gotWidth != width || gotHeight != height {
		t.Fatalf("screenshot %dx%d sha %s (png %dx%d, %v)", shot.Width, shot.Height, shot.SHA256, gotWidth, gotHeight, err)
	}
	return data
}

func TestScreenshotCapturesTheViewport(t *testing.T) {
	h := newActionHarness(t, nil)
	result := h.act(v1.AssistantBrowserAction{Kind: "screenshot", FullPage: flag(false)})
	if result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("screenshot %+v", result)
	}
	assertScreenshot(t, result.Screenshot, 1280, 800)
	call := h.browser.callsTo("Page.captureScreenshot")[0]
	if !strings.Contains(string(call.Params), `"format":"png"`) || !strings.Contains(string(call.Params), `"captureBeyondViewport":false`) {
		t.Fatalf("capture %s", call.Params)
	}
}

type screenshotClip struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Height float64 `json:"height"`
	Scale  float64 `json:"scale"`
}

func screenshotClips(t *testing.T, h *actionHarness) []screenshotClip {
	t.Helper()
	var clips []screenshotClip
	for _, call := range h.browser.callsTo("Page.captureScreenshot") {
		var params struct {
			Clip screenshotClip `json:"clip"`
		}
		if err := json.Unmarshal(call.Params, &params); err != nil {
			t.Fatal(err)
		}
		clips = append(clips, params.Clip)
	}
	return clips
}

func TestViewportScreenshotsFollowTheScrolledViewport(t *testing.T) {
	h := newActionHarness(t, nil)
	h.page.mu.Lock()
	h.page.contentHeight = 4000
	h.page.scrollX = 12
	h.page.scrollY = 1500.5
	h.page.mu.Unlock()
	result := h.act(v1.AssistantBrowserAction{Kind: "screenshot", FullPage: flag(false)})
	assertScreenshot(t, result.Screenshot, 1280, 800)
	if clips := screenshotClips(t, h); len(clips) != 1 || clips[0].X != 12 || clips[0].Y != 1500.5 || clips[0].Height != 800 {
		t.Fatalf("viewport clips %+v", clips)
	}
}

func TestFullPageScreenshotsStartAtTheTopAndFallBackToTheScrolledViewport(t *testing.T) {
	h := newActionHarness(t, nil)
	h.page.mu.Lock()
	h.page.contentHeight = 8192
	h.page.scrollY = 2400
	h.page.pngPadding = 4000000
	h.page.mu.Unlock()
	result := h.act(v1.AssistantBrowserAction{Kind: "screenshot", FullPage: flag(true)})
	assertScreenshot(t, result.Screenshot, 320, 200)
	clips := screenshotClips(t, h)
	if len(clips) != len(fullPageScales(8192))+1 || clips[0].Scale != 0.5 {
		t.Fatalf("clips %+v", clips)
	}
	for _, clip := range clips[:len(clips)-1] {
		if clip.X != 0 || clip.Y != 0 || clip.Height != 8192 {
			t.Fatalf("full page clip %+v", clip)
		}
	}
	if fallback := clips[len(clips)-1]; fallback.Y != 2400 || fallback.Height != 800 || fallback.Scale != 0.25 {
		t.Fatalf("fallback clip %+v", fallback)
	}
}

func TestConsoleByteLimitCountsTextOnly(t *testing.T) {
	h := newActionHarness(t, func(op *v1.AssistantBrowserSessionOpenOperation) {
		op.Limits.MaxLogEntries = 5
		op.Limits.MaxLogBytes = 2048
	})
	for _, letter := range []string{"a", "b"} {
		h.browser.emit("S1", "Runtime.consoleAPICalled", map[string]any{"type": "log", "args": []any{map[string]any{"type": "string", "value": strings.Repeat(letter, 1024)}}})
	}
	session := h.manager.session(testSessionID)
	waitFor(t, "console", func() bool { return len(session.observations.consoleEntries()) == 2 })
	result := h.act(v1.AssistantBrowserAction{Kind: "console"})
	if result.Console == nil || result.Console.Truncated || len(result.Console.Entries) != 2 {
		t.Fatalf("console %+v", result.Console)
	}
}

func TestFullPageScreenshotsAreCappedByTheSessionLimit(t *testing.T) {
	h := newActionHarness(t, func(op *v1.AssistantBrowserSessionOpenOperation) { op.Limits.MaxFullPageHeight = 2000 })
	h.page.mu.Lock()
	h.page.contentHeight = 5000.4
	h.page.mu.Unlock()
	result := h.act(v1.AssistantBrowserAction{Kind: "screenshot", FullPage: flag(true)})
	assertScreenshot(t, result.Screenshot, 1280, 2000)
	if call := h.browser.callsTo("Page.captureScreenshot")[0]; !strings.Contains(string(call.Params), `"captureBeyondViewport":true`) {
		t.Fatalf("capture %s", call.Params)
	}
}

func TestScreenshotsScaleDownToFitTheByteLimit(t *testing.T) {
	h := newActionHarness(t, func(op *v1.AssistantBrowserSessionOpenOperation) { op.Limits.MaxScreenshotBytes = 200000 })
	h.page.mu.Lock()
	h.page.pngPadding = 600000
	h.page.mu.Unlock()
	result := h.act(v1.AssistantBrowserAction{Kind: "screenshot", FullPage: flag(false)})
	data := assertScreenshot(t, result.Screenshot, 640, 400)
	if len(data) > 200000 || len(h.browser.callsTo("Page.captureScreenshot")) != 3 {
		t.Fatalf("size %d after %d captures", len(data), len(h.browser.callsTo("Page.captureScreenshot")))
	}
}

func TestFullPageScreenshotsFallBackToASmallViewport(t *testing.T) {
	h := newActionHarness(t, nil)
	h.page.mu.Lock()
	h.page.contentHeight = 8192
	h.page.pngPadding = 4000000
	h.page.mu.Unlock()
	result := h.act(v1.AssistantBrowserAction{Kind: "screenshot", FullPage: flag(true)})
	assertScreenshot(t, result.Screenshot, 320, 200)
}

func TestScreenshotsThatCannotBeTakenFailWithoutAnImage(t *testing.T) {
	h := newActionHarness(t, nil)
	h.page.mu.Lock()
	h.page.screenshotErr = errors.New("target crashed")
	h.page.mu.Unlock()
	result := h.act(v1.AssistantBrowserAction{Kind: "screenshot", FullPage: flag(false)})
	if result.FailureCode != failurePageCrashed || result.Screenshot != nil {
		t.Fatalf("screenshot %+v", result)
	}
	h.page.mu.Lock()
	h.page.screenshotErr = nil
	h.page.pngPadding = 1 << 25
	h.page.mu.Unlock()
	result = h.act(v1.AssistantBrowserAction{Kind: "screenshot", FullPage: flag(false)})
	if result.FailureCode != failurePageCrashed || result.Screenshot != nil {
		t.Fatalf("oversized %+v", result)
	}
}

func TestPNGDimensionsRejectsMalformedImages(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("not a png at all, really"), append(append([]byte{}, pngSignature...), make([]byte, 16)...)} {
		if _, _, err := pngDimensions(data); err == nil {
			t.Fatalf("accepted %q", data)
		}
	}
}

func TestConsoleDrainsCollectedMessages(t *testing.T) {
	h := newActionHarness(t, nil)
	h.browser.emit("S1", "Runtime.consoleAPICalled", map[string]any{"type": "warning", "args": []any{map[string]any{"type": "string", "value": "careful"}}})
	h.browser.emit("S1", "Runtime.exceptionThrown", map[string]any{"exceptionDetails": map[string]any{"text": "Uncaught", "exception": map[string]any{"description": "TypeError: x is undefined"}}})
	session := h.manager.session(testSessionID)
	waitFor(t, "console", func() bool { return len(session.observations.consoleEntries()) == 2 })
	result := h.act(v1.AssistantBrowserAction{Kind: "console"})
	want := []v1.AssistantBrowserConsoleEntry{{Level: "warning", Text: "careful", Path: "/"}, {Level: "error", Text: "TypeError: x is undefined", Path: "/"}}
	if result.Console == nil || result.Console.Truncated || len(result.Console.Entries) != 2 || result.Console.Entries[0] != want[0] || result.Console.Entries[1] != want[1] {
		t.Fatalf("console %+v", result.Console)
	}
	again := h.act(v1.AssistantBrowserAction{Kind: "console"})
	if again.Console == nil || len(again.Console.Entries) != 0 || again.Console.Truncated {
		t.Fatalf("second console %+v", again.Console)
	}
}

func TestConsoleKeepsTheNewestEntriesWithinTheLimits(t *testing.T) {
	h := newActionHarness(t, func(op *v1.AssistantBrowserSessionOpenOperation) {
		op.Limits.MaxLogEntries = 5
		op.Limits.MaxLogBytes = 2500
	})
	for index := range 8 {
		h.browser.emit("S1", "Runtime.consoleAPICalled", map[string]any{"type": "log", "args": []any{map[string]any{"type": "string", "value": strings.Repeat(string(rune('a'+index)), 2000)}}})
	}
	session := h.manager.session(testSessionID)
	waitFor(t, "console", func() bool {
		return session.observations.consoleTruncated() && len(session.observations.consoleEntries()) == 5
	})
	result := h.act(v1.AssistantBrowserAction{Kind: "console"})
	entries := result.Console.Entries
	if !result.Console.Truncated || len(entries) != 2 || entries[1].Text != strings.Repeat("h", 1024) || entries[0].Text != strings.Repeat("g", 1024) {
		t.Fatalf("console truncated=%v entries=%d", result.Console.Truncated, len(entries))
	}
}

func TestNetworkErrorsReportFailuresAndHTTPErrors(t *testing.T) {
	h := newActionHarness(t, nil)
	emit := func(method string, params map[string]any) { h.browser.emit("S1", method, params) }
	request := func(id, url string) {
		emit("Network.requestWillBeSent", map[string]any{"requestId": id, "frameId": "MAIN", "type": "Fetch", "request": map[string]any{"url": url, "method": "POST"}})
	}
	request("a", "https://edge.preview.test/api/save?draft=1")
	emit("Network.responseReceived", map[string]any{"requestId": "a", "type": "Fetch", "response": map[string]any{"url": "https://edge.preview.test/api/save?draft=1", "status": 503}})
	emit("Network.loadingFinished", map[string]any{"requestId": "a"})
	request("b", "https://cdn.assets.test/app.js")
	emit("Network.loadingFailed", map[string]any{"requestId": "b", "errorText": "net::ERR_NAME_NOT_RESOLVED"})
	request("c", "https://cdn.assets.test/blocked.js")
	emit("Network.loadingFailed", map[string]any{"requestId": "c", "errorText": "net::ERR_BLOCKED_BY_CLIENT"})
	request("c2", "https://cdn.assets.test/intercepted.js")
	emit("Network.loadingFailed", map[string]any{"requestId": "c2", "errorText": "net::ERR_FAILED", "blockedReason": "inspector"})
	request("d", "https://cdn.assets.test/cert.js")
	emit("Network.loadingFailed", map[string]any{"requestId": "d", "errorText": "net::ERR_CERT_AUTHORITY_INVALID"})
	request("e", "https://edge.preview.test/ok")
	emit("Network.responseReceived", map[string]any{"requestId": "e", "type": "Fetch", "response": map[string]any{"url": "https://edge.preview.test/ok", "status": 200}})
	session := h.manager.session(testSessionID)
	waitFor(t, "network", func() bool { return len(session.observations.networkErrors()) == 3 })
	result := h.act(v1.AssistantBrowserAction{Kind: "network_errors"})
	want := []v1.AssistantBrowserNetworkError{
		{Method: "POST", Host: "edge.preview.test", Path: "/api/save?draft=1", Status: 503},
		{Method: "POST", Host: "cdn.assets.test", Path: "/app.js", ErrorCode: "dns"},
		{Method: "POST", Host: "cdn.assets.test", Path: "/cert.js", ErrorCode: "tls"},
	}
	if result.NetworkErrors == nil || len(result.NetworkErrors.Entries) != len(want) {
		t.Fatalf("network %+v", result.NetworkErrors)
	}
	for index, entry := range want {
		if result.NetworkErrors.Entries[index] != entry {
			t.Fatalf("entry %d %+v want %+v", index, result.NetworkErrors.Entries[index], entry)
		}
	}
	if again := h.act(v1.AssistantBrowserAction{Kind: "network_errors"}); len(again.NetworkErrors.Entries) != 0 {
		t.Fatalf("second network %+v", again.NetworkErrors)
	}
}

func TestNetworkErrorsReplaceAnUnreportableHost(t *testing.T) {
	h := newActionHarness(t, nil)
	h.browser.emit("S1", "Network.requestWillBeSent", map[string]any{"requestId": "u", "type": "Script", "request": map[string]any{"url": "https://bücher.test/app.js", "method": "GET"}})
	h.browser.emit("S1", "Network.loadingFailed", map[string]any{"requestId": "u", "errorText": "net::ERR_NAME_NOT_RESOLVED"})
	session := h.manager.session(testSessionID)
	waitFor(t, "network", func() bool { return len(session.observations.networkErrors()) == 1 })
	result := h.act(v1.AssistantBrowserAction{Kind: "network_errors"})
	if len(result.NetworkErrors.Entries) != 1 || result.NetworkErrors.Entries[0].Host != invalidReportedHost {
		t.Fatalf("network %+v", result.NetworkErrors)
	}
}

func TestNetworkErrorCodes(t *testing.T) {
	cases := map[string]string{
		"net::ERR_BLOCKED_BY_CLIENT":        "",
		"net::ERR_BLOCKED_BY_ADMINISTRATOR": "blocked_by_policy",
		"net::ERR_TUNNEL_CONNECTION_FAILED": "blocked_by_policy",
		"net::ERR_NAME_NOT_RESOLVED":        "dns",
		"net::ERR_TIMED_OUT":                "timeout",
		"net::ERR_CONNECTION_TIMED_OUT":     "timeout",
		"net::ERR_ABORTED":                  "aborted",
		"net::ERR_SSL_PROTOCOL_ERROR":       "tls",
		"net::ERR_BAD_SSL_CLIENT_AUTH_CERT": "tls",
		"net::ERR_CONNECTION_REFUSED":       "connection",
		"something unexpected":              "connection",
	}
	for text, want := range cases {
		if got := networkErrorCode(text); got != want {
			t.Fatalf("%s gave %q want %q", text, got, want)
		}
	}
}
