package daemon

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

type credentialSessions struct {
	fakeBrowserSessions
	mu          sync.Mutex
	credentials []v1.AssistantBrowserSignInCredential
}

func (c *credentialSessions) Action(op v1.AssistantBrowserActionOperation) error {
	if op.Action.Credential != nil {
		c.mu.Lock()
		c.credentials = append(c.credentials, *op.Action.Credential)
		c.mu.Unlock()
	}
	return c.fakeBrowserSessions.Action(op)
}

func stateDirContent(t *testing.T, root string) string {
	t.Helper()
	var state bytes.Buffer
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			if content, readErr := os.ReadFile(path); readErr == nil {
				state.WriteString(path)
				state.Write(content)
			}
		}
		return nil
	})
	return state.String()
}

func TestAssistantBrowserReadyRunnerKeepsSentinelsOutOfTheJournalWALLogsAndSupportBundle(t *testing.T) {
	d, logs := browserDaemon(t)
	sessions := &credentialSessions{}
	useReadyAssistantBrowser(d, sessions)
	commands := []struct {
		id, fixture string
		edit        func(map[string]any)
	}{
		{"sentinel-open", "command--assistant-browser-session-open.json", func(op map[string]any) {
			op["access"] = map[string]any{"token": browserTokenSentinel, "expires_at": "2030-08-25T12:01:00Z"}
		}},
		{"sentinel-sign-in", "command--assistant-browser-action-sign-in.json", func(op map[string]any) {
			op["action"].(map[string]any)["credential"] = map[string]any{"username": browserUsernameSentinel, "password": browserPasswordSentinel}
		}},
		{"sentinel-type", "command--assistant-browser-action-type.json", func(op map[string]any) {
			op["action"].(map[string]any)["text"] = browserTypedTextSentinel
		}},
		{"sentinel-reopen", "command--assistant-browser-session-open.json", func(op map[string]any) {
			op["access"] = map[string]any{"token": browserTokenSentinel, "expires_at": "2030-08-25T12:01:00Z"}
		}},
	}
	for _, command := range commands {
		if r := sendBrowserCommand(t, d, command.id, command.fixture, command.edit); !r.accepted() {
			t.Fatalf("%s receipt=%+v", command.id, r)
		}
	}
	sessions.mu.Lock()
	handed := sessions.credentials
	sessions.mu.Unlock()
	if len(handed) != 1 || handed[0].Username != browserUsernameSentinel || handed[0].Password != browserPasswordSentinel {
		t.Fatal("the sign_in credential did not reach the session manager")
	}
	live := stateDirContent(t, d.cfg.StateDir)
	if !strings.Contains(live, "-wal") {
		t.Fatal("the live journal has no write-ahead log to inspect")
	}
	d.shutdownAfterRun()
	if err := d.journal.Close(); err != nil {
		t.Fatal(err)
	}
	closed := stateDirContent(t, d.cfg.StateDir)
	bundle := supportBundleContent(t, d.cfg.StateDir)
	for _, sentinel := range []string{browserTokenMarker, browserUsernameSentinel, browserPasswordSentinel, browserTypedTextSentinel} {
		for name, haystack := range map[string]string{"live journal and WAL": live, "closed state": closed, "debug logs": logs.String(), "support bundle": bundle} {
			if strings.Contains(haystack, sentinel) {
				t.Fatalf("%s carries %s", name, sentinel)
			}
		}
	}
}
