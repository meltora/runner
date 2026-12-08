//go:build linux

package daemon

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/assistantbrowser"
	"github.com/example/app-runner/internal/config"
	"github.com/example/app-runner/internal/journal"
)

const realChromiumEnv = "MELTORA_RUNNER_REAL_CHROMIUM"

const realSentinelLoginPage = `<!doctype html><html><head><title>Sign in</title></head><body>
<form action="/session" method="post">
<label>Email <input name="username" type="email"></label>
<label>Password <input name="password" type="password"></label>
<label>Notes <input name="notes" type="text"></label>
<button type="submit">Sign in</button>
</form>
</body></html>`

type realSentinel struct {
	token, username, password, typed, unique string
}

func newRealSentinel(t *testing.T) realSentinel {
	t.Helper()
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	unique := hex.EncodeToString(raw)
	return realSentinel{
		token:    "meltora-preview-browser-v1." + base64.RawURLEncoding.EncodeToString([]byte(`{"jti":"`+unique+`"}`)) + ".fu3tok" + unique,
		username: "fu3-user-" + unique + "@example.test",
		password: `Fu3 pw&"<x>/` + unique,
		typed:    "fu3-typed-" + unique,
		unique:   unique,
	}
}

func (s realSentinel) forms() []string {
	forms := []string{s.unique, s.token, strings.Split(s.token, ".")[1], strings.Split(s.token, ".")[2]}
	for _, value := range []string{s.username, s.password, s.typed} {
		quoted, _ := json.Marshal(value)
		forms = append(forms, value, url.QueryEscape(value), url.PathEscape(value), html.EscapeString(value),
			strings.Trim(string(quoted), `"`),
			base64.StdEncoding.EncodeToString([]byte(value)), base64.RawStdEncoding.EncodeToString([]byte(value)),
			base64.URLEncoding.EncodeToString([]byte(value)), base64.RawURLEncoding.EncodeToString([]byte(value)),
			hex.EncodeToString([]byte(value)))
	}
	return forms
}

type realSentinelLogin struct {
	mu       sync.Mutex
	received url.Values
}

func (l *realSentinelLogin) form() url.Values {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.received
}

func startRealSentinelLogin(t *testing.T, token string) (*httptest.Server, *realSentinelLogin) {
	t.Helper()
	login := &realSentinelLogin{}
	mux := http.NewServeMux()
	mux.HandleFunc("/__meltora/auth", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") != token {
			http.NotFound(w, r)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "__Host-meltora_preview_browser", Value: "granted", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(realSentinelLoginPage))
	})
	mux.HandleFunc("/session", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.ParseForm() != nil {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		login.mu.Lock()
		login.received = r.PostForm
		login.mu.Unlock()
		user, pass := r.PostForm.Get("username"), r.PostForm.Get("password")
		target := "/welcome/" + url.PathEscape(user) + "/" + url.PathEscape(pass) + "?u=" + url.QueryEscape(user) + "&p=" + url.QueryEscape(pass)
		http.Redirect(w, r, target, http.StatusSeeOther)
	})
	mux.HandleFunc("/welcome/", func(w http.ResponseWriter, r *http.Request) {
		user, pass := r.URL.Query().Get("u"), r.URL.Query().Get("p")
		body, _ := json.Marshal(map[string]string{"username": user, "password": pass})
		script, _ := json.Marshal(string(body))
		fetchURL, _ := json.Marshal("/api/" + url.PathEscape(user) + "?p=" + url.QueryEscape(pass))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Hi ` + html.EscapeString(user+" "+pass) + `</title></head><body>
<p>Welcome ` + html.EscapeString(user) + `</p>
<input aria-label="Echo" value="` + html.EscapeString(pass) + `">
<script>console.log(` + string(script) + `); console.error(` + string(fetchURL) + `); fetch(` + string(fetchURL) + `);</script>
</body></html>`))
	})
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)
	return server, login
}

func realChromiumWrapper(t *testing.T, chromium, edgeAddr string, server *httptest.Server) string {
	t.Helper()
	certificate, err := x509.ParseCertificate(server.TLS.Certificates[0].Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(certificate.RawSubjectPublicKeyInfo)
	pin := base64.StdEncoding.EncodeToString(digest[:])
	rule := "MAP edge.example.com " + edgeAddr
	for _, value := range []string{chromium, rule, pin} {
		if strings.ContainsAny(value, "'\n") {
			t.Skip("the Chromium path cannot be quoted for the wrapper")
		}
	}
	dir, err := os.MkdirTemp("", "abw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "chromium")
	script := "#!/bin/sh\nexec '" + chromium + "' \"$@\" --proxy-server=direct:// '--host-resolver-rules=" + rule + "' '--ignore-certificate-errors-spki-list=" + pin + "'\n"
	if err := os.WriteFile(path, []byte(script), 0o500); err != nil {
		t.Fatal(err)
	}
	if err := assistantbrowser.ValidateChromiumPath(path); err != nil {
		t.Skip("the Chromium wrapper is writable by this user")
	}
	return path
}

func journalBrowserEvents(t *testing.T, d *Daemon) []map[string]any {
	t.Helper()
	records, err := d.journal.Unacked(context.Background(), journal.KindEvent, 10000)
	if err != nil {
		t.Fatal(err)
	}
	var events []map[string]any
	for _, record := range records {
		var envelope struct {
			Payload map[string]any `json:"payload"`
		}
		if json.Unmarshal(record.Payload, &envelope) == nil && envelope.Payload != nil {
			events = append(events, envelope.Payload)
		}
	}
	return events
}

func waitForJournalEvent(t *testing.T, d *Daemon, what string, match func(map[string]any) bool) map[string]any {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		for _, event := range journalBrowserEvents(t, d) {
			if match(event) {
				return event
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("no journaled %s", what)
	return nil
}

var realSnapshotRef = regexp.MustCompile(`\[ref=(e\d+)\]`)

func realSnapshotRefFor(t *testing.T, snapshot, role, name string) string {
	t.Helper()
	for _, line := range strings.Split(snapshot, "\n") {
		if strings.Contains(line, "- "+role+` "`+name+`"`) {
			if match := realSnapshotRef.FindStringSubmatch(line); match != nil {
				return match[1]
			}
		}
	}
	t.Fatalf("no %s %q in snapshot:\n%s", role, name, snapshot)
	return ""
}

type realBrowserDriver struct {
	t         *testing.T
	d         *Daemon
	sessionID string
	index     int
}

func randomBrowserID(t *testing.T, prefix string) string {
	t.Helper()
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	return prefix + hex.EncodeToString(raw)
}

func (r *realBrowserDriver) act(action map[string]any) map[string]any {
	r.t.Helper()
	r.index++
	actionID := randomBrowserID(r.t, "assistant_browser_action_")
	ack := sendBrowserCommand(r.t, r.d, "real-action-"+actionID[len(actionID)-12:], "command--assistant-browser-action-snapshot.json", func(op map[string]any) {
		op["browser_session_id"] = r.sessionID
		op["action_id"] = actionID
		op["action_index"] = r.index
		op["deadline_at"] = time.Now().UTC().Add(time.Minute).Format("2006-01-02T15:04:05Z")
		op["action"] = action
	})
	if !ack.accepted() {
		r.t.Fatalf("action %v ack %+v", action["kind"], ack)
	}
	return waitForJournalEvent(r.t, r.d, "result of "+action["kind"].(string), func(event map[string]any) bool {
		return event["kind"] == v1.AssistantBrowserActionResultEventKind && event["action_id"] == actionID
	})
}

func resultText(result map[string]any, section string) string {
	value, _ := result[section].(map[string]any)
	text, _ := value["text"].(string)
	return text
}

func stateContentOutside(t *testing.T, root, skip string) string {
	t.Helper()
	var state bytes.Buffer
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() && path == skip {
			return filepath.SkipDir
		}
		if entry.Type().IsRegular() {
			if content, readErr := os.ReadFile(path); readErr == nil {
				state.WriteString(path)
				state.Write(content)
			}
		}
		return nil
	})
	return state.String()
}

func TestRealChromiumDaemonKeepsTheSignInSentinelOutOfStateLogsAndSupportBundle(t *testing.T) {
	chromium := os.Getenv(realChromiumEnv)
	if chromium == "" {
		t.Skip("set " + realChromiumEnv + " to a Chromium binary to run real-browser tests")
	}
	if assistantbrowser.ValidateChromiumPath(chromium) != nil {
		t.Skipf("%s is not a usable Chromium binary", realChromiumEnv)
	}
	sentinel := newRealSentinel(t)
	server, login := startRealSentinelLogin(t, sentinel.token)
	wrapper := realChromiumWrapper(t, chromium, server.Listener.Addr().String(), server)

	d, logs := browserDaemon(t)
	d.eventSink = nil
	tempRoot, err := os.MkdirTemp("", "abd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tempRoot) })
	d.cfg.AssistantBrowser = config.AssistantBrowserConfig{Enabled: true, ChromiumPath: wrapper, MaxSessions: 1}
	d.assistantBrowser = newAssistantBrowserSessions(d.cfg, tempRoot, d.logger, d.emitAssistantBrowserEvent)
	if _, ok := d.assistantBrowser.(*assistantbrowser.Manager); !ok {
		t.Fatalf("the daemon did not build a real manager: %T", d.assistantBrowser)
	}
	d.refreshAssistantBrowserReadiness(context.Background())
	if !d.assistantBrowserReady.Load() {
		t.Fatal("the real probe did not pass")
	}

	sessionID := randomBrowserID(t, "assistant_browser_")
	now := time.Now().UTC()
	open := sendBrowserCommand(t, d, "real-sentinel-open", "command--assistant-browser-session-open.json", func(op map[string]any) {
		op["browser_session_id"] = sessionID
		op["preview"] = map[string]any{"origin": "https://edge.example.com", "auth_path": "/__meltora/auth"}
		op["access"] = map[string]any{"token": sentinel.token, "expires_at": now.Add(5 * time.Minute).Format("2006-01-02T15:04:05Z")}
		op["egress"] = map[string]any{"navigation_origins": []string{"https://edge.example.com"}, "subresource_hosts": []string{"cdn.example.com"}}
		limits := op["limits"].(map[string]any)
		limits["deadline_at"] = now.Add(10 * time.Minute).Format("2006-01-02T15:04:05Z")
	})
	if !open.accepted() {
		t.Fatalf("open ack %+v", open)
	}
	opened := waitForJournalEvent(t, d, "session state", func(event map[string]any) bool {
		return event["kind"] == v1.AssistantBrowserSessionStateEventKind && event["browser_session_id"] == sessionID
	})
	if opened["state"] != string(v1.AssistantBrowserSessionOpened) {
		t.Fatalf("session state %v", opened)
	}

	r := &realBrowserDriver{t: t, d: d, sessionID: sessionID}
	if result := r.act(map[string]any{"kind": "open", "path": "/"}); result["outcome"] != string(v1.AssistantBrowserActionCompleted) {
		t.Fatalf("open action %v", result)
	}
	form := resultText(r.act(map[string]any{"kind": "snapshot"}), "snapshot")
	email := realSnapshotRefFor(t, form, "textbox", "Email")
	password := realSnapshotRefFor(t, form, "textbox", "Password")
	notes := realSnapshotRefFor(t, form, "textbox", "Notes")
	if typed := r.act(map[string]any{"kind": "type", "ref": notes, "text": sentinel.typed, "submit": false}); typed["outcome"] != string(v1.AssistantBrowserActionCompleted) {
		t.Fatalf("type %v", typed)
	}
	signedIn := r.act(map[string]any{
		"kind": "sign_in", "account_id": "admin", "username_ref": email, "password_ref": password, "submit": true,
		"credential": map[string]any{"username": sentinel.username, "password": sentinel.password},
	})
	page, _ := signedIn["page"].(map[string]any)
	if signedIn["outcome"] != string(v1.AssistantBrowserActionCompleted) || page == nil || !strings.HasPrefix(page["path"].(string), "/welcome/") {
		t.Fatalf("sign_in %v", signedIn)
	}
	received := login.form()
	if received.Get("username") != sentinel.username || received.Get("password") != sentinel.password || received.Get("notes") != sentinel.typed {
		t.Fatal("the login page did not receive the sentinel values")
	}
	later := map[string]map[string]any{}
	for _, kind := range []string{"snapshot", "console", "network_errors"} {
		later[kind] = r.act(map[string]any{"kind": kind})
	}
	later["screenshot"] = r.act(map[string]any{"kind": "screenshot", "full_page": false})
	later["wait_for"] = r.act(map[string]any{"kind": "wait_for", "text": "Welcome", "timeout_ms": 5000})
	if !strings.Contains(resultText(later["snapshot"], "snapshot"), "[redacted]") || later["wait_for"]["outcome"] != string(v1.AssistantBrowserActionCompleted) {
		t.Fatalf("later results %v", later)
	}

	profileRoot := filepath.Join(d.cfg.StateDir, assistantbrowser.ProfileRootName)
	live := stateContentOutside(t, d.cfg.StateDir, profileRoot)
	if !strings.Contains(live, "-wal") {
		t.Fatal("the live journal has no write-ahead log to inspect")
	}
	closeAck := sendBrowserCommand(t, d, "real-sentinel-close", "command--assistant-browser-session-close.json", func(op map[string]any) {
		op["browser_session_id"] = sessionID
	})
	if !closeAck.accepted() {
		t.Fatalf("close ack %+v", closeAck)
	}
	waitForJournalEvent(t, d, "closed state", func(event map[string]any) bool {
		return event["kind"] == v1.AssistantBrowserSessionStateEventKind && event["browser_session_id"] == sessionID && event["state"] == string(v1.AssistantBrowserSessionClosed)
	})
	journaled, err := json.Marshal(journalBrowserEvents(t, d))
	if err != nil {
		t.Fatal(err)
	}
	d.shutdownAfterRun()
	if err := d.journal.Close(); err != nil {
		t.Fatal(err)
	}
	closed := stateContentOutside(t, d.cfg.StateDir, "")
	temp := stateContentOutside(t, tempRoot, "")
	bundle := supportBundleContent(t, d.cfg.StateDir)
	haystacks := map[string]string{
		"journaled events": string(journaled), "live journal and WAL": live, "closed state": closed,
		"profile temp root": temp, "debug logs": logs.String(), "support bundle": bundle,
	}
	for _, form := range sentinel.forms() {
		for name, haystack := range haystacks {
			if strings.Contains(haystack, form) {
				t.Errorf("%s carry a form of the sentinel (form %d of %d)", name, indexOf(sentinel.forms(), form)+1, len(sentinel.forms()))
			}
		}
	}
}

func indexOf(values []string, value string) int {
	for i, candidate := range values {
		if candidate == value {
			return i
		}
	}
	return -1
}
