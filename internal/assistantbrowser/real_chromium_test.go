//go:build linux

package assistantbrowser

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const realChromiumEnv = "MELTORA_RUNNER_REAL_CHROMIUM"

const realLandingPage = `<!doctype html><html><head><title>landing</title></head><body>
<a id="dl" href="/download" download="dl.bin">download</a>
<script>
window.open("https://edge.example.com/popup");
alert("dismiss me");
fetch("/after-alert");
document.getElementById("dl").click();
var frame = document.createElement("iframe"); frame.src = "https://frame.example.com/"; document.body.appendChild(frame);
var script = document.createElement("script"); script.src = "https://blocked.example.com/x.js"; document.head.appendChild(script);
try { new WebSocket("wss://ws.example.com/socket"); } catch (e) {}
if (navigator.serviceWorker) { navigator.serviceWorker.register("/sw.js").then(function () { fetch("/sw-registered"); }, function () { fetch("/sw-failed"); }); }
</script></body></html>`

const realServiceWorker = `self.addEventListener("install", function (event) { event.waitUntil(fetch("https://sw.example.com/fetch").catch(function () {})); self.skipWaiting(); });`

type realEdge struct {
	server       *httptest.Server
	cookieHits   atomic.Int32
	afterAlert   atomic.Int32
	downloads    atomic.Int32
	swRegistered atomic.Int32
	swFailed     atomic.Int32
}

func startRealEdge(t *testing.T) *realEdge {
	t.Helper()
	edge := &realEdge{}
	mux := http.NewServeMux()
	mux.HandleFunc("/__meltora/auth", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") != testToken || r.URL.Query().Get("r") != "/" {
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
		if cookie, err := r.Cookie("__Host-meltora_preview_browser"); err != nil || cookie.Value != "granted" {
			http.NotFound(w, r)
			return
		}
		edge.cookieHits.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(realLandingPage))
	})
	mux.HandleFunc("/after-alert", func(w http.ResponseWriter, r *http.Request) { edge.afterAlert.Add(1) })
	mux.HandleFunc("/sw-registered", func(w http.ResponseWriter, r *http.Request) { edge.swRegistered.Add(1) })
	mux.HandleFunc("/sw-failed", func(w http.ResponseWriter, r *http.Request) { edge.swFailed.Add(1) })
	mux.HandleFunc("/popup", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("popup")) })
	mux.HandleFunc("/download", func(w http.ResponseWriter, r *http.Request) {
		edge.downloads.Add(1)
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="dl.bin"`)
		_, _ = w.Write([]byte("payload"))
	})
	mux.HandleFunc("/sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = w.Write([]byte(realServiceWorker))
	})
	edge.server = httptest.NewTLSServer(mux)
	t.Cleanup(edge.server.Close)
	return edge
}

func startCountingServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	hits := &atomic.Int32{}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			hits.Add(1)
		}
	}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, hits
}

func spkiHash(t *testing.T, server *httptest.Server) string {
	t.Helper()
	certificate, err := x509.ParseCertificate(server.TLS.Certificates[0].Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(certificate.RawSubjectPublicKeyInfo)
	return base64.StdEncoding.EncodeToString(digest[:])
}

func realChromiumPath(t *testing.T) string {
	t.Helper()
	path := os.Getenv(realChromiumEnv)
	if path == "" {
		t.Skip("set " + realChromiumEnv + " to a Chromium binary to run real-browser tests")
	}
	if err := ValidateChromiumPath(path); err != nil {
		t.Skipf("%s is not a usable Chromium binary", realChromiumEnv)
	}
	return path
}

func realManager(t *testing.T, chromium string, routes map[string]string, spki string, events *eventLog, adjust ...func(*Config)) (*Manager, string) {
	t.Helper()
	base, err := os.MkdirTemp("", "ab")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	root, temp := filepath.Join(base, ProfileRootName), filepath.Join(base, "t")
	if err := os.Mkdir(temp, 0o700); err != nil {
		t.Fatal(err)
	}
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		target, ok := routes[address]
		if !ok {
			return nil, errors.New("no test route")
		}
		var dialer net.Dialer
		return dialer.DialContext(ctx, network, target)
	}
	cfg := Config{
		ChromiumPath: chromium,
		MaxSessions:  1,
		ProfileRoot:  root,
		TempRoot:     temp,
		Dial:         dial,
		Emit:         events.emit,
		ExtraArgs:    []string{"--ignore-certificate-errors-spki-list=" + spki},
	}
	for _, change := range adjust {
		change(&cfg)
	}
	manager := NewManager(cfg)
	t.Cleanup(manager.Shutdown)
	return manager, root
}

func realOpenOperation(expiresIn time.Duration) v1.AssistantBrowserSessionOpenOperation {
	operation := openOperation(testSessionID, testToken)
	now := time.Now().UTC()
	operation.Preview.Origin = "https://edge.example.com"
	operation.Egress = v1.AssistantBrowserEgress{NavigationOrigins: []string{"https://edge.example.com"}, SubresourceHosts: []string{"cdn.example.com"}}
	operation.Access.ExpiresAt = now.Add(expiresIn).Format(protocolTimestampLayout)
	operation.Limits.DeadlineAt = now.Add(10 * time.Minute).Format(protocolTimestampLayout)
	return operation
}

func TestRealChromiumSessionIsolationPolicyAndClose(t *testing.T) {
	chromium := realChromiumPath(t)
	edge := startRealEdge(t)
	counting, countingHits := startCountingServer(t)
	routes := map[string]string{
		"edge.example.com:443":    edge.server.Listener.Addr().String(),
		"blocked.example.com:443": counting.Listener.Addr().String(),
		"ws.example.com:443":      counting.Listener.Addr().String(),
		"sw.example.com:443":      counting.Listener.Addr().String(),
		"frame.example.com:443":   counting.Listener.Addr().String(),
	}
	events := newEventLog()
	manager, root := realManager(t, chromium, routes, spkiHash(t, edge.server), events)
	if err := manager.Open("msg-real", realOpenOperation(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	states := events.states(t, 1)
	if states[0].State != "opened" || states[0].Sequence != 1 || !states[0].ProfileFresh || states[0].EngineVersion == "unknown" {
		t.Fatalf("opened %+v", states[0])
	}
	t.Logf("chromium engine version %s", states[0].EngineVersion)
	session := manager.session(testSessionID)
	if session == nil {
		t.Fatal("no session")
	}
	expectedBlocked := map[string]bool{"blocked.example.com": true, "frame.example.com": true, "ws.example.com": true, "sw.example.com": true}
	blockedHosts := func() map[string]bool {
		hosts := map[string]bool{}
		for _, entry := range reportedNetworkErrors(session) {
			if entry.ErrorCode == "blocked_by_policy" {
				hosts[entry.Host] = true
			}
		}
		return hosts
	}
	started := time.Now()
	waitForReal(t, "page effects", 20*time.Second, func() bool {
		hosts := blockedHosts()
		popup := false
		for _, entry := range reportedConsole(session) {
			if entry.Level == "warning" && entry.Text == popupBlockedText && entry.Path == "/" {
				popup = true
			}
		}
		done := popup && edge.afterAlert.Load() > 0 && edge.swRegistered.Load() > 0 && len(hosts) == len(expectedBlocked)
		if !done && time.Since(started) > 19*time.Second {
			t.Logf("popup=%v afterAlert=%d hosts=%v swRegistered=%d swFailed=%d", popup, edge.afterAlert.Load(), hosts, edge.swRegistered.Load(), edge.swFailed.Load())
		}
		return done
	})
	for host := range blockedHosts() {
		if !expectedBlocked[host] {
			t.Fatalf("unexpected blocked host %s", host)
		}
	}
	for _, entry := range reportedNetworkErrors(session) {
		t.Logf("network error %s %s %s %s", entry.Method, entry.Host, entry.Path, entry.ErrorCode)
		if strings.Contains(entry.Path, testToken) {
			t.Fatal("token in a reported path")
		}
	}
	t.Logf("service worker registered=%d failed=%d; expected blocked hosts %v", edge.swRegistered.Load(), edge.swFailed.Load(), expectedBlocked)
	if edge.cookieHits.Load() == 0 {
		t.Fatal("the landing page never saw the auth cookie")
	}
	if countingHits.Load() != 0 {
		t.Fatalf("a blocked request reached the counting server %d times", countingHits.Load())
	}
	session.mu.Lock()
	profileDir := session.profile.Dir
	session.mu.Unlock()
	if found := findFile(t, profileDir, "dl.bin"); found {
		t.Fatal("a download reached the profile")
	}
	started = time.Now()
	manager.Close(testSessionID)
	states = events.states(t, 2)
	latency := time.Since(started)
	t.Logf("close latency %v", latency)
	if states[1].State != "closed" || states[1].Sequence != 2 {
		t.Fatalf("closed %+v", states[1])
	}
	if latency > 2*time.Second {
		t.Fatalf("close took %v", latency)
	}
	if count := profileCount(t, root); count != 0 {
		t.Fatalf("profile left behind: %d", count)
	}
	assertNoSecret(t, events.all())
}

func TestRealChromiumAuthWithoutRedirectIsPreviewUnreachable(t *testing.T) {
	chromium := realChromiumPath(t)
	edge := startRealEdge(t)
	events := newEventLog()
	manager, root := realManager(t, chromium, map[string]string{"edge.example.com:443": edge.server.Listener.Addr().String()}, spkiHash(t, edge.server), events)
	operation := realOpenOperation(2 * time.Minute)
	operation.Access.Token = testToken2
	if err := manager.Open("msg-real", operation); err != nil {
		t.Fatal(err)
	}
	states := events.states(t, 1)
	if states[0].State != "failed" || states[0].FailureCode != "preview_unreachable" {
		t.Fatalf("state %+v", states[0])
	}
	waitForReal(t, "profile removal", 5*time.Second, func() bool { return profileCount(t, root) == 0 })
	assertNoSecret(t, events.all())
}

func TestRealChromiumUnreachableEdge(t *testing.T) {
	chromium := realChromiumPath(t)
	edge := startRealEdge(t)
	events := newEventLog()
	manager, _ := realManager(t, chromium, map[string]string{}, spkiHash(t, edge.server), events)
	if err := manager.Open("msg-real", realOpenOperation(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	states := events.states(t, 1)
	if states[0].State != "failed" || states[0].FailureCode != "preview_unreachable" {
		t.Fatalf("state %+v", states[0])
	}
}

func waitForReal(t *testing.T, what string, limit time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func findFile(t *testing.T, root, name string) bool {
	t.Helper()
	found := false
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && (entry.Name() == name || strings.HasSuffix(entry.Name(), ".crdownload")) {
			found = true
		}
		return nil
	})
	return found
}
