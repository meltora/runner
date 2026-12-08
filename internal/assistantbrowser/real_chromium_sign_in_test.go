//go:build linux

package assistantbrowser

import (
	"encoding/base64"
	"encoding/json"
	"html"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const (
	realSignInUsername = "real-user-s3ntinel@example.test"
	realSignInPassword = `Pw s3ntinel&"<x>`
)

const realLoginPage = `<!doctype html><html><head><title>Sign in</title></head><body>
<form action="/session" method="post">
<label>Email <input name="username" type="email"></label>
<label>Password <input name="password" type="password"></label>
<label>Notes <textarea name="notes"></textarea></label>
<button type="submit">Sign in</button>
</form>
</body></html>`

const realShadowLoginPage = `<!doctype html><html><head><title>Shadow sign in</title></head><body>
<login-box></login-box>
<script>
customElements.define("login-box", class extends HTMLElement {
  connectedCallback() {
    const root = this.attachShadow({mode: "open"});
    root.innerHTML = '<form action="/session" method="post"><label>Shadow email <input name="username" type="email"></label><label>Shadow password <input name="password" type="password"></label><button type="submit">Go</button></form>';
  }
});
</script>
</body></html>`

type realLogin struct {
	mu       sync.Mutex
	received url.Values
}

func (l *realLogin) form() url.Values {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.received
}

func startRealLogin(t *testing.T) (*httptest.Server, *realLogin) {
	t.Helper()
	login := &realLogin{}
	mux := http.NewServeMux()
	mux.HandleFunc("/__meltora/auth", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") != testToken {
			http.NotFound(w, r)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "__Host-meltora_preview_browser", Value: "granted", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	mux.HandleFunc("/shadow", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(realShadowLoginPage))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(realLoginPage))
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
		target := "/welcome/" + url.PathEscape(user) + `\` + url.PathEscape(pass) + "?u=" + url.QueryEscape(user) + "&p=" + url.QueryEscape(pass)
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
<script>console.log(` + string(script) + `); fetch(` + string(fetchURL) + `);</script>
</body></html>`))
	})
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)
	return server, login
}

func realCredentialForms() []string {
	forms := []string{}
	for _, value := range []string{realSignInUsername, realSignInPassword} {
		quoted, _ := json.Marshal(value)
		forms = append(forms, value, url.QueryEscape(value), url.PathEscape(value), html.EscapeString(value),
			strings.Trim(string(quoted), `"`), base64.StdEncoding.EncodeToString([]byte(value)))
	}
	return append(forms, "s3ntinel")
}

func TestRealChromiumSignInFillsSubmitsAndMasksTheCredential(t *testing.T) {
	chromium := realChromiumPath(t)
	server, login := startRealLogin(t)
	events := newEventLog()
	logs := &lockedBuffer{}
	manager, _ := realManager(t, chromium, map[string]string{"edge.example.com:443": server.Listener.Addr().String()}, spkiHash(t, server), events, func(cfg *Config) {
		cfg.ExecuteAction = ExecuteAction
		cfg.Logger = slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	})
	if err := manager.Open("msg-real", realOpenOperation(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if states := events.states(t, 1); states[0].State != v1.AssistantBrowserSessionOpened {
		t.Fatalf("state %+v", states[0])
	}
	r := &realActions{t: t, manager: manager, events: events}
	form := r.act(v1.AssistantBrowserAction{Kind: "snapshot"})
	email := refFor(t, form.Snapshot.Text, "textbox", "Email")
	password := refFor(t, form.Snapshot.Text, "textbox", "Password")
	notes := refFor(t, form.Snapshot.Text, "textbox", "Notes")
	credential := &v1.AssistantBrowserSignInCredential{Username: realSignInUsername, Password: realSignInPassword}
	refused := r.act(v1.AssistantBrowserAction{Kind: signInActionKind, UsernameRef: notes, PasswordRef: password, Credential: credential})
	if refused.Outcome != v1.AssistantBrowserActionFailed || refused.FailureCode != v1.AssistantBrowserFailureSignInFieldInvalid {
		t.Fatalf("textarea username %+v", refused)
	}
	wrongType := r.act(v1.AssistantBrowserAction{Kind: signInActionKind, PasswordRef: email, Credential: &v1.AssistantBrowserSignInCredential{Username: realSignInUsername, Password: realSignInPassword}})
	if wrongType.FailureCode != v1.AssistantBrowserFailureSignInFieldInvalid || login.form() != nil {
		t.Fatalf("email field as password %+v", wrongType)
	}
	signedIn := r.act(v1.AssistantBrowserAction{Kind: signInActionKind, UsernameRef: email, PasswordRef: password, Submit: flag(true), Credential: &v1.AssistantBrowserSignInCredential{Username: realSignInUsername, Password: realSignInPassword}})
	if signedIn.Outcome != v1.AssistantBrowserActionCompleted || signedIn.Page == nil || !strings.HasPrefix(signedIn.Page.Path, "/welcome/") || !strings.Contains(signedIn.Page.Title, "[redacted]") {
		t.Fatalf("sign_in %+v page %+v", signedIn, signedIn.Page)
	}
	received := login.form()
	if received.Get("username") != realSignInUsername || received.Get("password") != realSignInPassword || received.Get("notes") != "" {
		t.Fatal("the login page did not receive the filled credential")
	}
	waitForReal(t, "console and network observations", 10*time.Second, func() bool {
		session := manager.session(testSessionID)
		return session != nil && len(session.observations.consoleEntries()) > 0 && len(session.observations.networkErrors()) > 0
	})
	later := []v1.AssistantBrowserActionResultEvent{
		r.act(v1.AssistantBrowserAction{Kind: "snapshot"}),
		r.act(v1.AssistantBrowserAction{Kind: "console"}),
		r.act(v1.AssistantBrowserAction{Kind: "network_errors"}),
		r.act(v1.AssistantBrowserAction{Kind: "wait_for", Text: textOf("Welcome")}),
		r.act(v1.AssistantBrowserAction{Kind: "screenshot"}),
	}
	if later[0].Snapshot == nil || !strings.Contains(later[0].Snapshot.Text, "[redacted]") || later[1].Console == nil || len(later[1].Console.Entries) == 0 || later[2].NetworkErrors == nil || len(later[2].NetworkErrors.Entries) == 0 {
		t.Fatalf("missing sections %+v", later)
	}
	if later[3].Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("wait_for %+v", later[3])
	}
	raw, err := json.Marshal(events.all())
	if err != nil {
		t.Fatal(err)
	}
	for _, form := range realCredentialForms() {
		for name, haystack := range map[string]string{"events": string(raw), "logs": logs.String()} {
			if strings.Contains(haystack, form) {
				t.Fatalf("%s carry a form of the credential: %q", name, form)
			}
		}
	}
}

func TestRealChromiumSignInFillsFieldsInsideAShadowRoot(t *testing.T) {
	chromium := realChromiumPath(t)
	server, login := startRealLogin(t)
	events := newEventLog()
	manager, _ := realManager(t, chromium, map[string]string{"edge.example.com:443": server.Listener.Addr().String()}, spkiHash(t, server), events, func(cfg *Config) {
		cfg.ExecuteAction = ExecuteAction
	})
	if err := manager.Open("msg-real", realOpenOperation(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if states := events.states(t, 1); states[0].State != v1.AssistantBrowserSessionOpened {
		t.Fatalf("state %+v", states[0])
	}
	r := &realActions{t: t, manager: manager, events: events}
	if opened := r.act(v1.AssistantBrowserAction{Kind: "open", Path: "/shadow"}); opened.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("open %+v", opened)
	}
	form := r.act(v1.AssistantBrowserAction{Kind: "snapshot"})
	email := refFor(t, form.Snapshot.Text, "textbox", "Shadow email")
	password := refFor(t, form.Snapshot.Text, "textbox", "Shadow password")
	signedIn := r.act(v1.AssistantBrowserAction{Kind: signInActionKind, UsernameRef: email, PasswordRef: password, Submit: flag(true), Credential: &v1.AssistantBrowserSignInCredential{Username: realSignInUsername, Password: realSignInPassword}})
	if signedIn.Outcome != v1.AssistantBrowserActionCompleted || signedIn.Page == nil || !strings.HasPrefix(signedIn.Page.Path, "/welcome/") {
		t.Fatalf("sign_in %+v page %+v", signedIn, signedIn.Page)
	}
	received := login.form()
	if received.Get("username") != realSignInUsername || received.Get("password") != realSignInPassword {
		t.Fatal("the login page did not receive the filled credential")
	}
}
