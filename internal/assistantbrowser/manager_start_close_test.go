package assistantbrowser

import (
	"context"
	"runtime"
	"sync"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/cdp"
)

type stalledProcess struct {
	exited chan struct{}
	once   sync.Once
	mu     sync.Mutex
	killed bool
	calls  chan string
}

func newStalledProcess() *stalledProcess {
	return &stalledProcess{exited: make(chan struct{}), calls: make(chan string, 64)}
}

func (p *stalledProcess) Call(ctx context.Context, sessionID, method string, params, result any) error {
	select {
	case p.calls <- method:
	default:
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-p.exited:
		return cdp.ErrClosed
	}
}

func (p *stalledProcess) Exited() <-chan struct{} { return p.exited }

func (p *stalledProcess) Kill() {
	p.mu.Lock()
	p.killed = true
	p.mu.Unlock()
	p.once.Do(func() { close(p.exited) })
}

func (p *stalledProcess) wasKilled() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.killed
}

func stalledHarness(t *testing.T) (*harness, *stalledProcess) {
	t.Helper()
	process := newStalledProcess()
	h := newHarness(t, func(cfg *Config) {
		cfg.Launch = func(LaunchSpec, func(cdp.Event)) (BrowserProcess, error) { return process, nil }
		cfg.CloseGrace = 0
		cfg.CloseLimit = 0
	})
	if err := h.manager.Open("msg-stalled", openOperation(testSessionID, testToken)); err != nil {
		t.Fatalf("open: %v", err)
	}
	select {
	case <-process.calls:
	case <-time.After(5 * time.Second):
		t.Fatal("start never called the browser")
	}
	return h, process
}

func awaitStates(t *testing.T, h *harness, count int, within time.Duration) []v1.AssistantBrowserSessionStateEvent {
	t.Helper()
	deadline := time.After(within)
	for {
		var states []v1.AssistantBrowserSessionStateEvent
		for _, event := range h.events.all() {
			if state, ok := event.(v1.AssistantBrowserSessionStateEvent); ok {
				states = append(states, state)
			}
		}
		if len(states) >= count {
			return states
		}
		select {
		case <-h.events.signal:
		case <-deadline:
			t.Fatalf("no %d state events within %v, have %+v", count, within, states)
		}
	}
}

func assertNoGoroutineLeak(t *testing.T, baseline int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > baseline {
		if time.Now().After(deadline) {
			buf := make([]byte, 1<<16)
			t.Fatalf("goroutines %d > baseline %d\n%s", runtime.NumGoroutine(), baseline, buf[:runtime.Stack(buf, true)])
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func assertStartInterruptedCleanly(t *testing.T, h *harness, process *stalledProcess, states []v1.AssistantBrowserSessionStateEvent) {
	t.Helper()
	if len(states) != 1 || states[0].State != v1.AssistantBrowserSessionClosed || states[0].FailureCode != "" || states[0].Sequence != 1 {
		t.Fatalf("states %+v", states)
	}
	if !process.wasKilled() {
		t.Fatal("browser process not killed")
	}
	waitFor(t, "profile and temp removal", func() bool { return profileCount(t, h.root) == 0 })
	waitFor(t, "session removal", func() bool { return h.manager.Active() == 0 })
	h.events.quiet(t, 1, 100*time.Millisecond)
}

func TestCloseDuringStartReportsClosedPromptly(t *testing.T) {
	baseline := runtime.NumGoroutine()
	h, process := stalledHarness(t)
	started := time.Now()
	h.manager.Close(testSessionID)
	states := awaitStates(t, h, 1, 2*time.Second)
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("closed after %v", elapsed)
	}
	assertStartInterruptedCleanly(t, h, process, states)
	assertNoGoroutineLeak(t, baseline)
}

func TestShutdownDuringStartReturnsPromptlyAndReportsClosed(t *testing.T) {
	baseline := runtime.NumGoroutine()
	h, process := stalledHarness(t)
	started := time.Now()
	h.manager.Shutdown()
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("shutdown returned after %v", elapsed)
	}
	states := awaitStates(t, h, 1, time.Second)
	assertStartInterruptedCleanly(t, h, process, states)
	assertNoGoroutineLeak(t, baseline)
}

type closingProcess struct {
	BrowserProcess
	method string
	before bool
	close  func()
	once   sync.Once
}

func (p *closingProcess) Call(ctx context.Context, sessionID, method string, params, result any) error {
	if method != p.method {
		return p.BrowserProcess.Call(ctx, sessionID, method, params, result)
	}
	if p.before {
		p.once.Do(p.close)
		return p.BrowserProcess.Call(ctx, sessionID, method, params, result)
	}
	err := p.BrowserProcess.Call(ctx, sessionID, method, params, result)
	p.once.Do(p.close)
	return err
}

func TestCloseRacingTheEndOfStartReportsOneClosed(t *testing.T) {
	cases := []struct {
		name   string
		method string
		before bool
	}{
		{"during the last start call", "Target.setAutoAttach", true},
		{"after the last start call", "Target.setAutoAttach", false},
		{"at the first navigation", "Page.navigate", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for range 20 {
				var h *harness
				h = newHarness(t, func(cfg *Config) {
					cfg.Launch = func(spec LaunchSpec, onEvent func(cdp.Event)) (BrowserProcess, error) {
						process, err := h.engine.launch(spec, onEvent)
						if err != nil {
							return nil, err
						}
						return &closingProcess{BrowserProcess: process, method: tc.method, before: tc.before, close: func() { h.manager.Close(testSessionID) }}, nil
					}
				})
				if err := h.manager.Open("msg-race", openOperation(testSessionID, testToken)); err != nil {
					t.Fatalf("open: %v", err)
				}
				browser := h.engine.waitLaunch(t)
				waitFor(t, "session end", func() bool { return h.manager.Active() == 0 })
				states := awaitStates(t, h, 1, 2*time.Second)
				terminal := 0
				for _, state := range states {
					if state.State == v1.AssistantBrowserSessionClosed || state.State == v1.AssistantBrowserSessionFailed {
						terminal++
					}
				}
				last := states[len(states)-1]
				if terminal != 1 || last.State != v1.AssistantBrowserSessionClosed || last.FailureCode != "" {
					t.Fatalf("states %+v", states)
				}
				select {
				case <-browser.Exited():
				default:
					t.Fatal("browser still running")
				}
				if profileCount(t, h.root) != 0 {
					t.Fatal("profile remains")
				}
				h.events.quiet(t, len(h.events.all()), 20*time.Millisecond)
			}
		})
	}
}
