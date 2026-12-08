package assistantbrowser

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func TestOpenNavigatesThroughTheAuthPathAndReportsOpened(t *testing.T) {
	h := newHarness(t, nil)
	browser := h.openAndLand(testSessionID)
	states := h.events.states(t, 1)
	want := v1.AssistantBrowserSessionStateEvent{Kind: v1.AssistantBrowserSessionStateEventKind, SchemaVersion: 1, BrowserSessionID: testSessionID, Sequence: 1, State: "opened", EngineVersion: "153.0.8010.36", ProfileFresh: true}
	if states[0] != want {
		t.Fatalf("opened %+v", states[0])
	}
	navigations := browser.callsTo("Page.navigate")
	if len(navigations) != 1 || navigations[0].SessionID != "S1" {
		t.Fatalf("navigations %+v", navigations)
	}
	var request struct {
		URL string `json:"url"`
	}
	_ = json.Unmarshal(navigations[0].Params, &request)
	if request.URL != authURL(testToken) {
		t.Fatalf("navigate url mismatch")
	}
	spec := h.engine.spec(0)
	if spec.ChromiumPath != "/opt/chromium/chrome" || filepath.Dir(spec.Profile.Dir) != h.root || !spec.Profile.Fresh {
		t.Fatalf("spec %+v", spec)
	}
	if host, _, err := net.SplitHostPort(spec.ProxyAddr); err != nil || host != "127.0.0.1" {
		t.Fatalf("proxy %q", spec.ProxyAddr)
	}
	assertNoSecret(t, h.events.all())
}

func TestOpenConfiguresTheBrowserBeforeNavigating(t *testing.T) {
	h := newHarness(t, nil)
	browser := h.openAndLand(testSessionID)
	browser.mu.Lock()
	var order []string
	for _, call := range browser.calls {
		order = append(order, call.SessionID+"|"+call.Method)
	}
	browser.mu.Unlock()
	expected := []string{
		"|Browser.getVersion",
		"|Target.setDiscoverTargets",
		"|Browser.setDownloadBehavior",
		"|Browser.resetPermissions",
		"|Target.createTarget",
		"|Target.attachToTarget",
		"S1|Fetch.enable",
		"S1|Page.enable",
		"S1|Page.setLifecycleEventsEnabled",
		"S1|Runtime.enable",
		"S1|Network.enable",
		"S1|Log.enable",
		"S1|Emulation.setDeviceMetricsOverride",
		"S1|Target.setAutoAttach",
		"S1|Page.navigate",
	}
	if !slices.Equal(order[:len(expected)], expected) {
		t.Fatalf("order\n got %v\nwant %v", order, expected)
	}
	downloads := browser.callsTo("Browser.setDownloadBehavior")
	if !strings.Contains(string(downloads[0].Params), `"behavior":"deny"`) {
		t.Fatalf("download behavior %s", downloads[0].Params)
	}
	metrics := browser.callsTo("Emulation.setDeviceMetricsOverride")
	if !strings.Contains(string(metrics[0].Params), `"width":1280`) || !strings.Contains(string(metrics[0].Params), `"height":800`) {
		t.Fatalf("metrics %s", metrics[0].Params)
	}
	fetch := browser.callsTo("Fetch.enable")
	if !strings.Contains(string(fetch[0].Params), `"urlPattern":"*"`) {
		t.Fatalf("fetch %s", fetch[0].Params)
	}
	autoAttach := browser.callsTo("Target.setAutoAttach")
	if !strings.Contains(string(autoAttach[0].Params), `"waitForDebuggerOnStart":false`) || !strings.Contains(string(autoAttach[0].Params), `"flatten":true`) {
		t.Fatalf("auto attach %s", autoAttach[0].Params)
	}
}

func TestOpenFailureCodes(t *testing.T) {
	cases := []struct {
		name     string
		navigate func(string) (string, string)
		code     string
	}{
		{"edge refused", func(string) (string, string) { return "", "net::ERR_CONNECTION_REFUSED" }, "preview_unreachable"},
		{"tunnel refused", func(string) (string, string) { return "", "net::ERR_TUNNEL_CONNECTION_FAILED" }, "preview_unreachable"},
		{"name not resolved", func(string) (string, string) { return "", "net::ERR_NAME_NOT_RESOLVED" }, "preview_unreachable"},
		{"auth does not redirect", func(target string) (string, string) { return strings.Split(target, "?")[0], "" }, "preview_unreachable"},
		{"auth lands with its query", func(target string) (string, string) { return target, "" }, "preview_unreachable"},
		{"redirect blocked by policy", func(string) (string, string) { return "", "net::ERR_BLOCKED_BY_CLIENT" }, "navigation_failed"},
		{"lands on another origin", func(string) (string, string) { return "https://other.example/", "" }, "navigation_failed"},
		{"certificate error", func(string) (string, string) { return "", "net::ERR_CERT_AUTHORITY_INVALID" }, "navigation_failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, func(cfg *Config) {})
			h.engine.configure = func(browser *fakeBrowser) { browser.navigate = tc.navigate }
			browser := h.open(testSessionID)
			states := h.events.states(t, 1)
			if states[0].State != "failed" || states[0].FailureCode != tc.code || states[0].Sequence != 1 {
				t.Fatalf("state %+v", states[0])
			}
			waitFor(t, "browser exit", func() bool {
				select {
				case <-browser.Exited():
					return true
				default:
					return false
				}
			})
			waitFor(t, "profile removal", func() bool { return profileCount(t, h.root) == 0 })
			if h.manager.Active() != 0 {
				t.Fatalf("active %d", h.manager.Active())
			}
			assertNoSecret(t, h.events.all())
		})
	}
}

func TestOpenLaunchFailures(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code string
	}{
		{ErrUnsupportedHost, "browser_unsupported"},
		{errors.New("exec failed"), "browser_launch_failed"},
	} {
		h := newHarness(t, nil)
		h.engine.launchErr = tc.err
		if err := h.manager.Open("msg", openOperation(testSessionID, testToken)); err != nil {
			t.Fatal(err)
		}
		states := h.events.states(t, 1)
		if states[0].State != "failed" || states[0].FailureCode != tc.code {
			t.Fatalf("state %+v", states[0])
		}
		waitFor(t, "profile removal", func() bool { return profileCount(t, h.root) == 0 })
	}
}

func TestOpenFailsWhenGetVersionFails(t *testing.T) {
	h := newHarness(t, nil)
	h.engine.configure = func(browser *fakeBrowser) { browser.getVersionErr = errors.New("boom") }
	h.open(testSessionID)
	states := h.events.states(t, 1)
	if states[0].FailureCode != "browser_launch_failed" {
		t.Fatalf("state %+v", states[0])
	}
}

func TestEngineVersionIsReducedToTheEventPattern(t *testing.T) {
	for product, want := range map[string]string{
		"HeadlessChrome/153.0.8010.36": "153.0.8010.36",
		"Chrome/131.0.0.0":             "131.0.0.0",
		"Chromium/1 2;3<x>":            "123x",
		"Odd":                          "Odd",
		"Weird/":                       "unknown",
		"":                             "unknown",
		"X/" + strings.Repeat("9", 80): strings.Repeat("9", 64),
	} {
		if got := engineVersion(product); got != want {
			t.Errorf("%q: got %q want %q", product, got, want)
		}
	}
}

func TestOpenWithoutLandingTimesOut(t *testing.T) {
	h := newHarness(t, nil)
	h.engine.configure = func(browser *fakeBrowser) { browser.navigate = func(string) (string, string) { return "", "" } }
	h.open(testSessionID)
	waitFor(t, "navigation", func() bool { return h.clock.pending() >= 2 })
	h.clock.Advance(19 * time.Second)
	h.events.quiet(t, 0, 50*time.Millisecond)
	h.clock.Advance(time.Second)
	states := h.events.states(t, 1)
	if states[0].FailureCode != "preview_unreachable" {
		t.Fatalf("state %+v", states[0])
	}
}

func TestOpenStopsWaitingWhenTheAccessTokenExpires(t *testing.T) {
	h := newHarness(t, nil)
	h.engine.configure = func(browser *fakeBrowser) { browser.navigate = func(string) (string, string) { return "", "" } }
	operation := openOperation(testSessionID, testToken)
	operation.Access.ExpiresAt = testStart.Add(5 * time.Second).Format("2006-01-02T15:04:05Z")
	if err := h.manager.Open("msg", operation); err != nil {
		t.Fatal(err)
	}
	h.engine.waitLaunch(t)
	waitFor(t, "navigation", func() bool { return h.clock.pending() >= 2 })
	h.clock.Advance(5 * time.Second)
	states := h.events.states(t, 1)
	if states[0].FailureCode != "preview_unreachable" {
		t.Fatalf("state %+v", states[0])
	}
}

func TestAResentOpenBeforeOpenedRenavigatesWithTheLatestToken(t *testing.T) {
	h := newHarness(t, nil)
	h.engine.configure = func(browser *fakeBrowser) { browser.navigate = func(string) (string, string) { return "", "" } }
	browser := h.open(testSessionID)
	waitFor(t, "first navigation", func() bool { return len(browser.callsTo("Page.navigate")) == 1 })
	browser.setNavigate(func(target string) (string, string) { return "https://edge.preview.test/", "" })
	h.manager.Reopen("msg-"+testSessionID, openOperation(testSessionID, testToken2))
	states := h.events.states(t, 1)
	if states[0].State != "opened" || states[0].Sequence != 1 {
		t.Fatalf("state %+v", states[0])
	}
	navigations := browser.callsTo("Page.navigate")
	if len(navigations) != 2 || !strings.Contains(string(navigations[1].Params), testToken2) {
		t.Fatalf("navigations %d", len(navigations))
	}
	if h.engine.count() != 1 {
		t.Fatalf("browsers %d", h.engine.count())
	}
	h.manager.Reopen("msg-"+testSessionID, openOperation(testSessionID, testToken))
	h.events.quiet(t, 1, 50*time.Millisecond)
	if len(browser.callsTo("Page.navigate")) != 2 || h.engine.count() != 1 {
		t.Fatal("a resend after opened changed the session")
	}
	assertNoSecret(t, h.events.all())
}

func TestAResentOpenRestartsTheLandingWait(t *testing.T) {
	h := newHarness(t, nil)
	h.engine.configure = func(browser *fakeBrowser) { browser.navigate = func(string) (string, string) { return "", "" } }
	browser := h.open(testSessionID)
	waitFor(t, "navigation", func() bool { return len(browser.callsTo("Page.navigate")) == 1 && h.clock.pending() >= 2 })
	h.clock.Advance(15 * time.Second)
	h.manager.Reopen("msg-"+testSessionID, openOperation(testSessionID, testToken2))
	waitFor(t, "second navigation", func() bool { return len(browser.callsTo("Page.navigate")) == 2 })
	h.clock.Advance(10 * time.Second)
	h.events.quiet(t, 0, 50*time.Millisecond)
	h.clock.Advance(10 * time.Second)
	states := h.events.states(t, 1)
	if states[0].FailureCode != "preview_unreachable" {
		t.Fatalf("state %+v", states[0])
	}
}

func TestReopenForAnotherMessageOrUnknownSessionIsIgnored(t *testing.T) {
	h := newHarness(t, nil)
	h.engine.configure = func(browser *fakeBrowser) { browser.navigate = func(string) (string, string) { return "", "" } }
	browser := h.open(testSessionID)
	waitFor(t, "navigation", func() bool { return len(browser.callsTo("Page.navigate")) == 1 })
	h.manager.Reopen("other-message", openOperation(testSessionID, testToken2))
	h.manager.Reopen("msg", openOperation(testOtherID, testToken2))
	time.Sleep(50 * time.Millisecond)
	if len(browser.callsTo("Page.navigate")) != 1 || h.engine.count() != 1 {
		t.Fatal("reopen for another message changed the session")
	}
}

func TestOpenAdmission(t *testing.T) {
	h := newHarness(t, func(cfg *Config) { cfg.MaxSessions = 1 })
	h.openAndLand(testSessionID)
	if err := h.manager.Open("msg-again", openOperation(testSessionID, testToken)); !errors.Is(err, ErrSessionExists) {
		t.Fatalf("duplicate: %v", err)
	}
	if err := h.manager.Open("msg-other", openOperation(testOtherID, testToken)); !errors.Is(err, ErrSessionLimit) {
		t.Fatalf("limit: %v", err)
	}
	if h.engine.count() != 1 {
		t.Fatalf("browsers %d", h.engine.count())
	}
}

func TestOpenRefusesAnInvalidOperation(t *testing.T) {
	h := newHarness(t, nil)
	operation := openOperation(testSessionID, testToken)
	operation.Preview.Origin = "http://edge.preview.test"
	if err := h.manager.Open("msg", operation); !errors.Is(err, ErrInvalidOperation) {
		t.Fatalf("err %v", err)
	}
	operation = openOperation(testSessionID, testToken)
	operation.Access.ExpiresAt = "soon"
	if err := h.manager.Open("msg", operation); !errors.Is(err, ErrInvalidOperation) {
		t.Fatalf("err %v", err)
	}
	if h.engine.count() != 0 {
		t.Fatal("launched")
	}
}

func TestMasterTokenIsInTheSessionMaskerAndAuthPathsDropTheQuery(t *testing.T) {
	h := newHarness(t, nil)
	h.openAndLand(testSessionID)
	session := h.manager.session(testSessionID)
	if session == nil {
		t.Fatal("no session")
	}
	masked, ok := session.masker.Result().Section("leak " + testToken)
	if !ok || strings.Contains(masked, testToken) {
		t.Fatalf("masker missed the token: %q", masked)
	}
	if got := session.reportedPath(authURL(testToken)); got != "/__meltora/auth" {
		t.Fatalf("auth path %q", got)
	}
	if got := session.reportedPath("https://edge.preview.test/app?q=1"); got != "/app?q=1" {
		t.Fatalf("path %q", got)
	}
}

func profileCount(t *testing.T, root string) int {
	t.Helper()
	count := 0
	for _, dir := range []string{root, filepath.Join(filepath.Dir(root), "t")} {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		count += len(entries)
	}
	return count
}

func testProfileRoots(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	temp := filepath.Join(base, "t")
	if err := os.Mkdir(temp, 0o700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(base, ProfileRootName), temp
}
