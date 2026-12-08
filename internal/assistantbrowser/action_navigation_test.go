package assistantbrowser

import (
	"encoding/json"
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func (h *actionHarness) navigateTo(loaderID string, status int, errorText string, load bool) {
	h.browser.handle("Page.navigate", func(raw json.RawMessage) (any, error) {
		var request struct {
			URL string `json:"url"`
		}
		_ = json.Unmarshal(raw, &request)
		if errorText != "" {
			return map[string]any{"frameId": "MAIN", "errorText": errorText}, nil
		}
		h.browser.emit("S1", "Network.requestWillBeSent", map[string]any{"requestId": loaderID, "loaderId": loaderID, "frameId": "MAIN", "type": "Document", "request": map[string]any{"url": request.URL, "method": "GET"}})
		h.browser.emit("S1", "Network.responseReceived", map[string]any{"requestId": loaderID, "loaderId": loaderID, "frameId": "MAIN", "type": "Document", "response": map[string]any{"url": request.URL, "status": status}})
		h.browser.emit("S1", "Page.frameNavigated", map[string]any{"frame": map[string]any{"id": "MAIN", "loaderId": loaderID, "url": request.URL}})
		h.browser.emit("S1", "Network.loadingFinished", map[string]any{"requestId": loaderID})
		if load {
			h.browser.emit("S1", "Page.lifecycleEvent", map[string]any{"frameId": "MAIN", "loaderId": loaderID, "name": "load"})
		}
		return map[string]any{"frameId": "MAIN", "loaderId": loaderID}, nil
	})
}

func TestOpenNavigatesWithinThePreviewAndReportsTheStatus(t *testing.T) {
	h := newActionHarness(t, nil)
	h.navigateTo("L2", 404, "", true)
	result := h.act(v1.AssistantBrowserAction{Kind: "open", Path: "/settings?tab=team"})
	if result.Outcome != v1.AssistantBrowserActionCompleted || result.Page == nil || result.Page.Path != "/settings?tab=team" || result.Page.StatusCode != 404 {
		t.Fatalf("open %+v page %+v", result, result.Page)
	}
	calls := h.browser.callsTo("Page.navigate")
	if !strings.Contains(string(calls[len(calls)-1].Params), `"url":"https://edge.preview.test/settings?tab=team"`) {
		t.Fatalf("navigate %s", calls[len(calls)-1].Params)
	}
	if result.NetworkErrors != nil {
		t.Fatal("open carried network errors")
	}
	network := h.act(v1.AssistantBrowserAction{Kind: "network_errors"})
	if len(network.NetworkErrors.Entries) != 1 || network.NetworkErrors.Entries[0].Status != 404 || network.NetworkErrors.Entries[0].Path != "/settings?tab=team" {
		t.Fatalf("network %+v", network.NetworkErrors)
	}
}

func TestOpenMapsNavigationErrors(t *testing.T) {
	cases := map[string]string{
		"net::ERR_BLOCKED_BY_CLIENT":    failureNavigationBlocked,
		"net::ERR_CONNECTION_REFUSED":   failurePreviewUnreachable,
		"net::ERR_INVALID_REDIRECT":     failureNavigationFailed,
		"net::ERR_NAME_NOT_RESOLVED":    failurePreviewUnreachable,
		"net::ERR_TOO_MANY_REDIRECTS":   failureNavigationFailed,
		"net::ERR_CONNECTION_TIMED_OUT": failurePreviewUnreachable,
	}
	h := newActionHarness(t, nil)
	for errorText, want := range cases {
		h.navigateTo("L9", 0, errorText, false)
		result := h.act(v1.AssistantBrowserAction{Kind: "open", Path: "/"})
		if result.Outcome != v1.AssistantBrowserActionFailed || result.FailureCode != want {
			t.Fatalf("%s gave %+v", errorText, result)
		}
	}
}

func TestOpenTimesOutWhenThePageNeverLoads(t *testing.T) {
	h := newActionHarness(t, nil)
	h.navigateTo("L3", 200, "", false)
	result := h.act(v1.AssistantBrowserAction{Kind: "open", Path: "/slow"})
	if result.FailureCode != failureActionTimeout || result.Page == nil || result.Page.StatusCode != 200 {
		t.Fatalf("open %+v page %+v", result, result.Page)
	}
}

func TestOpenReportsARedirectToABlockedOriginAsBlocked(t *testing.T) {
	h := newActionHarness(t, nil)
	h.browser.handle("Page.navigate", func(json.RawMessage) (any, error) {
		h.browser.emit("S1", "Fetch.requestPaused", map[string]any{"requestId": "r1", "frameId": "MAIN", "resourceType": "Document", "request": map[string]any{"url": "https://evil.example/landing", "method": "GET"}})
		return map[string]any{"frameId": "MAIN", "loaderId": "L4"}, nil
	})
	result := h.act(v1.AssistantBrowserAction{Kind: "open", Path: "/out"})
	if result.FailureCode != failureNavigationBlocked {
		t.Fatalf("open %+v", result)
	}
}

func TestWaitForConditions(t *testing.T) {
	h := newActionHarness(t, nil)
	h.page.mu.Lock()
	h.page.bodyText = "Order saved"
	h.page.mu.Unlock()
	if result := h.act(v1.AssistantBrowserAction{Kind: "wait_for", Text: textOf("saved")}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("text %+v", result)
	}
	if result := h.act(v1.AssistantBrowserAction{Kind: "wait_for", Text: textOf("never"), TimeoutMS: 300}); result.FailureCode != failureActionTimeout {
		t.Fatalf("missing text %+v", result)
	}
	if result := h.act(v1.AssistantBrowserAction{Kind: "wait_for", LoadState: "load"}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("load %+v", result)
	}
	if result := h.act(v1.AssistantBrowserAction{Kind: "wait_for", LoadState: "networkidle"}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("networkidle %+v", result)
	}
	h.browser.emit("S1", "Network.requestWillBeSent", map[string]any{"requestId": "poll", "frameId": "MAIN", "type": "XHR", "request": map[string]any{"url": "https://edge.preview.test/api", "method": "GET"}})
	waitFor(t, "request", func() bool { _, ok := h.manager.session(testSessionID).page.request("poll"); return ok })
	if result := h.act(v1.AssistantBrowserAction{Kind: "wait_for", LoadState: "networkidle", TimeoutMS: 800}); result.FailureCode != failureActionTimeout {
		t.Fatalf("busy network %+v", result)
	}
	if result := h.act(v1.AssistantBrowserAction{Kind: "wait_for", Ref: "e1"}); result.FailureCode != failureElementNotFound {
		t.Fatalf("unknown ref %+v", result)
	}
	h.snapshotWithForm()
	if result := h.act(v1.AssistantBrowserAction{Kind: "wait_for", Ref: "e3"}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("visible ref %+v", result)
	}
	h.page.addElement(&fakeElement{backendID: 11, probe: elementProbe{Found: true, Tag: "button"}})
	if result := h.act(v1.AssistantBrowserAction{Kind: "wait_for", Ref: "e3", TimeoutMS: 200}); result.FailureCode != failureActionTimeout {
		t.Fatalf("hidden ref %+v", result)
	}
}
