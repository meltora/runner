package assistantbrowser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func TestActionsBeyondTheSessionLimitAreInvalid(t *testing.T) {
	h := newActionHarness(t, func(op *v1.AssistantBrowserSessionOpenOperation) { op.Limits.MaxActions = 2 })
	first := h.act(v1.AssistantBrowserAction{Kind: "console"})
	second := h.act(v1.AssistantBrowserAction{Kind: "console"})
	if first.Sequence != 2 || second.Sequence != 3 {
		t.Fatalf("sequences %d %d", first.Sequence, second.Sequence)
	}
	third := actionOperation(testSessionID, actionIDFor(3), 3)
	third.Action = v1.AssistantBrowserAction{Kind: "console"}
	if err := h.manager.Action(third); !errors.Is(err, ErrInvalidOperation) {
		t.Fatalf("third action %v", err)
	}
	resent := actionOperation(testSessionID, actionIDFor(2), 2)
	resent.Action = v1.AssistantBrowserAction{Kind: "console"}
	if err := h.manager.Action(resent); err != nil {
		t.Fatalf("resend after the limit %v", err)
	}
}

func TestAnActionIndexPastTheLimitIsInvalid(t *testing.T) {
	h := newActionHarness(t, func(op *v1.AssistantBrowserSessionOpenOperation) { op.Limits.MaxActions = 2 })
	op := actionOperation(testSessionID, actionIDFor(3), 3)
	if err := h.manager.Action(op); !errors.Is(err, ErrInvalidOperation) {
		t.Fatalf("err %v", err)
	}
}

func TestSignInWithoutACredentialFillsNothing(t *testing.T) {
	h := newActionHarness(t, nil)
	result := h.act(v1.AssistantBrowserAction{Kind: "sign_in", AccountID: "acct", PasswordRef: "e1"})
	if result.Outcome != v1.AssistantBrowserActionFailed || result.FailureCode != v1.AssistantBrowserFailureSignInFieldInvalid {
		t.Fatalf("result %+v", result)
	}
	if calls := h.browser.callsTo("Input.insertText"); len(calls) != 0 {
		t.Fatalf("insert %+v", calls)
	}
}

func TestTheActionDeadlineEndsAnActionWithATimeout(t *testing.T) {
	h := newActionHarness(t, nil)
	h.navigateTo("L5", 200, "", false)
	op := actionOperation(testSessionID, actionIDFor(1), 1)
	op.DeadlineAt = h.clock.Now().Add(2 * time.Second).Format(protocolTimestampLayout)
	op.Action = v1.AssistantBrowserAction{Kind: "open", Path: "/hang"}
	started := h.clock.Now()
	result := h.run(op)
	if result.FailureCode != failureActionTimeout || result.Outcome != v1.AssistantBrowserActionFailed {
		t.Fatalf("result %+v", result)
	}
	if elapsed := h.clock.Now().Sub(started); elapsed > 10*time.Second {
		t.Fatalf("deadline ignored, %s passed", elapsed)
	}
}

func TestAnInvalidResultBecomesAPageCrash(t *testing.T) {
	h := newHarness(t, func(cfg *Config) {
		cfg.ExecuteAction = func(context.Context, *Page, v1.AssistantBrowserActionOperation) v1.AssistantBrowserActionResultEvent {
			return v1.AssistantBrowserActionResultEvent{Outcome: v1.AssistantBrowserActionCompleted, DurationMS: 9, Page: &v1.AssistantBrowserPage{Origin: "nope", Path: "x"}}
		}
	})
	h.openAndLand(testSessionID)
	if err := h.manager.Action(actionOperation(testSessionID, testActionA, 1)); err != nil {
		t.Fatal(err)
	}
	result := actionResults(h.events.wait(t, 2))[0]
	if result.Outcome != v1.AssistantBrowserActionFailed || result.FailureCode != failurePageCrashed || result.Page != nil || result.DurationMS != 9 || result.Sequence != 2 {
		t.Fatalf("result %+v", result)
	}
	if err := v1.ValidateAssistantBrowserActionResultEvent(result); err != nil {
		t.Fatal(err)
	}
}

type lockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

func TestNoActionResultOrLogCarriesTheAccessToken(t *testing.T) {
	logs := &lockedBuffer{}
	h := newConfiguredActionHarness(t, func(cfg *Config) {
		cfg.Logger = slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}, nil)
	encoded := "%74ok_sentinel_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	h.land("L7", "https://edge.preview.test/u/"+testToken+"?next="+encoded)
	h.page.mu.Lock()
	h.page.title = "Welcome " + testToken
	h.page.bodyText = "body " + testToken
	h.page.mu.Unlock()
	h.page.addElement(&fakeElement{backendID: 21})
	link := axTreeNode("2", "1", "link", "Reset "+testToken, 21)
	link["value"] = map[string]any{"value": "https://edge.preview.test/r?t=" + encoded}
	h.page.setTree(axTreeNode("1", "", "RootWebArea", testToken, 1, "2"), link)
	h.browser.emit("S1", "Runtime.consoleAPICalled", map[string]any{"type": "error", "args": []any{map[string]any{"type": "string", "value": "token=" + testToken + " " + encoded + " " + strings.Repeat("x", 1010) + testToken}}})
	h.browser.emit("S1", "Runtime.exceptionThrown", map[string]any{"exceptionDetails": map[string]any{"exception": map[string]any{"description": "Error: " + testToken}}})
	h.browser.emit("S1", "Network.requestWillBeSent", map[string]any{"requestId": "n1", "type": "Fetch", "request": map[string]any{"url": "https://edge.preview.test/api/" + testToken + "?k=" + encoded, "method": "GET"}})
	h.browser.emit("S1", "Network.responseReceived", map[string]any{"requestId": "n1", "type": "Fetch", "response": map[string]any{"url": "https://edge.preview.test/api/" + testToken + "?k=" + encoded, "status": 401}})
	h.browser.emit("S1", "Fetch.requestPaused", map[string]any{"requestId": "f1", "resourceType": "Script", "request": map[string]any{"url": "https://" + testToken + ".evil.example/" + testToken, "method": "GET"}})
	session := h.manager.session(testSessionID)
	waitFor(t, "observations", func() bool {
		return len(session.observations.consoleEntries()) == 2 && len(session.observations.networkErrors()) == 2
	})
	results := []v1.AssistantBrowserActionResultEvent{
		h.act(v1.AssistantBrowserAction{Kind: "snapshot"}),
		h.act(v1.AssistantBrowserAction{Kind: "console"}),
		h.act(v1.AssistantBrowserAction{Kind: "network_errors"}),
		h.act(v1.AssistantBrowserAction{Kind: "wait_for", Text: textOf("body")}),
		h.act(v1.AssistantBrowserAction{Kind: "click", Ref: "e2"}),
	}
	if len(results[1].Console.Entries) != 2 || len(results[2].NetworkErrors.Entries) != 2 || results[0].Snapshot == nil {
		t.Fatalf("missing sections %+v", results)
	}
	if host := results[2].NetworkErrors.Entries[1].Host; !strings.HasPrefix(host, "[redacted]") || !strings.HasSuffix(host, ".evil.example") {
		t.Fatalf("token host %+v", results[2].NetworkErrors.Entries[1])
	}
	assertNoSecret(t, h.events.all())
	raw, _ := json.Marshal(h.events.all())
	for _, fragment := range []string{"ok_sentinel_AAAA", "sentinel_AAAAAAAAAAAA"} {
		if strings.Contains(string(raw), fragment) || strings.Contains(logs.String(), fragment) {
			t.Fatalf("token fragment %q leaked: %s", fragment, raw)
		}
	}
	if strings.Contains(logs.String(), "tok_sentinel") {
		t.Fatal("token reached the log")
	}
}
