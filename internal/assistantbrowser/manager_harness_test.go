package assistantbrowser

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const (
	testSessionID = "assistant_browser_0123456789abcdef0123456789abcdef"
	testOtherID   = "assistant_browser_fedcba9876543210fedcba9876543210"
	testToken     = "tok_sentinel_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	testToken2    = "tok_sentinel_BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
)

var testStart = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

type eventLog struct {
	mu     sync.Mutex
	events []any
	signal chan struct{}
}

func newEventLog() *eventLog {
	return &eventLog{signal: make(chan struct{}, 1024)}
}

func (l *eventLog) emit(event any) {
	l.mu.Lock()
	l.events = append(l.events, event)
	l.mu.Unlock()
	l.signal <- struct{}{}
}

func (l *eventLog) all() []any {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]any(nil), l.events...)
}

func (l *eventLog) wait(t *testing.T, count int) []any {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		if events := l.all(); len(events) >= count {
			return events
		}
		select {
		case <-l.signal:
		case <-deadline:
			t.Fatalf("waited for %d events, have %+v", count, l.all())
		}
	}
}

func (l *eventLog) states(t *testing.T, count int) []v1.AssistantBrowserSessionStateEvent {
	t.Helper()
	var states []v1.AssistantBrowserSessionStateEvent
	for _, event := range l.wait(t, count) {
		state, ok := event.(v1.AssistantBrowserSessionStateEvent)
		if !ok {
			continue
		}
		if err := v1.ValidateAssistantBrowserSessionStateEvent(state); err != nil {
			t.Fatalf("invalid state event %+v: %v", state, err)
		}
		states = append(states, state)
	}
	return states
}

func (l *eventLog) quiet(t *testing.T, count int, wait time.Duration) {
	t.Helper()
	time.Sleep(wait)
	if events := l.all(); len(events) != count {
		t.Fatalf("expected %d events, have %+v", count, events)
	}
}

type harness struct {
	t       *testing.T
	engine  *fakeEngine
	clock   *fakeClock
	events  *eventLog
	root    string
	manager *Manager
}

func newHarness(t *testing.T, adjust func(*Config)) *harness {
	t.Helper()
	root, temp := testProfileRoots(t)
	h := &harness{t: t, engine: newFakeEngine(t), clock: newFakeClock(testStart), events: newEventLog(), root: root}
	cfg := Config{
		ChromiumPath: "/opt/chromium/chrome",
		MaxSessions:  2,
		ProfileRoot:  h.root,
		TempRoot:     temp,
		Launch:       h.engine.launch,
		Clock:        h.clock,
		Emit:         h.events.emit,
		CloseGrace:   200 * time.Millisecond,
		CloseLimit:   400 * time.Millisecond,
	}
	if adjust != nil {
		adjust(&cfg)
	}
	h.manager = NewManager(cfg)
	t.Cleanup(h.manager.Shutdown)
	return h
}

func openOperation(sessionID, token string) v1.AssistantBrowserSessionOpenOperation {
	return v1.AssistantBrowserSessionOpenOperation{
		SchemaVersion:    1,
		BrowserSessionID: sessionID,
		Engine:           v1.AssistantBrowserEngineChromium,
		Profile:          v1.AssistantBrowserProfileEphemeral,
		Viewport:         v1.AssistantBrowserViewport{Width: 1280, Height: 800},
		Preview:          v1.AssistantBrowserPreview{Origin: "https://edge.preview.test", AuthPath: v1.AssistantBrowserAuthPath},
		Access:           v1.AssistantBrowserAccess{Token: token, ExpiresAt: testStart.Add(5 * time.Minute).Format("2006-01-02T15:04:05Z")},
		Egress:           v1.AssistantBrowserEgress{NavigationOrigins: []string{"https://edge.preview.test"}, SubresourceHosts: []string{"cdn.assets.test"}},
		Limits:           v1.AssistantBrowserSessionLimits{DeadlineAt: testStart.Add(30 * time.Minute).Format("2006-01-02T15:04:05Z"), MaxActions: 200},
	}
}

func (h *harness) open(sessionID string) *fakeBrowser {
	h.t.Helper()
	if err := h.manager.Open("msg-"+sessionID, openOperation(sessionID, testToken)); err != nil {
		h.t.Fatalf("open: %v", err)
	}
	return h.engine.waitLaunch(h.t)
}

func (h *harness) openAndLand(sessionID string) *fakeBrowser {
	h.t.Helper()
	before := len(h.events.all())
	browser := h.open(sessionID)
	states := h.events.states(h.t, before+1)
	last := states[len(states)-1]
	if last.State != v1.AssistantBrowserSessionOpened {
		h.t.Fatalf("state %+v", last)
	}
	return browser
}

func authURL(token string) string {
	return "https://edge.preview.test/__meltora/auth?t=" + token + "&r=/"
}

func assertNoSecret(t *testing.T, events []any) {
	t.Helper()
	raw, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "tok_sentinel") {
		t.Fatalf("token reached an event: %s", raw)
	}
}

func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
