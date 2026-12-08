package daemon

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/assistantbrowser"
	"github.com/example/app-runner/internal/config"
)

type fakeBrowserSessions struct {
	mu        sync.Mutex
	openErr   error
	actionErr error
	opens     []string
	reopens   []string
	actions   []string
	closes    []string
	shutdowns int
	onStop    func()
}

func (f *fakeBrowserSessions) Open(messageID string, op v1.AssistantBrowserSessionOpenOperation) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opens = append(f.opens, messageID+"/"+op.BrowserSessionID)
	return f.openErr
}

func (f *fakeBrowserSessions) Reopen(messageID string, op v1.AssistantBrowserSessionOpenOperation) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reopens = append(f.reopens, messageID+"/"+op.Access.Token)
}

func (f *fakeBrowserSessions) Close(sessionID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closes = append(f.closes, sessionID)
}

func (f *fakeBrowserSessions) Action(op v1.AssistantBrowserActionOperation) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actions = append(f.actions, op.ActionID)
	return f.actionErr
}

func (f *fakeBrowserSessions) Shutdown() {
	f.mu.Lock()
	f.shutdowns++
	stop := f.onStop
	f.mu.Unlock()
	if stop != nil {
		stop()
	}
}

const browserFixtureSessionID = "assistant_browser_0123456789abcdef0123456789abcdef"

func sendBrowserCommand(t *testing.T, d *Daemon, id, fixture string, edit func(map[string]any)) browserAck {
	t.Helper()
	payload := browserFixturePayload(t, "valid", fixture)
	if edit != nil {
		edit(browserOperation(payload))
	}
	if err := d.OnCommand(context.Background(), commandEnvelope(id, payload)); err != nil {
		t.Fatal(err)
	}
	receipt := browserReceipt(t, d, id, payload)
	return browserAck{status: receipt.AckStatus, reason: receipt.AckReasonCode}
}

type browserAck struct {
	status string
	reason v1.CommandAckReasonCode
}

func (r browserAck) accepted() bool { return r.status == string(v1.CommandAckAccepted) }

func (r browserAck) rejectedFor(reason v1.CommandAckReasonCode) bool {
	return r.status == string(v1.CommandAckRejected) && r.reason == reason
}

func TestAssistantBrowserCommandsReachTheSessionManager(t *testing.T) {
	d, _ := browserDaemon(t)
	fake := &fakeBrowserSessions{}
	useReadyAssistantBrowser(d, fake)
	if r := sendBrowserCommand(t, d, "open-1", "command--assistant-browser-session-open.json", nil); !r.accepted() {
		t.Fatalf("open receipt=%+v", r)
	}
	if r := sendBrowserCommand(t, d, "action-1", "command--assistant-browser-action-type.json", nil); !r.accepted() {
		t.Fatalf("action receipt=%+v", r)
	}
	if r := sendBrowserCommand(t, d, "close-1", "command--assistant-browser-session-close.json", nil); !r.accepted() {
		t.Fatalf("close receipt=%+v", r)
	}
	if len(fake.opens) != 1 || fake.opens[0] != "open-1/"+browserFixtureSessionID {
		t.Fatalf("opens=%v", fake.opens)
	}
	if len(fake.actions) != 1 || len(fake.closes) != 1 || fake.closes[0] != browserFixtureSessionID {
		t.Fatalf("actions=%v closes=%v", fake.actions, fake.closes)
	}
}

func TestAssistantBrowserManagerErrorsMapToAckReasons(t *testing.T) {
	cases := []struct {
		name    string
		fixture string
		open    error
		action  error
		want    v1.CommandAckReasonCode
	}{
		{"open at the session limit", "command--assistant-browser-session-open.json", assistantbrowser.ErrSessionLimit, nil, v1.CommandAckReasonRunnerBusy},
		{"open of an existing session", "command--assistant-browser-session-open.json", assistantbrowser.ErrSessionExists, nil, v1.CommandAckReasonInvalidCommand},
		{"open the manager cannot plan", "command--assistant-browser-session-open.json", assistantbrowser.ErrInvalidOperation, nil, v1.CommandAckReasonInvalidCommand},
		{"open while stopping", "command--assistant-browser-session-open.json", assistantbrowser.ErrStopped, nil, v1.CommandAckReasonRunnerDraining},
		{"action for an unknown session", "command--assistant-browser-action-type.json", nil, assistantbrowser.ErrUnknownSession, v1.CommandAckReasonInvalidCommand},
		{"action before actions ship", "command--assistant-browser-action-type.json", nil, assistantbrowser.ErrActionsUnsupported, v1.CommandAckReasonUnsupportedCommand},
		{"action while another runs", "command--assistant-browser-action-type.json", nil, assistantbrowser.ErrSessionBusy, v1.CommandAckReasonRunnerBusy},
		{"action the manager cannot plan", "command--assistant-browser-action-type.json", nil, assistantbrowser.ErrInvalidOperation, v1.CommandAckReasonInvalidCommand},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, _ := browserDaemon(t)
			useReadyAssistantBrowser(d, &fakeBrowserSessions{openErr: tc.open, actionErr: tc.action})
			if r := sendBrowserCommand(t, d, "cmd-1", tc.fixture, nil); !r.rejectedFor(tc.want) {
				t.Fatalf("receipt=%+v want %s", r, tc.want)
			}
		})
	}
}

func TestAssistantBrowserPausedOrDrainingRunnerRefusesOpenAndActionButClosesSessions(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*Daemon)
		want  v1.CommandAckReasonCode
	}{
		{"paused", func(d *Daemon) { d.paused.Store(true) }, v1.CommandAckReasonRunnerPaused},
		{"draining", func(d *Daemon) { d.updateDrain = &pendingUpdate{} }, v1.CommandAckReasonRunnerDraining},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, _ := browserDaemon(t)
			fake := &fakeBrowserSessions{}
			useReadyAssistantBrowser(d, fake)
			tc.setup(d)
			if r := sendBrowserCommand(t, d, "open-1", "command--assistant-browser-session-open.json", nil); !r.rejectedFor(tc.want) {
				t.Fatalf("open receipt=%+v", r)
			}
			if r := sendBrowserCommand(t, d, "action-1", "command--assistant-browser-action-type.json", nil); !r.rejectedFor(tc.want) {
				t.Fatalf("action receipt=%+v", r)
			}
			if r := sendBrowserCommand(t, d, "close-1", "command--assistant-browser-session-close.json", nil); !r.accepted() {
				t.Fatalf("close receipt=%+v", r)
			}
			if len(fake.opens) != 0 || len(fake.actions) != 0 || len(fake.closes) != 1 {
				t.Fatalf("opens=%v actions=%v closes=%v", fake.opens, fake.actions, fake.closes)
			}
		})
	}
}

func TestAssistantBrowserResentOpenHandsTheLatestTokenToTheRunningSession(t *testing.T) {
	d, logs := browserDaemon(t)
	fake := &fakeBrowserSessions{}
	useReadyAssistantBrowser(d, fake)
	sendBrowserCommand(t, d, "open-1", "command--assistant-browser-session-open.json", nil)
	r := sendBrowserCommand(t, d, "open-1", "command--assistant-browser-session-open.json", func(op map[string]any) {
		op["access"] = map[string]any{"token": browserTokenSentinel, "expires_at": "2030-08-25T12:05:00Z"}
	})
	if !r.accepted() {
		t.Fatalf("resend receipt=%+v", r)
	}
	if len(fake.opens) != 1 {
		t.Fatalf("a resent open started a second browser: %v", fake.opens)
	}
	if len(fake.reopens) != 1 || fake.reopens[0] != "open-1/"+browserTokenSentinel {
		t.Fatalf("reopens=%d", len(fake.reopens))
	}
	sendBrowserCommand(t, d, "close-1", "command--assistant-browser-session-close.json", nil)
	sendBrowserCommand(t, d, "close-1", "command--assistant-browser-session-close.json", nil)
	if len(fake.reopens) != 1 {
		t.Fatalf("a resent close reopened a session: %d", len(fake.reopens))
	}
	if strings.Contains(logs.String(), browserTokenMarker) {
		t.Fatal("logs carry the resent token")
	}
}

func TestAssistantBrowserShutdownClosesSessionsBeforeTheJournalCloses(t *testing.T) {
	d, _ := browserDaemon(t)
	journalOpen := false
	fake := &fakeBrowserSessions{}
	fake.onStop = func() {
		_, _, err := d.journal.LoadRecord(context.Background(), "probe")
		journalOpen = err == nil
	}
	useReadyAssistantBrowser(d, fake)
	d.shutdownAfterRun()
	if fake.shutdowns != 1 || !journalOpen {
		t.Fatalf("shutdowns=%d journal open at shutdown=%v", fake.shutdowns, journalOpen)
	}
}

func TestAssistantBrowserManagerExistsOnlyWhenEnabledAndSweepsLeftovers(t *testing.T) {
	stateDir := t.TempDir()
	tempRoot := t.TempDir()
	cfg := config.Config{StateDir: stateDir}
	if sessions := newAssistantBrowserSessions(cfg, tempRoot, slog.New(slog.DiscardHandler), func(any) {}); sessions != nil {
		t.Fatal("disabled assistant browser built a manager")
	}
	leftover := filepath.Join(stateDir, assistantbrowser.ProfileRootName, strings.Repeat("a", 32))
	if err := os.MkdirAll(leftover, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(leftover), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.AssistantBrowser = config.AssistantBrowserConfig{Enabled: true, ChromiumPath: "/usr/bin/chromium", MaxSessions: 1}
	sessions := newAssistantBrowserSessions(cfg, tempRoot, slog.New(slog.DiscardHandler), func(any) {})
	if sessions == nil {
		t.Fatal("enabled assistant browser built no manager")
	}
	sessions.Shutdown()
	if _, err := os.Stat(leftover); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("leftover profile survived start: %v", err)
	}
}

func TestAssistantBrowserManagerExecutesActions(t *testing.T) {
	cfg := config.Config{StateDir: t.TempDir(), AssistantBrowser: config.AssistantBrowserConfig{Enabled: true, ChromiumPath: "/usr/bin/chromium", MaxSessions: 1}}
	mc := assistantBrowserManagerConfig(cfg, t.TempDir(), slog.New(slog.DiscardHandler), func(any) {})
	if mc.ExecuteAction == nil || reflect.ValueOf(mc.ExecuteAction).Pointer() != reflect.ValueOf(assistantbrowser.ExecuteAction).Pointer() {
		t.Fatal("the manager does not run the package's own action executor")
	}
}

func TestAssistantBrowserUnsafeProfileRootDisablesTheManager(t *testing.T) {
	stateDir := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(stateDir, assistantbrowser.ProfileRootName)); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{StateDir: stateDir, AssistantBrowser: config.AssistantBrowserConfig{Enabled: true, ChromiumPath: "/usr/bin/chromium", MaxSessions: 1}}
	if sessions := newAssistantBrowserSessions(cfg, t.TempDir(), slog.New(slog.DiscardHandler), func(any) {}); sessions != nil {
		t.Fatal("a symlinked profile root still built a manager")
	}
}

func TestAssistantBrowserUnsupportedHostFailsTheSessionWithoutKeepingTheToken(t *testing.T) {
	d, logs := browserDaemon(t)
	events := &capturedEvents{}
	d.eventSink = events.sink
	d.cfg.AssistantBrowser = config.AssistantBrowserConfig{Enabled: true, ChromiumPath: filepath.Join(t.TempDir(), "missing-chromium"), MaxSessions: 1}
	manager := assistantbrowser.NewManager(assistantBrowserManagerConfig(d.cfg, t.TempDir(), d.logger, d.emitAssistantBrowserEvent))
	useReadyAssistantBrowser(d, manager)
	r := sendBrowserCommand(t, d, "open-1", "command--assistant-browser-session-open.json", func(op map[string]any) {
		op["access"] = map[string]any{"token": browserTokenSentinel, "expires_at": "2030-08-25T12:05:00Z"}
	})
	if !r.accepted() {
		t.Fatalf("open receipt=%+v", r)
	}
	deadline := time.Now().Add(5 * time.Second)
	for manager.Active() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	failed := events.byKind(v1.AssistantBrowserSessionStateEventKind)
	if len(failed) != 1 || failed[0]["state"] != v1.AssistantBrowserSessionFailed || failed[0]["failure_code"] != "browser_unsupported" {
		t.Fatalf("events=%v", failed)
	}
	d.shutdownAfterRun()
	var state bytes.Buffer
	_ = filepath.WalkDir(d.cfg.StateDir, func(path string, entry os.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			if content, readErr := os.ReadFile(path); readErr == nil {
				state.Write(content)
			}
		}
		return nil
	})
	for name, haystack := range map[string]string{"state": state.String(), "logs": logs.String()} {
		if strings.Contains(haystack, browserTokenMarker) {
			t.Fatalf("%s carries the access token", name)
		}
	}
}
