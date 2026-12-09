package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/previewhost"
)

const (
	obsRunning = previewhost.ContainerRunning
	obsStopped = previewhost.ContainerStopped
	obsMissing = previewhost.ContainerMissing
	obsForeign = previewhost.ContainerForeign
	obsError   = previewhost.ContainerError
)

func observation(statuses ...previewhost.ContainerRunStatus) previewhost.RunStateObservation {
	containers := make([]previewhost.ObservedContainer, len(statuses))
	for index, status := range statuses {
		role := previewhost.RunStateRoleService
		switch index {
		case 0:
			role = previewhost.RunStateRoleGateway
		case len(statuses) - 1:
			role = previewhost.RunStateRoleApp
		}
		containers[index] = previewhost.ObservedContainer{Role: role, Status: status}
	}
	return previewhost.RunStateObservation{PlanValid: true, Containers: containers}
}

func allObserved(status previewhost.ContainerRunStatus) previewhost.RunStateObservation {
	return observation(status, status, status)
}

type observingController struct {
	*runStateController
	obsMu        sync.Mutex
	observations map[string]previewhost.RunStateObservation
	hook         func(ctx context.Context, host journal.PreviewHost)
	ids          []string
}

func (c *observingController) HostedPreviewIDs(context.Context) ([]string, error) {
	c.record("list")
	c.obsMu.Lock()
	defer c.obsMu.Unlock()
	return slices.Clone(c.ids), nil
}

func (c *observingController) setObservation(previewID string, observed previewhost.RunStateObservation) {
	c.obsMu.Lock()
	c.observations[previewID] = observed
	c.obsMu.Unlock()
}

func (c *observingController) setHook(hook func(ctx context.Context, host journal.PreviewHost)) {
	c.obsMu.Lock()
	c.hook = hook
	c.obsMu.Unlock()
}

func (c *observingController) ObserveRunState(ctx context.Context, host journal.PreviewHost) previewhost.RunStateObservation {
	c.record("observe " + host.PreviewID)
	c.obsMu.Lock()
	hook := c.hook
	c.obsMu.Unlock()
	if hook != nil {
		hook(ctx, host)
	}
	c.obsMu.Lock()
	defer c.obsMu.Unlock()
	if observed, set := c.observations[host.PreviewID]; set {
		return observed
	}
	return allObserved(obsRunning)
}

func (c *observingController) observed() []string {
	var ids []string
	for _, entry := range c.entries() {
		if id, found := strings.CutPrefix(entry, "observe "); found {
			ids = append(ids, id)
		}
	}
	return ids
}

func (c *observingController) touched() []string {
	var other []string
	for _, entry := range c.entries() {
		if !strings.HasPrefix(entry, "observe ") && entry != "list" {
			other = append(other, entry)
		}
	}
	return other
}

type logCapture struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (c *logCapture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.Write(p)
}

func (c *logCapture) records(t *testing.T) []map[string]any {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	var records []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(c.buf.String()), "\n") {
		if line == "" {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		records = append(records, record)
	}
	return records
}

func (c *logCapture) messages(t *testing.T, level, msg string) []map[string]any {
	t.Helper()
	var selected []map[string]any
	for _, record := range c.records(t) {
		if record["level"] == level && record["msg"] == msg {
			selected = append(selected, record)
		}
	}
	return selected
}

type reconcileFixture struct {
	runStateFixture
	observer *observingController
	logs     *logCapture
	sent     *atomic.Int32
}

func newReconcileFixture(t *testing.T, mutate func(*journal.PreviewHost)) reconcileFixture {
	t.Helper()
	f := newRunStateFixture(t, mutate)
	observer := &observingController{runStateController: f.controller, observations: map[string]previewhost.RunStateObservation{}}
	f.d.previewHostController = observer
	logs := &logCapture{}
	f.d.logger = slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	sent := &atomic.Int32{}
	sink := f.d.eventSink
	f.d.eventSink = func(ctx context.Context, payload any) error {
		sent.Add(1)
		return sink(ctx, payload)
	}
	return reconcileFixture{runStateFixture: f, observer: observer, logs: logs, sent: sent}
}

func withRunState(state journal.PreviewHostRunState) func(*journal.PreviewHost) {
	return func(host *journal.PreviewHost) { host.RunState = state }
}

func (f reconcileFixture) pass(t *testing.T) {
	t.Helper()
	if err := f.d.reconcilePreviewHostRunStates(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func startPreviewHostLoopsForTest(t *testing.T, d *Daemon) context.CancelFunc {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	d.startPreviewHostLoops(ctx)
	t.Cleanup(func() {
		cancel()
		d.previewHostLoops.Wait()
	})
	return cancel
}

func waitUntil(t *testing.T, what string, done func() bool, detail ...func() string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			for _, describe := range detail {
				what += ": " + describe()
			}
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func awaitRunStatePasses(t *testing.T, d *Daemon, observer *observingController, passes int) {
	t.Helper()
	waitUntil(t, "the run state pass", func() bool { return len(observer.observed()) >= passes })
	d.previewHostRunStateMu.Lock()
	d.previewHostRunStateMu.Unlock()
}

func (f reconcileFixture) passInBackground() <-chan error {
	done := make(chan error, 1)
	go func() { done <- f.d.reconcilePreviewHostRunStates(context.Background()) }()
	return done
}
