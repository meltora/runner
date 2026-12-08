package assistantbrowser

import (
	"strings"
	"testing"
	"time"
)

func TestCloseReportsClosedAndRemovesTheProfile(t *testing.T) {
	h := newHarness(t, nil)
	browser := h.openAndLand(testSessionID)
	h.manager.Close(testSessionID)
	states := h.events.states(t, 2)
	if states[1].State != "closed" || states[1].Sequence != 2 || states[1].FailureCode != "" {
		t.Fatalf("closed %+v", states[1])
	}
	if len(browser.callsTo("Browser.close")) != 1 || browser.wasKilled() {
		t.Fatal("graceful close not used")
	}
	waitFor(t, "profile removal", func() bool { return profileCount(t, h.root) == 0 })
	if h.manager.Active() != 0 {
		t.Fatalf("active %d", h.manager.Active())
	}
	h.manager.Close(testSessionID)
	h.events.quiet(t, 2, 50*time.Millisecond)
}

func TestCloseKillsABrowserThatDoesNotCloseInTime(t *testing.T) {
	h := newHarness(t, nil)
	h.engine.configure = func(browser *fakeBrowser) { browser.closeHangs = true }
	browser := h.openAndLand(testSessionID)
	started := time.Now()
	h.manager.Close(testSessionID)
	states := h.events.states(t, 2)
	elapsed := time.Since(started)
	if states[1].State != "closed" || !browser.wasKilled() {
		t.Fatalf("closed %+v killed %v", states[1], browser.wasKilled())
	}
	if elapsed > 2*time.Second {
		t.Fatalf("close took %v", elapsed)
	}
}

func TestCloseBeforeOpenedReportsClosed(t *testing.T) {
	h := newHarness(t, nil)
	h.engine.configure = func(browser *fakeBrowser) { browser.navigate = func(string) (string, string) { return "", "" } }
	browser := h.open(testSessionID)
	waitFor(t, "navigation", func() bool { return len(browser.callsTo("Page.navigate")) == 1 })
	h.manager.Close(testSessionID)
	states := h.events.states(t, 1)
	if states[0].State != "closed" || states[0].Sequence != 1 {
		t.Fatalf("state %+v", states[0])
	}
	h.events.quiet(t, 1, 50*time.Millisecond)
}

func TestTheDeadlineClosesTheSession(t *testing.T) {
	h := newHarness(t, nil)
	h.openAndLand(testSessionID)
	h.clock.Advance(30*time.Minute - time.Second)
	h.events.quiet(t, 1, 50*time.Millisecond)
	h.clock.Advance(time.Second)
	states := h.events.states(t, 2)
	if states[1].State != "closed" || states[1].Sequence != 2 {
		t.Fatalf("state %+v", states[1])
	}
	waitFor(t, "profile removal", func() bool { return profileCount(t, h.root) == 0 })
}

func TestAProcessExitIsAPageCrash(t *testing.T) {
	h := newHarness(t, nil)
	browser := h.openAndLand(testSessionID)
	browser.exit()
	states := h.events.states(t, 2)
	if states[1].State != "failed" || states[1].FailureCode != "page_crashed" || states[1].Sequence != 2 {
		t.Fatalf("state %+v", states[1])
	}
	waitFor(t, "profile removal", func() bool { return profileCount(t, h.root) == 0 })
	h.manager.Close(testSessionID)
	h.events.quiet(t, 2, 50*time.Millisecond)
}

func TestATargetCrashIsAPageCrash(t *testing.T) {
	for _, method := range []string{"Target.targetCrashed", "Target.targetDestroyed"} {
		h := newHarness(t, nil)
		browser := h.openAndLand(testSessionID)
		browser.emit("", method, map[string]any{"targetId": "PAGE"})
		states := h.events.states(t, 2)
		if states[1].State != "failed" || states[1].FailureCode != "page_crashed" {
			t.Fatalf("%s: state %+v", method, states[1])
		}
		waitFor(t, "browser exit", func() bool {
			select {
			case <-browser.Exited():
				return true
			default:
				return false
			}
		})
	}
}

func TestACrashOfAnotherTargetIsIgnored(t *testing.T) {
	h := newHarness(t, nil)
	browser := h.openAndLand(testSessionID)
	browser.emit("", "Target.targetCrashed", map[string]any{"targetId": "OTHER"})
	h.events.quiet(t, 1, 50*time.Millisecond)
}

func TestShutdownClosesEverySession(t *testing.T) {
	h := newHarness(t, nil)
	h.openAndLand(testSessionID)
	h.openAndLand(testOtherID)
	h.manager.Shutdown()
	states := h.events.states(t, 4)
	closed := map[string]int{}
	for _, state := range states {
		if state.State == "closed" {
			closed[state.BrowserSessionID] = state.Sequence
		}
	}
	if closed[testSessionID] != 2 || closed[testOtherID] != 2 {
		t.Fatalf("states %+v", states)
	}
	if profileCount(t, h.root) != 0 {
		t.Fatal("profiles remain after shutdown")
	}
	if err := h.manager.Open("late", openOperation(testSessionID, testToken)); err == nil {
		t.Fatal("open accepted after shutdown")
	}
}

func TestFetchInterceptionEnforcesThePolicy(t *testing.T) {
	h := newHarness(t, nil)
	browser := h.openAndLand(testSessionID)
	paused := []struct {
		id, url, resourceType string
		allowed               bool
	}{
		{"r1", "https://edge.preview.test/app.js", "Script", true},
		{"r2", "https://cdn.assets.test/x.css", "Stylesheet", true},
		{"r3", "https://blocked.example/x.js?k=v", "Script", false},
		{"r4", "http://edge.preview.test/img.png", "Image", false},
		{"r5", "https://cdn.assets.test/frame", "Document", false},
		{"r6", "https://edge.preview.test/frame", "Document", true},
		{"r7", "data:image/png;base64,AA", "Image", true},
	}
	for _, request := range paused {
		browser.emit("S1", "Fetch.requestPaused", map[string]any{"requestId": request.id, "resourceType": request.resourceType, "request": map[string]any{"url": request.url, "method": "GET"}})
	}
	waitFor(t, "decisions", func() bool {
		return len(browser.callsTo("Fetch.continueRequest"))+len(browser.callsTo("Fetch.failRequest")) == len(paused)
	})
	continued := strings.Builder{}
	for _, call := range browser.callsTo("Fetch.continueRequest") {
		continued.Write(call.Params)
	}
	failed := strings.Builder{}
	for _, call := range browser.callsTo("Fetch.failRequest") {
		if call.SessionID != "S1" || !strings.Contains(string(call.Params), `"errorReason":"BlockedByClient"`) {
			t.Fatalf("fail call %+v", call)
		}
		failed.Write(call.Params)
	}
	for _, request := range paused {
		target := &continued
		if !request.allowed {
			target = &failed
		}
		if !strings.Contains(target.String(), `"`+request.id+`"`) {
			t.Fatalf("%s not decided as allowed=%v", request.id, request.allowed)
		}
	}
	errors := reportedNetworkErrors(h.manager.session(testSessionID))
	if len(errors) != 3 {
		t.Fatalf("network errors %+v", errors)
	}
	if errors[0].Host != "blocked.example" || errors[0].Path != "/x.js?k=v" || errors[0].ErrorCode != "blocked_by_policy" || errors[0].Method != "GET" {
		t.Fatalf("first error %+v", errors[0])
	}
}

func TestDialogsAreDismissed(t *testing.T) {
	h := newHarness(t, nil)
	browser := h.openAndLand(testSessionID)
	browser.emit("S1", "Page.javascriptDialogOpening", map[string]any{"type": "alert", "message": "hi"})
	waitFor(t, "dialog", func() bool { return len(browser.callsTo("Page.handleJavaScriptDialog")) == 1 })
	call := browser.callsTo("Page.handleJavaScriptDialog")[0]
	if call.SessionID != "S1" || !strings.Contains(string(call.Params), `"accept":false`) {
		t.Fatalf("dialog call %+v", call)
	}
}

func TestPopupsAreClosedAndReported(t *testing.T) {
	h := newHarness(t, nil)
	browser := h.openAndLand(testSessionID)
	browser.emit("", "Target.targetCreated", map[string]any{"targetInfo": map[string]any{"targetId": "POPUP", "type": "page", "openerId": "PAGE", "url": "about:blank"}})
	browser.emit("", "Target.targetCreated", map[string]any{"targetInfo": map[string]any{"targetId": "STRAY", "type": "page", "url": "about:blank"}})
	browser.emit("", "Target.targetCreated", map[string]any{"targetInfo": map[string]any{"targetId": "PAGE", "type": "page", "url": "about:blank"}})
	browser.emit("", "Target.targetCreated", map[string]any{"targetInfo": map[string]any{"targetId": "W", "type": "service_worker", "url": "https://edge.preview.test/sw.js"}})
	waitFor(t, "popup close", func() bool { return len(browser.callsTo("Target.closeTarget")) == 2 })
	time.Sleep(20 * time.Millisecond)
	closed := ""
	for _, call := range browser.callsTo("Target.closeTarget") {
		closed += string(call.Params)
	}
	if !strings.Contains(closed, "POPUP") || !strings.Contains(closed, "STRAY") || strings.Contains(closed, `"PAGE"`) || strings.Contains(closed, `"W"`) {
		t.Fatalf("closed %s", closed)
	}
	console := reportedConsole(h.manager.session(testSessionID))
	if len(console) != 1 || console[0].Level != "warning" || console[0].Text != "popup blocked" || console[0].Path != "/" {
		t.Fatalf("console %+v", console)
	}
	h.events.quiet(t, 1, 20*time.Millisecond)
}

func TestTargetsThatExistBeforeThePageAreClosed(t *testing.T) {
	h := newHarness(t, nil)
	h.engine.configure = func(browser *fakeBrowser) {
		browser.emit("", "Target.targetCreated", map[string]any{"targetInfo": map[string]any{"targetId": "INITIAL", "type": "page", "url": "about:blank"}})
	}
	browser := h.openAndLand(testSessionID)
	waitFor(t, "initial target close", func() bool { return len(browser.callsTo("Target.closeTarget")) == 1 })
	if !strings.Contains(string(browser.callsTo("Target.closeTarget")[0].Params), "INITIAL") {
		t.Fatal("wrong target closed")
	}
}

func TestConsoleMessagesAreCollected(t *testing.T) {
	h := newHarness(t, nil)
	browser := h.openAndLand(testSessionID)
	browser.emit("S1", "Runtime.consoleAPICalled", map[string]any{"type": "error", "args": []any{map[string]any{"type": "string", "value": "bad thing"}, map[string]any{"type": "number", "value": 3}}})
	browser.emit("S1", "Runtime.consoleAPICalled", map[string]any{"type": "debug", "args": []any{map[string]any{"type": "object", "description": "Object"}}})
	browser.emit("S1", "Log.entryAdded", map[string]any{"entry": map[string]any{"level": "verbose", "text": "noise"}})
	waitFor(t, "console", func() bool { return len(h.manager.session(testSessionID).observations.consoleEntries()) == 3 })
	console := reportedConsole(h.manager.session(testSessionID))
	if console[0].Level != "error" || console[0].Text != "bad thing 3" || console[1].Level != "log" || console[1].Text != "Object" || console[2].Level != "log" {
		t.Fatalf("console %+v", console)
	}
}

func TestObservationsAreBounded(t *testing.T) {
	var observations observations
	for range 250 {
		observations.addConsole(consoleEntry("log", strings.Repeat("x", 20000), "/"))
	}
	entries := observations.consoleEntries()
	if len(entries) != 200 || !observations.consoleTruncated() || len(entries[0].text.text) != 1024+captureMargin || !entries[0].text.cut {
		t.Fatalf("entries %d truncated %v len %d", len(entries), observations.consoleTruncated(), len(entries[0].text.text))
	}
}
