package assistantbrowser

import (
	"context"
	"encoding/json"
	"log/slog"
	"runtime"
	"strings"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/cdp"
)

const panicSentinel = "Pan1cSentinel-7f3a"

func TestTheDeadlineDuringStartReportsClosedPromptly(t *testing.T) {
	baseline := runtime.NumGoroutine()
	h, process := stalledHarness(t)
	started := time.Now()
	h.clock.Advance(30 * time.Minute)
	states := awaitStates(t, h, 1, 2*time.Second)
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("closed after %v", elapsed)
	}
	assertStartInterruptedCleanly(t, h, process, states)
	assertNoGoroutineLeak(t, baseline)
}

func TestTheDeadlineAtTheEndOfStartReportsOneClosed(t *testing.T) {
	var h *harness
	h = newHarness(t, func(cfg *Config) {
		cfg.launch = func(spec LaunchSpec, onEvent func(cdp.Event)) (BrowserProcess, error) {
			process, err := h.engine.launch(spec, onEvent)
			if err != nil {
				return nil, err
			}
			return &closingProcess{BrowserProcess: process, method: "Target.setAutoAttach", close: func() { h.clock.Advance(30 * time.Minute) }}, nil
		}
	})
	if err := h.manager.Open("msg-deadline", openOperation(testSessionID, testToken)); err != nil {
		t.Fatalf("open: %v", err)
	}
	h.engine.waitLaunch(t)
	waitFor(t, "session end", func() bool { return h.manager.Active() == 0 })
	awaitStates(t, h, 1, 2*time.Second)
	time.Sleep(100 * time.Millisecond)
	states := awaitStates(t, h, 1, time.Second)
	terminal := 0
	for _, state := range states {
		if state.State == v1.AssistantBrowserSessionClosed || state.State == v1.AssistantBrowserSessionFailed {
			terminal++
			if state.State != v1.AssistantBrowserSessionClosed || state.FailureCode != "" {
				t.Fatalf("terminal %+v", state)
			}
		}
	}
	if terminal != 1 {
		t.Fatalf("states %+v", states)
	}
}

func TestAPanickingActionReportsPageCrashedWithoutItsMessage(t *testing.T) {
	logs := &lockedBuffer{}
	h := newHarness(t, func(cfg *Config) {
		cfg.Logger = slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
		cfg.ExecuteAction = func(context.Context, *Page, v1.AssistantBrowserActionOperation) v1.AssistantBrowserActionResultEvent {
			panic(panicSentinel)
		}
	})
	h.openAndLand(testSessionID)
	if err := h.manager.Action(actionOperation(testSessionID, testActionA, 1)); err != nil {
		t.Fatal(err)
	}
	results := actionResults(h.events.wait(t, 2))
	if len(results) != 1 || results[0].Outcome != v1.AssistantBrowserActionFailed || results[0].FailureCode != failurePageCrashed || results[0].Sequence != 2 {
		t.Fatalf("results %+v", results)
	}
	if err := v1.ValidateAssistantBrowserActionResultEvent(results[0]); err != nil {
		t.Fatalf("invalid result: %v", err)
	}
	if err := h.manager.Action(actionOperation(testSessionID, testActionB, 2)); err != nil {
		t.Fatalf("next action refused: %v", err)
	}
	waitFor(t, "second result", func() bool { return len(actionResults(h.events.all())) == 2 })
	text := logs.String()
	if !strings.Contains(text, "assistant browser action panicked") || strings.Contains(text, panicSentinel) {
		t.Fatalf("logs %s", text)
	}
	for _, event := range h.events.all() {
		if raw, _ := json.Marshal(event); strings.Contains(string(raw), panicSentinel) {
			t.Fatalf("event %+v", event)
		}
	}
}
