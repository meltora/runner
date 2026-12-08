package assistantbrowser

import (
	"context"
	"errors"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const (
	testActionA = "assistant_browser_action_0123456789abcdef0123456789abcdef"
	testActionB = "assistant_browser_action_1123456789abcdef0123456789abcdef"
	testActionC = "assistant_browser_action_2123456789abcdef0123456789abcdef"
)

func actionOperation(sessionID, actionID string, index int) v1.AssistantBrowserActionOperation {
	return v1.AssistantBrowserActionOperation{
		SchemaVersion:    1,
		BrowserSessionID: sessionID,
		ActionID:         actionID,
		ActionIndex:      index,
		DeadlineAt:       testStart.Add(time.Minute).Format("2006-01-02T15:04:05Z"),
		Action:           v1.AssistantBrowserAction{Kind: "snapshot"},
	}
}

func completedResult(context.Context, *Page, v1.AssistantBrowserActionOperation) v1.AssistantBrowserActionResultEvent {
	return v1.AssistantBrowserActionResultEvent{Outcome: v1.AssistantBrowserActionCompleted, DurationMS: 5, Page: &v1.AssistantBrowserPage{Origin: "https://edge.preview.test", Path: "/", Title: "t"}}
}

func actionResults(events []any) []v1.AssistantBrowserActionResultEvent {
	var results []v1.AssistantBrowserActionResultEvent
	for _, event := range events {
		if result, ok := event.(v1.AssistantBrowserActionResultEvent); ok {
			results = append(results, result)
		}
	}
	return results
}

func TestActionsWithoutAnExecutorAreUnsupported(t *testing.T) {
	h := newHarness(t, nil)
	h.openAndLand(testSessionID)
	if err := h.manager.Action(actionOperation(testSessionID, testActionA, 1)); !errors.Is(err, ErrActionsUnsupported) {
		t.Fatalf("err %v", err)
	}
}

func TestAnActionForAnUnknownSessionIsInvalid(t *testing.T) {
	h := newHarness(t, func(cfg *Config) { cfg.ExecuteAction = completedResult })
	if err := h.manager.Action(actionOperation(testSessionID, testActionA, 1)); !errors.Is(err, ErrUnknownSession) {
		t.Fatalf("err %v", err)
	}
}

func TestActionResultsShareTheSessionSequence(t *testing.T) {
	h := newHarness(t, func(cfg *Config) { cfg.ExecuteAction = completedResult })
	h.openAndLand(testSessionID)
	if err := h.manager.Action(actionOperation(testSessionID, testActionA, 1)); err != nil {
		t.Fatal(err)
	}
	h.events.wait(t, 2)
	if err := h.manager.Action(actionOperation(testSessionID, testActionB, 2)); err != nil {
		t.Fatal(err)
	}
	events := h.events.wait(t, 3)
	results := actionResults(events)
	if len(results) != 2 || results[0].Sequence != 2 || results[1].Sequence != 3 {
		t.Fatalf("results %+v", results)
	}
	for _, result := range results {
		if result.Kind != v1.AssistantBrowserActionResultEventKind || result.SchemaVersion != 1 || result.BrowserSessionID != testSessionID {
			t.Fatalf("result %+v", result)
		}
		if err := v1.ValidateAssistantBrowserActionResultEvent(result); err != nil {
			t.Fatalf("invalid result: %v", err)
		}
	}
	h.manager.Close(testSessionID)
	states := h.events.states(t, 4)
	if states[len(states)-1].Sequence != 4 {
		t.Fatalf("close sequence %+v", states)
	}
}

func TestARepeatedLatestActionResendsTheStoredResult(t *testing.T) {
	h := newHarness(t, func(cfg *Config) { cfg.ExecuteAction = completedResult })
	h.openAndLand(testSessionID)
	if err := h.manager.Action(actionOperation(testSessionID, testActionA, 1)); err != nil {
		t.Fatal(err)
	}
	h.events.wait(t, 2)
	if err := h.manager.Action(actionOperation(testSessionID, testActionA, 1)); err != nil {
		t.Fatal(err)
	}
	results := actionResults(h.events.wait(t, 3))
	if len(results) != 2 || results[0] != results[1] {
		t.Fatalf("results %+v", results)
	}
	if err := h.manager.Action(actionOperation(testSessionID, testActionB, 2)); err != nil {
		t.Fatal(err)
	}
	h.events.wait(t, 4)
	if err := h.manager.Action(actionOperation(testSessionID, testActionA, 1)); err != nil {
		t.Fatalf("older action: %v", err)
	}
	h.events.quiet(t, 4, 50*time.Millisecond)
}

func TestASecondConcurrentActionIsBusy(t *testing.T) {
	release := make(chan struct{})
	h := newHarness(t, func(cfg *Config) {
		cfg.ExecuteAction = func(ctx context.Context, page *Page, op v1.AssistantBrowserActionOperation) v1.AssistantBrowserActionResultEvent {
			<-release
			return completedResult(ctx, page, op)
		}
	})
	defer close(release)
	h.openAndLand(testSessionID)
	if err := h.manager.Action(actionOperation(testSessionID, testActionA, 1)); err != nil {
		t.Fatal(err)
	}
	if err := h.manager.Action(actionOperation(testSessionID, testActionB, 2)); !errors.Is(err, ErrSessionBusy) {
		t.Fatalf("err %v", err)
	}
	if err := h.manager.Action(actionOperation(testSessionID, testActionA, 1)); err != nil {
		t.Fatalf("resend of the running action: %v", err)
	}
}

func TestAnActionBeforeOpenedIsBusy(t *testing.T) {
	h := newHarness(t, func(cfg *Config) { cfg.ExecuteAction = completedResult })
	h.engine.configure = func(browser *fakeBrowser) { browser.navigate = func(string) (string, string) { return "", "" } }
	h.open(testSessionID)
	if err := h.manager.Action(actionOperation(testSessionID, testActionA, 1)); !errors.Is(err, ErrSessionBusy) {
		t.Fatalf("err %v", err)
	}
}

func TestAPendingActionOfAClosingSessionGetsNoResult(t *testing.T) {
	started := make(chan struct{})
	h := newHarness(t, func(cfg *Config) {
		cfg.ExecuteAction = func(ctx context.Context, page *Page, op v1.AssistantBrowserActionOperation) v1.AssistantBrowserActionResultEvent {
			close(started)
			<-ctx.Done()
			return completedResult(ctx, page, op)
		}
	})
	h.openAndLand(testSessionID)
	if err := h.manager.Action(actionOperation(testSessionID, testActionC, 1)); err != nil {
		t.Fatal(err)
	}
	<-started
	h.manager.Close(testSessionID)
	states := h.events.states(t, 2)
	if states[1].State != "closed" || states[1].Sequence != 2 {
		t.Fatalf("state %+v", states[1])
	}
	h.events.quiet(t, 2, 50*time.Millisecond)
	if len(actionResults(h.events.all())) != 0 {
		t.Fatal("a closing session reported an action result")
	}
}

func TestPageCallsGoToThePageSession(t *testing.T) {
	h := newHarness(t, func(cfg *Config) {
		cfg.ExecuteAction = func(ctx context.Context, page *Page, op v1.AssistantBrowserActionOperation) v1.AssistantBrowserActionResultEvent {
			_ = page.Call(ctx, "Accessibility.getFullAXTree", nil, nil)
			return completedResult(ctx, page, op)
		}
	})
	browser := h.openAndLand(testSessionID)
	if err := h.manager.Action(actionOperation(testSessionID, testActionA, 1)); err != nil {
		t.Fatal(err)
	}
	h.events.wait(t, 2)
	calls := browser.callsTo("Accessibility.getFullAXTree")
	if len(calls) != 1 || calls[0].SessionID != "S1" {
		t.Fatalf("calls %+v", calls)
	}
}
