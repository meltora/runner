package assistantbrowser

import (
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func TestSnapshotRefsContinueAcrossSnapshotsInASession(t *testing.T) {
	h := newActionHarness(t, nil)
	h.snapshotWithForm()
	second := h.snapshotWithForm()
	want := strings.Join([]string{
		`- RootWebArea "Home" [ref=e7]`,
		`  - heading "Welcome back" [ref=e8]`,
		`  - button "Save" [ref=e9]`,
		`  - textbox "Password" [ref=e10]`,
		`  - combobox "Plan" [ref=e11]`,
		`  - searchbox "Search" [ref=e12] [required]: shoes`,
	}, "\n")
	if second.Snapshot == nil || second.Snapshot.Text != want {
		t.Fatalf("second snapshot %+v", second.Snapshot)
	}
}

func TestRefsFromAnEarlierSnapshotFailElementNotFound(t *testing.T) {
	h := newActionHarness(t, nil)
	h.snapshotWithForm()
	h.snapshotWithForm()
	for _, action := range []v1.AssistantBrowserAction{
		{Kind: "click", Ref: "e3"},
		{Kind: "type", Ref: "e4", Text: textOf("x")},
		{Kind: "select", Ref: "e5", Values: []string{"pro"}},
		{Kind: "wait_for", Ref: "e3", TimeoutMS: 200},
	} {
		if result := h.act(action); result.FailureCode != failureElementNotFound || result.Outcome != v1.AssistantBrowserActionFailed {
			t.Fatalf("stale %s %s gave %+v", action.Kind, action.Ref, result)
		}
	}
	if calls := h.browser.callsTo("Input.dispatchMouseEvent"); len(calls) != 0 {
		t.Fatalf("stale click reached the page %+v", calls)
	}
}

func TestRefsFromTheLatestSnapshotResolve(t *testing.T) {
	h := newActionHarness(t, nil)
	h.snapshotWithForm()
	h.snapshotWithForm()
	if result := h.act(v1.AssistantBrowserAction{Kind: "click", Ref: "e9"}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("click %+v", result)
	}
	if scroll := h.browser.callsTo("DOM.scrollIntoViewIfNeeded"); len(scroll) != 1 || !strings.Contains(string(scroll[0].Params), `"backendNodeId":11`) {
		t.Fatalf("scroll %+v", scroll)
	}
	if result := h.act(v1.AssistantBrowserAction{Kind: "wait_for", Ref: "e9"}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("wait_for %+v", result)
	}
	if result := h.act(v1.AssistantBrowserAction{Kind: "select", Ref: "e11", Values: []string{"pro"}}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("select %+v", result)
	}
}

func TestSnapshotRefNumbersWrapAfterTheLargestRef(t *testing.T) {
	h := newActionHarness(t, nil)
	session := h.manager.session(testSessionID)
	session.mu.Lock()
	session.lastRef = maxSnapshotRefs - 2
	session.mu.Unlock()
	result := h.snapshotWithForm()
	want := strings.Join([]string{
		`- RootWebArea "Home" [ref=e999998]`,
		`  - heading "Welcome back" [ref=e999999]`,
		`  - button "Save" [ref=e1]`,
		`  - textbox "Password" [ref=e2]`,
		`  - combobox "Plan" [ref=e3]`,
		`  - searchbox "Search" [ref=e4] [required]: shoes`,
	}, "\n")
	if result.Snapshot == nil || result.Snapshot.Text != want {
		t.Fatalf("wrapped snapshot %+v", result.Snapshot)
	}
	if result := h.act(v1.AssistantBrowserAction{Kind: "click", Ref: "e1"}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("click wrapped ref %+v", result)
	}
	if result := h.act(v1.AssistantBrowserAction{Kind: "click", Ref: "e1000000"}); result.FailureCode != failureElementNotFound {
		t.Fatalf("ref past the cap %+v", result)
	}
	next := h.snapshotWithForm()
	if next.Snapshot == nil || !strings.HasPrefix(next.Snapshot.Text, `- RootWebArea "Home" [ref=e5]`) {
		t.Fatalf("after wrap %+v", next.Snapshot)
	}
}
