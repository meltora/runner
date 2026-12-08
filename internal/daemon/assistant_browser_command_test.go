package daemon

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/supportbundle"
)

const (
	browserFixtureRoot       = "../../api/runner/v1/testdata/assistant_browser_v1"
	browserTokenSentinel     = "meltora-preview-browser-v1.c2VudGluZWw.dG9rZW4tc2VudGluZWw"
	browserTokenMarker       = "dG9rZW4tc2VudGluZWw"
	browserUsernameSentinel  = "sentinel-user-name"
	browserPasswordSentinel  = "sentinel-password-value"
	browserTypedTextSentinel = "sentinel-typed-text"
)

func browserFixturePayload(t *testing.T, directory, name string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(browserFixtureRoot, directory, name))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Payload map[string]any `json:"payload"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope.Payload
}

func browserOperation(payload map[string]any) map[string]any {
	return payload[payload["command"].(string)].(map[string]any)
}

func browserReceipt(t *testing.T, d *Daemon, id string, payload any) journal.CommandReceipt {
	t.Helper()
	digest, err := commandContentDigest(payload)
	if err != nil {
		t.Fatal(err)
	}
	receipt, _, err := d.journal.ReceiveCommand(context.Background(), journal.Record{
		ID: id, Kind: journal.KindCommand, Payload: []byte(`{}`), CreatedAt: time.Now(),
	}, digest)
	if err != nil {
		t.Fatalf("receipt %s: %v", id, err)
	}
	return receipt
}

func browserDaemon(t *testing.T) (*Daemon, *bytes.Buffer) {
	t.Helper()
	jr, _ := testJobRunner(t)
	logs := &bytes.Buffer{}
	jr.d.logger = slog.New(slog.NewTextHandler(&lockedWriter{buffer: logs}, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return jr.d, logs
}

func TestAssistantBrowserCommandsAreValidatedButNotYetSupported(t *testing.T) {
	d, _ := browserDaemon(t)
	valid := []string{
		"command--assistant-browser-session-open.json",
		"command--assistant-browser-session-close.json",
		"command--assistant-browser-action-sign-in.json",
		"command--assistant-browser-action-type.json",
		"command--assistant-browser-action-wait-for.json",
	}
	for index, name := range valid {
		payload := browserFixturePayload(t, "valid", name)
		id := "browser-valid-" + string(rune('a'+index))
		if err := d.OnCommand(context.Background(), commandEnvelope(id, payload)); err != nil {
			t.Fatal(err)
		}
		receipt := browserReceipt(t, d, id, payload)
		if receipt.AckStatus != string(v1.CommandAckRejected) || receipt.AckReasonCode != v1.CommandAckReasonUnsupportedCommand {
			t.Fatalf("%s receipt=%+v", name, receipt)
		}
	}
	entries, err := os.ReadDir(filepath.Join(browserFixtureRoot, "invalid"))
	if err != nil {
		t.Fatal(err)
	}
	invalid := 0
	for index, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "command--") {
			continue
		}
		invalid++
		payload := browserFixturePayload(t, "invalid", entry.Name())
		id := "browser-invalid-" + strings.Repeat("x", index+1)
		if err := d.OnCommand(context.Background(), commandEnvelope(id, payload)); err != nil {
			t.Fatal(err)
		}
		receipt := browserReceipt(t, d, id, payload)
		if receipt.AckStatus != string(v1.CommandAckRejected) || receipt.AckReasonCode != v1.CommandAckReasonInvalidCommand {
			t.Fatalf("%s receipt=%+v", entry.Name(), receipt)
		}
	}
	if invalid != 14 {
		t.Fatalf("invalid command fixtures = %d, want 14", invalid)
	}

	hybrid := map[string]any{"command": v1.CmdResumeRunner, v1.CmdAssistantBrowserSessionClose: browserOperation(browserFixturePayload(t, "valid", "command--assistant-browser-session-close.json"))}
	if err := d.OnCommand(context.Background(), commandEnvelope("browser-hybrid", hybrid)); err != nil {
		t.Fatal(err)
	}
	if receipt := browserReceipt(t, d, "browser-hybrid", hybrid); receipt.AckReasonCode != v1.CommandAckReasonInvalidCommand {
		t.Fatalf("hybrid receipt=%+v", receipt)
	}
}

func TestAssistantBrowserResendWithTheSameIDIsTheSameCommand(t *testing.T) {
	d, logs := browserDaemon(t)
	open := browserFixturePayload(t, "valid", "command--assistant-browser-session-open.json")
	if err := d.OnCommand(context.Background(), commandEnvelope("browser-open-1", open)); err != nil {
		t.Fatal(err)
	}
	resent := browserFixturePayload(t, "valid", "command--assistant-browser-session-open.json")
	browserOperation(resent)["access"] = map[string]any{"token": browserTokenSentinel, "expires_at": "2030-08-25T12:05:00Z"}
	if err := d.OnCommand(context.Background(), commandEnvelope("browser-open-1", resent)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs.String(), "command ID reused") {
		t.Fatal("a resend with a new access token was treated as a conflict")
	}
	browserReceipt(t, d, "browser-open-1", resent)

	signIn := browserFixturePayload(t, "valid", "command--assistant-browser-action-sign-in.json")
	if err := d.OnCommand(context.Background(), commandEnvelope("browser-sign-in-1", signIn)); err != nil {
		t.Fatal(err)
	}
	browserOperation(signIn)["action"].(map[string]any)["credential"] = map[string]any{"username": browserUsernameSentinel, "password": browserPasswordSentinel}
	if err := d.OnCommand(context.Background(), commandEnvelope("browser-sign-in-1", signIn)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs.String(), "command ID reused") {
		t.Fatal("a resend with a new credential was treated as a conflict")
	}

	changed := browserFixturePayload(t, "valid", "command--assistant-browser-session-open.json")
	browserOperation(changed)["browser_session_id"] = "assistant_browser_ffffffffffffffffffffffffffffffff"
	if err := d.OnCommand(context.Background(), commandEnvelope("browser-open-1", changed)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "command ID reused with different content") {
		t.Fatal("a different session under the same id was not a conflict")
	}
	digest, err := commandContentDigest(changed)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = d.journal.ReceiveCommand(context.Background(), journal.Record{
		ID: "browser-open-1", Kind: journal.KindCommand, Payload: []byte(`{}`), CreatedAt: time.Now(),
	}, digest)
	if !errors.Is(err, journal.ErrCommandContentConflict) {
		t.Fatalf("conflict err=%v", err)
	}
}

func TestAssistantBrowserSecretsNeverReachTheJournalLogsOrSupportBundle(t *testing.T) {
	d, logs := browserDaemon(t)
	open := browserFixturePayload(t, "valid", "command--assistant-browser-session-open.json")
	browserOperation(open)["access"] = map[string]any{"token": browserTokenSentinel, "expires_at": "2030-08-25T12:01:00Z"}
	signIn := browserFixturePayload(t, "valid", "command--assistant-browser-action-sign-in.json")
	browserOperation(signIn)["action"].(map[string]any)["credential"] = map[string]any{"username": browserUsernameSentinel, "password": browserPasswordSentinel}
	badSignIn := browserFixturePayload(t, "valid", "command--assistant-browser-action-sign-in.json")
	browserOperation(badSignIn)["action"].(map[string]any)["credential"] = map[string]any{"username": browserUsernameSentinel, "password": browserPasswordSentinel + "\u0001"}
	typed := browserFixturePayload(t, "valid", "command--assistant-browser-action-type.json")
	browserOperation(typed)["action"].(map[string]any)["text"] = browserTypedTextSentinel
	badOpen := browserFixturePayload(t, "valid", "command--assistant-browser-session-open.json")
	browserOperation(badOpen)["access"] = map[string]any{"token": browserTokenSentinel + "!", "expires_at": "2030-08-25T12:01:00Z"}
	hybrid := map[string]any{"command": v1.CmdResumeRunner, v1.CmdAssistantBrowserSessionOpen: browserOperation(open)}
	caseVariant := map[string]any{"Command": v1.CmdAssistantBrowserSessionOpen, "Assistant_Browser_Session_Open": browserOperation(open)}
	for id, payload := range map[string]map[string]any{
		"secret-open": open, "secret-sign-in": signIn, "secret-bad-sign-in": badSignIn, "secret-typed": typed,
		"secret-bad-open": badOpen, "secret-hybrid": hybrid, "secret-case-variant": caseVariant,
	} {
		if err := d.OnCommand(context.Background(), commandEnvelope(id, payload)); err != nil {
			t.Fatal(err)
		}
		record, found, err := d.journal.LoadRecord(context.Background(), id)
		if err != nil || !found {
			t.Fatalf("%s record missing: %v", id, err)
		}
		if !strings.Contains(string(record.Payload), "assistant_browser_command_receipt") {
			t.Fatalf("%s journal record is not the redacted receipt: %s", id, record.Payload)
		}
	}
	if err := d.journal.Close(); err != nil {
		t.Fatal(err)
	}
	var state bytes.Buffer
	_ = filepath.WalkDir(d.cfg.StateDir, func(path string, entry os.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			if content, readErr := os.ReadFile(path); readErr == nil {
				state.Write(content)
			}
		}
		return nil
	})
	bundle := supportBundleContent(t, d.cfg.StateDir)
	for _, sentinel := range []string{browserTokenMarker, browserUsernameSentinel, browserPasswordSentinel, browserTypedTextSentinel, "fixture-password-1", "c2lnbmF0dXJlLXNpZ25hdHVyZQ"} {
		for name, haystack := range map[string]string{"state": state.String(), "logs": logs.String(), "support bundle": bundle} {
			if strings.Contains(haystack, sentinel) {
				t.Fatalf("%s carries %s", name, sentinel)
			}
		}
	}
}

func supportBundleContent(t *testing.T, stateDir string) string {
	t.Helper()
	path, err := supportbundle.Create(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(path) })
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	var content bytes.Buffer
	reader := tar.NewReader(gz)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		content.WriteString(header.Name)
		if _, err := io.Copy(&content, reader); err != nil {
			t.Fatal(err)
		}
	}
	return content.String()
}
