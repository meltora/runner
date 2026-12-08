package assistantbrowser

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/cdp"
)

func (b *fakeBrowser) callCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.calls)
}

func TestThePageRefusesMethodsThatCouldLiftTheDocumentPolicy(t *testing.T) {
	refused := []string{
		"Fetch.enable", "Fetch.disable", "Fetch.continueRequest", "Fetch.failRequest",
		"Target.createTarget", "Target.attachToTarget", "Target.closeTarget", "Target.setAutoAttach",
		"Target.setDiscoverTargets", "Target.createBrowserContext",
		"Network.setRequestInterception", "Network.enable",
		"Browser.close", "Browser.getVersion", "Browser.setDownloadBehavior", "Browser.resetPermissions",
		"Page.setDownloadBehavior", "Page.handleJavaScriptDialog", "Page.enable",
		"Emulation.setDeviceMetricsOverride", "Runtime.enable", "Log.enable",
	}
	errs := make(chan []error, 1)
	var before int
	var browser *fakeBrowser
	h := newHarness(t, func(cfg *Config) {
		cfg.ExecuteAction = func(ctx context.Context, page *Page, op v1.AssistantBrowserActionOperation) v1.AssistantBrowserActionResultEvent {
			before = browser.callCount()
			got := make([]error, 0, len(refused))
			for _, method := range refused {
				got = append(got, page.Call(ctx, method, map[string]any{"patterns": []map[string]string{{"urlPattern": "data:*"}}}, nil))
			}
			errs <- got
			return completedResult(ctx, page, op)
		}
	})
	browser = h.openAndLand(testSessionID)
	if err := h.manager.Action(actionOperation(testSessionID, testActionA, 1)); err != nil {
		t.Fatal(err)
	}
	got := <-errs
	h.events.wait(t, 2)
	for i, method := range refused {
		if !errors.Is(got[i], cdp.ErrMethodNotAllowed) {
			t.Errorf("page call %s: err %v, want cdp.ErrMethodNotAllowed", method, got[i])
		}
	}
	if after := browser.callCount(); after != before {
		t.Fatalf("refused page calls reached the browser: %d calls before, %d after", before, after)
	}
}

func TestThePageAllowsOnlyTheMethodsTheActionsUse(t *testing.T) {
	want := []string{
		"Accessibility.getFullAXTree",
		"DOM.describeNode", "DOM.focus", "DOM.resolveNode", "DOM.scrollIntoViewIfNeeded",
		"Input.dispatchKeyEvent", "Input.dispatchMouseEvent", "Input.insertText",
		"Page.captureScreenshot", "Page.getLayoutMetrics", "Page.navigate",
		"Runtime.callFunctionOn",
	}
	got := make([]string, 0, len(pageMethods))
	for method := range pageMethods {
		got = append(got, method)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("page methods %v, want %v", got, want)
	}
	allowed := cdp.AllowedMethods()
	for _, method := range got {
		if !slices.Contains(allowed, method) {
			t.Errorf("page method %s is not on the cdp allowlist", method)
		}
		for _, prefix := range []string{"Fetch.", "Target.", "Browser.", "Network."} {
			if strings.HasPrefix(method, prefix) {
				t.Errorf("page method %s opens the %s domain", method, prefix)
			}
		}
	}
}

func TestAnAllowedPageCallStillReachesThePageSession(t *testing.T) {
	errs := make(chan error, 1)
	h := newHarness(t, func(cfg *Config) {
		cfg.ExecuteAction = func(ctx context.Context, page *Page, op v1.AssistantBrowserActionOperation) v1.AssistantBrowserActionResultEvent {
			errs <- page.Call(ctx, "Page.getLayoutMetrics", map[string]any{}, nil)
			return completedResult(ctx, page, op)
		}
	})
	browser := h.openAndLand(testSessionID)
	if err := h.manager.Action(actionOperation(testSessionID, testActionA, 1)); err != nil {
		t.Fatal(err)
	}
	if err := <-errs; err != nil {
		t.Fatal(err)
	}
	h.events.wait(t, 2)
	if calls := browser.callsTo("Page.getLayoutMetrics"); len(calls) != 1 || calls[0].SessionID != "S1" {
		t.Fatalf("calls %+v", calls)
	}
}
