package assistantbrowser

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func textOf(value string) *string { return &value }

func flag(value bool) *bool { return &value }

func (h *actionHarness) snapshotWithForm() v1.AssistantBrowserActionResultEvent {
	h.t.Helper()
	h.page.addElement(&fakeElement{backendID: 11, name: "Save"})
	h.page.addElement(&fakeElement{backendID: 12, name: "Password", password: true, probe: elementProbe{Found: true, Tag: "input", Visible: true, Editable: true, X: 5, Y: 6}})
	h.page.addElement(&fakeElement{backendID: 13, name: "Plan", probe: elementProbe{Found: true, Tag: "select", Visible: true, X: 7, Y: 8}})
	password := axTreeNode("4", "1", "textbox", "Password", 12)
	password["value"] = map[string]any{"value": "hunter2-visible"}
	h.page.addElement(&fakeElement{backendID: 15, name: "Search", probe: elementProbe{Found: true, Tag: "input", Visible: true, Editable: true}})
	search := axTreeNode("6", "1", "searchbox", "Search", 15)
	search["value"] = map[string]any{"value": "shoes"}
	search["properties"] = []map[string]any{{"name": "required", "value": map[string]any{"value": true}}, {"name": "focusable", "value": map[string]any{"value": true}}}
	h.page.setTree(
		axTreeNode("1", "", "RootWebArea", "Home", 1, "2", "3", "4", "5", "6"),
		axTreeNode("2", "1", "generic", "", 0, "21"),
		axTreeNode("21", "2", "heading", "Welcome\nback", 14),
		axTreeNode("3", "1", "button", "Save", 11),
		password,
		axTreeNode("5", "1", "combobox", "Plan", 13),
		search,
	)
	result := h.act(v1.AssistantBrowserAction{Kind: "snapshot"})
	if result.Outcome != v1.AssistantBrowserActionCompleted {
		h.t.Fatalf("snapshot %+v", result)
	}
	return result
}

func TestSnapshotRendersTheAccessibilityTreeWithRefs(t *testing.T) {
	h := newActionHarness(t, nil)
	result := h.snapshotWithForm()
	want := strings.Join([]string{
		`- RootWebArea "Home" [ref=e1]`,
		`  - heading "Welcome back" [ref=e2]`,
		`  - button "Save" [ref=e3]`,
		`  - textbox "Password" [ref=e4]`,
		`  - combobox "Plan" [ref=e5]`,
		`  - searchbox "Search" [ref=e6] [required]: shoes`,
	}, "\n")
	if result.Snapshot == nil || result.Snapshot.Text != want || result.Snapshot.Truncated {
		t.Fatalf("snapshot %+v", result.Snapshot)
	}
	if result.Page == nil || result.Page.Origin != "https://edge.preview.test" || result.Page.Path != "/" || result.Page.Title != "Home" {
		t.Fatalf("page %+v", result.Page)
	}
	if result.Screenshot != nil || result.Console != nil || result.NetworkErrors != nil {
		t.Fatalf("unexpected sections %+v", result)
	}
}

func TestSnapshotsAreTruncatedToTheSessionLimit(t *testing.T) {
	h := newActionHarness(t, func(op *v1.AssistantBrowserSessionOpenOperation) { op.Limits.MaxSnapshotBytes = 1024 })
	nodes := []map[string]any{axTreeNode("root", "", "RootWebArea", "Home", 1)}
	children := []string{}
	for index := range 200 {
		id := "n" + strings.Repeat("x", index)
		children = append(children, id)
		nodes = append(nodes, axTreeNode(id, "root", "link", "Item "+strings.Repeat("é", 7), 100+index))
	}
	nodes[0]["childIds"] = children
	h.page.setTree(nodes...)
	result := h.act(v1.AssistantBrowserAction{Kind: "snapshot"})
	if result.Snapshot == nil || !result.Snapshot.Truncated || len(result.Snapshot.Text) > 1024 || len(result.Snapshot.Text) < 1000 || !utf8.ValidString(result.Snapshot.Text) {
		t.Fatalf("snapshot %d %v", len(result.Snapshot.Text), result.Snapshot.Truncated)
	}
}

func TestClickDispatchesAMouseClickAtTheElementCentre(t *testing.T) {
	h := newActionHarness(t, nil)
	h.snapshotWithForm()
	result := h.act(v1.AssistantBrowserAction{Kind: "click", Ref: "e3"})
	if result.Outcome != v1.AssistantBrowserActionCompleted || result.FailureCode != "" {
		t.Fatalf("click %+v", result)
	}
	calls := h.browser.callsTo("Input.dispatchMouseEvent")
	if len(calls) != 3 || !strings.Contains(string(calls[1].Params), `"type":"mousePressed"`) || !strings.Contains(string(calls[1].Params), `"x":10`) || !strings.Contains(string(calls[2].Params), `"mouseReleased"`) {
		t.Fatalf("mouse calls %+v", calls)
	}
	if scroll := h.browser.callsTo("DOM.scrollIntoViewIfNeeded"); len(scroll) != 1 || !strings.Contains(string(scroll[0].Params), `"backendNodeId":11`) {
		t.Fatalf("scroll %+v", scroll)
	}
}

func TestClickWaitsForTheNavigationItStarts(t *testing.T) {
	h := newActionHarness(t, nil)
	h.snapshotWithForm()
	h.browser.handle("Input.dispatchMouseEvent", func(raw json.RawMessage) (any, error) {
		if strings.Contains(string(raw), "mouseReleased") {
			h.browser.emit("S1", "Network.requestWillBeSent", map[string]any{"requestId": "doc2", "loaderId": "L2", "frameId": "MAIN", "type": "Document", "request": map[string]any{"url": "https://edge.preview.test/next", "method": "GET"}})
			h.browser.emit("S1", "Network.responseReceived", map[string]any{"requestId": "doc2", "loaderId": "L2", "frameId": "MAIN", "type": "Document", "response": map[string]any{"url": "https://edge.preview.test/next", "status": 201}})
			h.browser.emit("S1", "Page.frameNavigated", map[string]any{"frame": map[string]any{"id": "MAIN", "loaderId": "L2", "url": "https://edge.preview.test/next"}})
			h.browser.emit("S1", "Network.loadingFinished", map[string]any{"requestId": "doc2"})
			h.browser.emit("S1", "Page.lifecycleEvent", map[string]any{"frameId": "MAIN", "loaderId": "L2", "name": "load"})
		}
		return map[string]any{}, nil
	})
	result := h.act(v1.AssistantBrowserAction{Kind: "click", Ref: "e3"})
	if result.Outcome != v1.AssistantBrowserActionCompleted || result.Page == nil || result.Page.Path != "/next" {
		t.Fatalf("click %+v page %+v", result, result.Page)
	}
}

func TestSubmitWaitsForTheNewDocumentToCommitAndLoad(t *testing.T) {
	h := newActionHarness(t, nil)
	h.snapshotWithForm()
	h.browser.handle("Input.dispatchKeyEvent", func(raw json.RawMessage) (any, error) {
		if strings.Contains(string(raw), "keyUp") {
			h.browser.emit("S1", "Network.requestWillBeSent", map[string]any{"requestId": "doc3", "loaderId": "L3", "frameId": "MAIN", "type": "Document", "request": map[string]any{"url": "https://edge.preview.test/results?q=x", "method": "GET"}})
			go func() {
				time.Sleep(50 * time.Millisecond)
				h.browser.emit("S1", "Page.frameNavigated", map[string]any{"frame": map[string]any{"id": "MAIN", "loaderId": "L3", "url": "https://edge.preview.test/results?q=x"}})
				h.browser.emit("S1", "Network.loadingFinished", map[string]any{"requestId": "doc3"})
				time.Sleep(50 * time.Millisecond)
				h.browser.emit("S1", "Page.lifecycleEvent", map[string]any{"frameId": "MAIN", "loaderId": "L3", "name": "load"})
			}()
		}
		return map[string]any{}, nil
	})
	result := h.act(v1.AssistantBrowserAction{Kind: "type", Ref: "e4", Text: textOf("x"), Submit: flag(true)})
	if result.Outcome != v1.AssistantBrowserActionCompleted || result.Page == nil || result.Page.Path != "/results?q=x" {
		t.Fatalf("submit %+v page %+v", result, result.Page)
	}
	h.browser.handle("Input.dispatchKeyEvent", func(raw json.RawMessage) (any, error) {
		if strings.Contains(string(raw), "keyUp") {
			h.browser.emit("S1", "Network.requestWillBeSent", map[string]any{"requestId": "doc4", "loaderId": "L4", "frameId": "MAIN", "type": "Document", "request": map[string]any{"url": "https://edge.preview.test/download", "method": "GET"}})
			h.browser.emit("S1", "Network.loadingFinished", map[string]any{"requestId": "doc4"})
		}
		return map[string]any{}, nil
	})
	result = h.act(v1.AssistantBrowserAction{Kind: "type", Ref: "e4", Text: textOf("y"), Submit: flag(true)})
	if result.Outcome != v1.AssistantBrowserActionCompleted || result.Page == nil || result.Page.Path != "/results?q=x" {
		t.Fatalf("uncommitted %+v page %+v", result, result.Page)
	}
}

func TestClickFailsForMissingAndUnusableElements(t *testing.T) {
	h := newActionHarness(t, nil)
	h.snapshotWithForm()
	if result := h.act(v1.AssistantBrowserAction{Kind: "click", Ref: "e99"}); result.FailureCode != failureElementNotFound || result.Outcome != v1.AssistantBrowserActionFailed {
		t.Fatalf("unknown ref %+v", result)
	}
	for _, probe := range []elementProbe{
		{Found: true, Tag: "button", Visible: false},
		{Found: true, Tag: "button", Visible: true, Disabled: true},
		{Found: true, Tag: "button", Visible: true, Covered: true},
	} {
		h.page.addElement(&fakeElement{backendID: 11, probe: probe})
		if result := h.act(v1.AssistantBrowserAction{Kind: "click", Ref: "e3"}); result.FailureCode != failureElementNotInteractable {
			t.Fatalf("probe %+v gave %+v", probe, result)
		}
	}
	h.page.addElement(&fakeElement{backendID: 11, probe: elementProbe{Found: false, Tag: "button"}})
	if result := h.act(v1.AssistantBrowserAction{Kind: "click", Ref: "e3"}); result.FailureCode != failureElementNotFound {
		t.Fatalf("detached %+v", result)
	}
	if calls := h.browser.callsTo("Input.dispatchMouseEvent"); len(calls) != 0 {
		t.Fatalf("clicked anyway %+v", calls)
	}
}

func TestTypeReplacesTheValueAndCanSubmit(t *testing.T) {
	h := newActionHarness(t, nil)
	h.snapshotWithForm()
	result := h.act(v1.AssistantBrowserAction{Kind: "type", Ref: "e4", Text: textOf("s3cret"), Submit: flag(true)})
	if result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("type %+v", result)
	}
	if focus := h.browser.callsTo("DOM.focus"); len(focus) != 1 || !strings.Contains(string(focus[0].Params), `"backendNodeId":12`) {
		t.Fatalf("focus %+v", focus)
	}
	if inserted := h.browser.callsTo("Input.insertText"); len(inserted) != 1 || !strings.Contains(string(inserted[0].Params), `"s3cret"`) {
		t.Fatalf("insert %+v", inserted)
	}
	keys := h.browser.callsTo("Input.dispatchKeyEvent")
	if len(keys) != 2 || !strings.Contains(string(keys[0].Params), `"key":"Enter"`) || !strings.Contains(string(keys[1].Params), `"keyUp"`) {
		t.Fatalf("keys %+v", keys)
	}
	h.page.mu.Lock()
	cleared := h.page.cleared
	h.page.mu.Unlock()
	if len(cleared) != 1 || cleared[0] != 12 {
		t.Fatalf("cleared %v", cleared)
	}
	empty := h.act(v1.AssistantBrowserAction{Kind: "type", Ref: "e4", Text: textOf("")})
	if empty.Outcome != v1.AssistantBrowserActionCompleted || len(h.browser.callsTo("Input.insertText")) != 1 || len(h.browser.callsTo("Input.dispatchKeyEvent")) != 2 {
		t.Fatalf("empty type %+v", empty)
	}
}

func TestTypeRefusesElementsThatAreNotEditable(t *testing.T) {
	h := newActionHarness(t, nil)
	h.snapshotWithForm()
	if result := h.act(v1.AssistantBrowserAction{Kind: "type", Ref: "e3", Text: textOf("x")}); result.FailureCode != failureElementNotInteractable {
		t.Fatalf("button %+v", result)
	}
	h.page.addElement(&fakeElement{backendID: 12, probe: elementProbe{Found: true, Tag: "input", Visible: true, Editable: true, ReadOnly: true}})
	if result := h.act(v1.AssistantBrowserAction{Kind: "type", Ref: "e4", Text: textOf("x")}); result.FailureCode != failureElementNotInteractable {
		t.Fatalf("read only %+v", result)
	}
	if len(h.browser.callsTo("Input.insertText")) != 0 {
		t.Fatal("typed into a refused element")
	}
}

func TestSelectChoosesOptionsOnSelectElements(t *testing.T) {
	h := newActionHarness(t, nil)
	h.snapshotWithForm()
	if result := h.act(v1.AssistantBrowserAction{Kind: "select", Ref: "e5", Values: []string{"pro"}}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("select %+v", result)
	}
	h.page.mu.Lock()
	selected := h.page.elements[13].selected
	h.page.mu.Unlock()
	if selected != "pro" {
		t.Fatalf("selected %q", selected)
	}
	if result := h.act(v1.AssistantBrowserAction{Kind: "select", Ref: "e5", Values: []string{"missing"}}); result.FailureCode != failureElementNotFound {
		t.Fatalf("missing option %+v", result)
	}
	if result := h.act(v1.AssistantBrowserAction{Kind: "select", Ref: "e3", Values: []string{"pro"}}); result.FailureCode != failureElementNotInteractable {
		t.Fatalf("not a select %+v", result)
	}
}
