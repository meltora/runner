package assistantbrowser

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/example/app-runner/internal/cdp"
)

type fakeCall struct {
	SessionID string
	Method    string
	Params    json.RawMessage
}

type fakeBrowser struct {
	t        testing.TB
	onEvent  func(cdp.Event)
	events   chan cdp.Event
	exited   chan struct{}
	exitOnce sync.Once

	mu            sync.Mutex
	calls         []fakeCall
	navigate      func(target string) (string, string)
	closeHangs    bool
	killed        bool
	getVersionErr error
	product       string
	handlers      map[string]fakeHandler
}

type fakeHandler func(params json.RawMessage) (any, error)

type fakeEngine struct {
	t         testing.TB
	mu        sync.Mutex
	browsers  []*fakeBrowser
	specs     []LaunchSpec
	launchErr error
	configure func(*fakeBrowser)
	launched  chan *fakeBrowser
}

func newFakeEngine(t testing.TB) *fakeEngine {
	return &fakeEngine{t: t, launched: make(chan *fakeBrowser, 16)}
}

func (e *fakeEngine) launch(spec LaunchSpec, onEvent func(cdp.Event)) (BrowserProcess, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.specs = append(e.specs, spec)
	if e.launchErr != nil {
		return nil, e.launchErr
	}
	browser := &fakeBrowser{
		t:       e.t,
		onEvent: onEvent,
		events:  make(chan cdp.Event, 1024),
		exited:  make(chan struct{}),
		product: "HeadlessChrome/153.0.8010.36",
		navigate: func(target string) (string, string) {
			parsed, _ := url.Parse(target)
			return "https://" + parsed.Host + "/", ""
		},
	}
	if e.configure != nil {
		e.configure(browser)
	}
	go browser.dispatch()
	e.browsers = append(e.browsers, browser)
	e.launched <- browser
	return browser, nil
}

func (e *fakeEngine) count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.browsers)
}

func (e *fakeEngine) spec(index int) LaunchSpec {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.specs[index]
}

func (e *fakeEngine) waitLaunch(t testing.TB) *fakeBrowser {
	t.Helper()
	select {
	case browser := <-e.launched:
		return browser
	case <-time.After(10 * time.Second):
		t.Fatal("no browser launched")
	}
	return nil
}

func (b *fakeBrowser) dispatch() {
	for {
		select {
		case event := <-b.events:
			b.onEvent(event)
		case <-b.exited:
			return
		}
	}
}

func (b *fakeBrowser) emit(sessionID, method string, params any) {
	raw, err := json.Marshal(params)
	if err != nil {
		b.t.Errorf("marshal: %v", err)
		return
	}
	b.events <- cdp.Event{SessionID: sessionID, Method: method, Params: raw}
}

func (b *fakeBrowser) Call(ctx context.Context, sessionID, method string, params, result any) error {
	select {
	case <-b.exited:
		return cdp.ErrClosed
	default:
	}
	raw, _ := json.Marshal(params)
	b.mu.Lock()
	b.calls = append(b.calls, fakeCall{SessionID: sessionID, Method: method, Params: raw})
	navigate := b.navigate
	closeHangs := b.closeHangs
	product := b.product
	versionErr := b.getVersionErr
	handler := b.handlers[method]
	b.mu.Unlock()
	if handler != nil {
		value, err := handler(raw)
		if err != nil {
			return err
		}
		return fill(result, value)
	}
	switch method {
	case "Browser.getVersion":
		if versionErr != nil {
			return versionErr
		}
		return fill(result, map[string]string{"product": product})
	case "Target.createTarget":
		return fill(result, map[string]string{"targetId": "PAGE"})
	case "Target.attachToTarget":
		return fill(result, map[string]string{"sessionId": "S1"})
	case "Page.navigate":
		var request struct {
			URL string `json:"url"`
		}
		_ = json.Unmarshal(raw, &request)
		landing, errorText := navigate(request.URL)
		if errorText != "" {
			return fill(result, map[string]string{"frameId": "MAIN", "errorText": errorText})
		}
		if landing != "" {
			b.emit("S1", "Page.frameNavigated", map[string]any{"frame": map[string]any{"id": "MAIN", "url": landing}})
		}
		return fill(result, map[string]string{"frameId": "MAIN"})
	case "Browser.close":
		if closeHangs {
			<-ctx.Done()
			return ctx.Err()
		}
		b.exit()
		return nil
	}
	return nil
}

func (b *fakeBrowser) Exited() <-chan struct{} { return b.exited }

func (b *fakeBrowser) Kill() {
	b.mu.Lock()
	b.killed = true
	b.mu.Unlock()
	b.exit()
}

func (b *fakeBrowser) exit() {
	b.exitOnce.Do(func() { close(b.exited) })
}

func (b *fakeBrowser) wasKilled() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.killed
}

func (b *fakeBrowser) callsTo(method string) []fakeCall {
	b.mu.Lock()
	defer b.mu.Unlock()
	var matched []fakeCall
	for _, call := range b.calls {
		if call.Method == method {
			matched = append(matched, call)
		}
	}
	return matched
}

func (b *fakeBrowser) handle(method string, handler fakeHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.handlers == nil {
		b.handlers = map[string]fakeHandler{}
	}
	b.handlers[method] = handler
}

func (b *fakeBrowser) setNavigate(navigate func(string) (string, string)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.navigate = navigate
}

func fill(result any, value any) error {
	if result == nil {
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return errors.New("fake marshal")
	}
	return json.Unmarshal(raw, result)
}
