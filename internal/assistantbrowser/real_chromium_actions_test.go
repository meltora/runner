//go:build linux

package assistantbrowser

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const realShopPage = `<!doctype html><html><head><title>Shop ` + testToken + `</title></head><body>
<h1>Catalog</h1>
<form action="/results" method="get">
<input name="q" aria-label="Search">
<input type="password" aria-label="Secret" value="hunter2-never">
<button type="submit">Go</button>
</form>
<select aria-label="Plan" onchange="document.getElementById('out').textContent='plan:'+this.value"><option value="free">Free</option><option value="pro">Pro Plan</option></select>
<button onclick="console.log('saved ` + testToken + `'); fetch('/missing'); var s=document.createElement('script'); s.src='https://blocked.example.com/x.js'; document.head.appendChild(s);">Save</button>
<button disabled>Locked</button>
<p id="out">Ready</p>
<div style="height:2400px"></div>
</body></html>`

const realScrollPage = `<!doctype html><html><head><title>Scroll</title><style>body{margin:0}#top{height:800px;background:#ff0000}#bottom{height:2400px;background:#0000ff;padding-top:1000px;box-sizing:border-box}</style></head><body>
<div id="top"></div>
<div id="bottom"><button>Deep</button></div>
</body></html>`

type realActions struct {
	t       *testing.T
	manager *Manager
	events  *eventLog
	index   int
}

func startRealShop(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/__meltora/auth", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") != testToken {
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
		_, _ = w.Write([]byte(realShopPage))
	})
	mux.HandleFunc("/results", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html><title>Results</title><p>Results for " + r.URL.Query().Get("q") + "</p>"))
	})
	mux.HandleFunc("/scroll", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(realScrollPage))
	})
	mux.HandleFunc("/out", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example.com/", http.StatusFound)
	})
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)
	return server
}

func newRealActions(t *testing.T) *realActions {
	t.Helper()
	chromium := realChromiumPath(t)
	shop := startRealShop(t)
	counting, _ := startCountingServer(t)
	routes := map[string]string{
		"edge.example.com:443":    shop.Listener.Addr().String(),
		"blocked.example.com:443": counting.Listener.Addr().String(),
		"evil.example.com:443":    counting.Listener.Addr().String(),
	}
	events := newEventLog()
	manager, _ := realManager(t, chromium, routes, spkiHash(t, shop), events, func(cfg *Config) { cfg.ExecuteAction = ExecuteAction })
	if err := manager.Open("msg-real", realOpenOperation(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if states := events.states(t, 1); states[0].State != v1.AssistantBrowserSessionOpened {
		t.Fatalf("state %+v", states[0])
	}
	return &realActions{t: t, manager: manager, events: events}
}

func (r *realActions) act(action v1.AssistantBrowserAction) v1.AssistantBrowserActionResultEvent {
	r.t.Helper()
	r.index++
	op := actionOperation(testSessionID, actionIDFor(r.index), r.index)
	op.DeadlineAt = time.Now().UTC().Add(45 * time.Second).Format(protocolTimestampLayout)
	op.Action = action
	before := len(actionResults(r.events.all()))
	if err := r.manager.Action(op); err != nil {
		r.t.Fatalf("%s: %v", action.Kind, err)
	}
	var result v1.AssistantBrowserActionResultEvent
	waitForReal(r.t, action.Kind+" result", 50*time.Second, func() bool {
		results := actionResults(r.events.all())
		if len(results) > before {
			result = results[len(results)-1]
			return true
		}
		return false
	})
	raw, err := json.Marshal(result)
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := v1.ParseAssistantBrowserActionResultEvent(raw); err != nil {
		r.t.Fatalf("%s result rejected by the protocol: %v\n%s", action.Kind, err, raw)
	}
	r.t.Logf("%s -> %s %s in %dms", action.Kind, result.Outcome, result.FailureCode, result.DurationMS)
	return result
}

var snapshotRef = regexp.MustCompile(`\[ref=(e\d+)\]`)

func refFor(t *testing.T, snapshot, role, name string) string {
	t.Helper()
	for _, line := range strings.Split(snapshot, "\n") {
		if strings.Contains(line, "- "+role+` "`+name+`"`) {
			if match := snapshotRef.FindStringSubmatch(line); match != nil {
				return match[1]
			}
		}
	}
	t.Fatalf("no %s %q in snapshot:\n%s", role, name, snapshot)
	return ""
}

func snapshotRefNumbers(t *testing.T, snapshot string) []int {
	t.Helper()
	var numbers []int
	for _, match := range snapshotRef.FindAllStringSubmatch(snapshot, -1) {
		number, err := strconv.Atoi(strings.TrimPrefix(match[1], "e"))
		if err != nil {
			t.Fatalf("ref %q", match[1])
		}
		numbers = append(numbers, number)
	}
	if len(numbers) == 0 {
		t.Fatalf("no refs in snapshot:\n%s", snapshot)
	}
	return numbers
}

func assertRefsContinue(t *testing.T, first, second string) {
	t.Helper()
	highest := slices.Max(snapshotRefNumbers(t, first))
	for index, number := range snapshotRefNumbers(t, second) {
		if number != highest+index+1 {
			t.Fatalf("ref %d is e%d, want e%d after first snapshot ending at e%d", index, number, highest+index+1, highest)
		}
	}
}

func TestRealChromiumActions(t *testing.T) {
	r := newRealActions(t)
	if result := r.act(v1.AssistantBrowserAction{Kind: "wait_for", LoadState: "load", TimeoutMS: 5000}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("wait load %+v", result)
	}
	snapshot := r.act(v1.AssistantBrowserAction{Kind: "snapshot"})
	if snapshot.Snapshot == nil || snapshot.Page == nil || snapshot.Page.Origin != "https://edge.example.com" || snapshot.Page.Path != "/" {
		t.Fatalf("snapshot %+v", snapshot)
	}
	text := snapshot.Snapshot.Text
	t.Logf("snapshot:\n%s", text)
	if strings.Contains(text, "hunter2") || strings.Contains(snapshot.Page.Title, "tok_sentinel") || !strings.HasPrefix(snapshot.Page.Title, "Shop ") {
		t.Fatalf("snapshot leaked: title %q text %s", snapshot.Page.Title, text)
	}
	search := refFor(t, text, "textbox", "Search")
	plan := refFor(t, text, "combobox", "Plan")
	save := refFor(t, text, "button", "Save")
	locked := refFor(t, text, "button", "Locked")
	secret := refFor(t, text, "textbox", "Secret")

	if result := r.act(v1.AssistantBrowserAction{Kind: "select", Ref: plan, Values: []string{"Pro Plan"}}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("select %+v", result)
	}
	if result := r.act(v1.AssistantBrowserAction{Kind: "wait_for", Text: textOf("plan:pro"), TimeoutMS: 5000}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("wait text %+v", result)
	}
	if result := r.act(v1.AssistantBrowserAction{Kind: "select", Ref: plan, Values: []string{"enterprise"}}); result.FailureCode != failureElementNotFound {
		t.Fatalf("missing option %+v", result)
	}
	if result := r.act(v1.AssistantBrowserAction{Kind: "click", Ref: locked}); result.FailureCode != failureElementNotInteractable {
		t.Fatalf("disabled click %+v", result)
	}
	if result := r.act(v1.AssistantBrowserAction{Kind: "click", Ref: save}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("click %+v", result)
	}
	if result := r.act(v1.AssistantBrowserAction{Kind: "wait_for", LoadState: "networkidle", TimeoutMS: 10000}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("networkidle %+v", result)
	}
	console := r.act(v1.AssistantBrowserAction{Kind: "console"})
	foundSaved := false
	for _, entry := range console.Console.Entries {
		if entry.Level == "log" && strings.HasPrefix(entry.Text, "saved ") && !strings.Contains(entry.Text, "tok_sentinel") && entry.Path == "/" {
			foundSaved = true
		}
	}
	if !foundSaved {
		t.Fatalf("console %+v", console.Console)
	}
	network := r.act(v1.AssistantBrowserAction{Kind: "network_errors"})
	var missing, blocked bool
	for _, entry := range network.NetworkErrors.Entries {
		missing = missing || (entry.Host == "edge.example.com" && entry.Path == "/missing" && entry.Status == 404)
		blocked = blocked || (entry.Host == "blocked.example.com" && entry.ErrorCode == "blocked_by_policy")
	}
	if !missing || !blocked {
		t.Fatalf("network %+v", network.NetworkErrors)
	}

	if result := r.act(v1.AssistantBrowserAction{Kind: "type", Ref: secret, Text: textOf("typed-secret"), Submit: flag(false)}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("type secret %+v", result)
	}
	again := r.act(v1.AssistantBrowserAction{Kind: "snapshot"})
	if again.Snapshot == nil || strings.Contains(again.Snapshot.Text, "typed-secret") {
		t.Fatalf("password value in snapshot %+v", again.Snapshot)
	}
	assertRefsContinue(t, text, again.Snapshot.Text)
	if result := r.act(v1.AssistantBrowserAction{Kind: "click", Ref: save}); result.FailureCode != failureElementNotFound {
		t.Fatalf("earlier snapshot ref %+v", result)
	}
	if result := r.act(v1.AssistantBrowserAction{Kind: "wait_for", Ref: save, TimeoutMS: 1000}); result.FailureCode != failureElementNotFound {
		t.Fatalf("earlier snapshot ref wait_for %+v", result)
	}
	save = refFor(t, again.Snapshot.Text, "button", "Save")
	if result := r.act(v1.AssistantBrowserAction{Kind: "wait_for", Ref: save, TimeoutMS: 5000}); result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("latest snapshot ref wait_for %+v", result)
	}
	search = refFor(t, again.Snapshot.Text, "textbox", "Search")
	typed := r.act(v1.AssistantBrowserAction{Kind: "type", Ref: search, Text: textOf("blue shoes"), Submit: flag(true)})
	if typed.Outcome != v1.AssistantBrowserActionCompleted || typed.Page == nil || typed.Page.Path != "/results?q=blue+shoes" || typed.Page.Title != "Results" {
		t.Fatalf("submit %+v page %+v", typed, typed.Page)
	}
	if result := r.act(v1.AssistantBrowserAction{Kind: "click", Ref: save}); result.FailureCode != failureElementNotFound {
		t.Fatalf("stale ref %+v", result)
	}

	opened := r.act(v1.AssistantBrowserAction{Kind: "open", Path: "/nowhere?k=" + testToken})
	if opened.Outcome != v1.AssistantBrowserActionCompleted || opened.Page.StatusCode != 404 || !strings.HasPrefix(opened.Page.Path, "/nowhere?k=") {
		t.Fatalf("open %+v page %+v", opened, opened.Page)
	}
	if result := r.act(v1.AssistantBrowserAction{Kind: "open", Path: "/out"}); result.FailureCode != failureNavigationBlocked {
		t.Fatalf("blocked redirect %+v page %+v", result, result.Page)
	}
	home := r.act(v1.AssistantBrowserAction{Kind: "open", Path: "/"})
	if home.Outcome != v1.AssistantBrowserActionCompleted || home.Page.StatusCode != 200 {
		t.Fatalf("home %+v", home)
	}

	viewport := r.act(v1.AssistantBrowserAction{Kind: "screenshot", FullPage: flag(false)})
	assertRealScreenshot(t, viewport, 1280, 800)
	full := r.act(v1.AssistantBrowserAction{Kind: "screenshot", FullPage: flag(true)})
	assertRealScreenshot(t, full, 1280, 0)
	if full.Screenshot.Height <= 800 {
		t.Fatalf("full page height %d", full.Screenshot.Height)
	}
	assertNoSecret(t, r.events.all())
}

func screenshotPixel(t *testing.T, result v1.AssistantBrowserActionResultEvent, x, y int) (uint32, uint32, uint32) {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(result.Screenshot.DataBase64)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	red, green, blue, _ := img.At(x, y).RGBA()
	return red >> 8, green >> 8, blue >> 8
}

func TestRealChromiumViewportScreenshotShowsTheScrolledViewport(t *testing.T) {
	r := newRealActions(t)
	if opened := r.act(v1.AssistantBrowserAction{Kind: "open", Path: "/scroll"}); opened.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("open %+v", opened)
	}
	snapshot := r.act(v1.AssistantBrowserAction{Kind: "snapshot"})
	deep := refFor(t, snapshot.Snapshot.Text, "button", "Deep")
	if clicked := r.act(v1.AssistantBrowserAction{Kind: "click", Ref: deep}); clicked.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("click %+v", clicked)
	}
	viewport := r.act(v1.AssistantBrowserAction{Kind: "screenshot", FullPage: flag(false)})
	assertRealScreenshot(t, viewport, 1280, 800)
	if red, green, blue := screenshotPixel(t, viewport, 640, 400); red > 40 || green > 40 || blue < 200 {
		t.Fatalf("viewport centre rgb(%d,%d,%d), want the blue region", red, green, blue)
	}
	full := r.act(v1.AssistantBrowserAction{Kind: "screenshot", FullPage: flag(true)})
	assertRealScreenshot(t, full, 1280, 3200)
	if red, green, blue := screenshotPixel(t, full, 640, 400); red < 200 || green > 40 || blue > 40 {
		t.Fatalf("full page top rgb(%d,%d,%d), want the red region", red, green, blue)
	}
}

func assertRealScreenshot(t *testing.T, result v1.AssistantBrowserActionResultEvent, width, height int) {
	t.Helper()
	if result.Outcome != v1.AssistantBrowserActionCompleted || result.Screenshot == nil {
		t.Fatalf("screenshot %+v", result)
	}
	data, err := base64.StdEncoding.DecodeString(result.Screenshot.DataBase64)
	if err != nil {
		t.Fatal(err)
	}
	gotWidth, gotHeight, err := pngDimensions(data)
	if err != nil || gotWidth != width || (height > 0 && gotHeight != height) || gotHeight != result.Screenshot.Height {
		t.Fatalf("png %dx%d reported %dx%d: %v", gotWidth, gotHeight, result.Screenshot.Width, result.Screenshot.Height, err)
	}
}
