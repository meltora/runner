package assistantbrowser

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const (
	signInUsername = "sntl-user-7c1f@example.test"
	signInPassword = `S3ntinel\pass/9!x`
)

var signInFragments = []string{"sntl-user-7c1f", "S3ntinel"}

type signInField struct {
	typeAttr        *string
	frameOrigin     string
	losesFocus      bool
	clearMovesFocus bool
}

type signInPage struct {
	h      *actionHarness
	fields map[int]signInField
}

func newSignInPage(t *testing.T, h *actionHarness) *signInPage {
	t.Helper()
	page := &signInPage{h: h, fields: map[int]signInField{}}
	h.browser.handle("Runtime.callFunctionOn", page.callFunction)
	return page
}

func (p *signInPage) add(backendID int, tag string, typeAttr *string, probe elementProbe, field signInField) {
	probe.Found, probe.Tag = true, tag
	if probe.X == 0 {
		probe.X, probe.Y = 5, 6
	}
	field.typeAttr = typeAttr
	p.h.page.addElement(&fakeElement{backendID: backendID, password: typeAttr != nil && *typeAttr == "password", probe: probe})
	p.h.page.mu.Lock()
	p.fields[backendID] = field
	p.h.page.mu.Unlock()
}

func (p *signInPage) callFunction(raw json.RawMessage) (any, error) {
	var params struct {
		Function  string `json:"functionDeclaration"`
		Arguments []struct {
			Value any `json:"value"`
		} `json:"arguments"`
	}
	_ = json.Unmarshal(raw, &params)
	if params.Function != signInFieldFunction && params.Function != activeElementFunction {
		return p.h.page.callFunction(raw)
	}
	element := p.h.page.element(raw, "")
	if element == nil {
		return nil, errors.New("no node")
	}
	p.h.page.mu.Lock()
	field := p.fields[element.backendID]
	cleared := slices.Contains(p.h.page.cleared, element.backendID)
	p.h.page.mu.Unlock()
	value := func(result any) (any, error) {
		return map[string]any{"result": map[string]any{"value": result}}, nil
	}
	if params.Function == activeElementFunction {
		return value(!field.losesFocus && !(field.clearMovesFocus && cleared))
	}
	kind, _ := params.Arguments[0].Value.(string)
	origin, _ := params.Arguments[1].Value.(string)
	return value(field.verdict(element.probe, kind, origin))
}

func (f signInField) verdict(probe elementProbe, kind, origin string) string {
	if probe.Tag != "input" {
		return "tag"
	}
	typeValue := ""
	if f.typeAttr != nil {
		typeValue = strings.ToLower(strings.TrimSpace(*f.typeAttr))
	}
	switch {
	case kind == "password" && typeValue != "password":
		return "type"
	case kind == "username" && f.typeAttr != nil && typeValue != "" && typeValue != "text" && typeValue != "email" && typeValue != "tel":
		return "type"
	case !probe.Visible:
		return "hidden"
	case probe.Disabled || probe.ReadOnly:
		return "disabled"
	case f.frameOrigin != "" && f.frameOrigin != origin:
		return "origin"
	}
	return "ok"
}

func (p *signInPage) form(username, password signInField, usernameTag string, usernameType, passwordType *string, usernameProbe, passwordProbe elementProbe) {
	p.add(31, usernameTag, usernameType, usernameProbe, username)
	p.add(32, "input", passwordType, passwordProbe, password)
	p.h.page.setTree(
		axTreeNode("1", "", "RootWebArea", "Sign in", 1, "2", "3"),
		axTreeNode("2", "1", "textbox", "Email", 31),
		axTreeNode("3", "1", "textbox", "Password", 32),
	)
	if result := p.h.act(v1.AssistantBrowserAction{Kind: "snapshot"}); result.Outcome != v1.AssistantBrowserActionCompleted {
		p.h.t.Fatalf("snapshot %+v", result)
	}
}

func visibleField() elementProbe { return elementProbe{Visible: true, Editable: true} }

func signInAction(submit bool) v1.AssistantBrowserAction {
	return v1.AssistantBrowserAction{Kind: "sign_in", UsernameRef: "e2", PasswordRef: "e3", Submit: flag(submit),
		Credential: &v1.AssistantBrowserSignInCredential{Username: signInUsername, Password: signInPassword}}
}

func assertNoCredential(t *testing.T, what, text string) {
	t.Helper()
	for _, fragment := range signInFragments {
		if strings.Contains(text, fragment) {
			t.Fatalf("%s carries a credential fragment %q: %s", what, fragment, text)
		}
	}
}

func TestSignInFillsTheCheckedFieldsAndSubmits(t *testing.T) {
	h := newActionHarness(t, nil)
	page := newSignInPage(t, h)
	page.form(signInField{}, signInField{}, "input", textOf("email"), textOf("password"), visibleField(), visibleField())
	result := h.act(signInAction(true))
	if result.Outcome != v1.AssistantBrowserActionCompleted || result.FailureCode != "" {
		t.Fatalf("sign_in %+v", result)
	}
	inserted := h.browser.callsTo("Input.insertText")
	if len(inserted) != 2 {
		t.Fatalf("insert %+v", inserted)
	}
	var first, second struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(inserted[0].Params, &first)
	_ = json.Unmarshal(inserted[1].Params, &second)
	if first.Text != signInUsername || second.Text != signInPassword {
		t.Fatal("the credential was not inserted into the checked fields in order")
	}
	focus := h.browser.callsTo("DOM.focus")
	if len(focus) != 2 || !strings.Contains(string(focus[0].Params), `"backendNodeId":31`) || !strings.Contains(string(focus[1].Params), `"backendNodeId":32`) {
		t.Fatalf("focus %+v", focus)
	}
	if keys := h.browser.callsTo("Input.dispatchKeyEvent"); len(keys) != 2 || !strings.Contains(string(keys[0].Params), `"key":"Enter"`) {
		t.Fatalf("keys %+v", keys)
	}
	h.page.mu.Lock()
	cleared := append([]int(nil), h.page.cleared...)
	h.page.mu.Unlock()
	if len(cleared) != 2 || cleared[0] != 31 || cleared[1] != 32 {
		t.Fatalf("cleared %v", cleared)
	}
	raw, _ := json.Marshal(h.events.all())
	assertNoCredential(t, "events", string(raw))
}

func TestSignInWithoutUsernameOrSubmitFillsOnlyThePassword(t *testing.T) {
	h := newActionHarness(t, nil)
	page := newSignInPage(t, h)
	page.form(signInField{}, signInField{}, "input", nil, textOf("password"), visibleField(), visibleField())
	action := signInAction(false)
	action.UsernameRef = ""
	result := h.act(action)
	if result.Outcome != v1.AssistantBrowserActionCompleted {
		t.Fatalf("sign_in %+v", result)
	}
	if inserted := h.browser.callsTo("Input.insertText"); len(inserted) != 1 {
		t.Fatalf("insert %+v", inserted)
	}
	if keys := h.browser.callsTo("Input.dispatchKeyEvent"); len(keys) != 0 {
		t.Fatalf("keys %+v", keys)
	}
}

func TestSignInRefusesFieldsItCannotTrustAndFillsNothing(t *testing.T) {
	hidden := visibleField()
	hidden.Visible = false
	disabled := visibleField()
	disabled.Disabled = true
	readOnly := visibleField()
	readOnly.ReadOnly = true
	cases := []struct {
		name           string
		usernameTag    string
		usernameType   *string
		passwordType   *string
		usernameProbe  elementProbe
		passwordProbe  elementProbe
		usernameField  signInField
		passwordField  signInField
		landing        string
		usernameRef    string
		passwordRef    string
		missingElement bool
	}{
		{name: "wrong main frame origin", landing: "https://cdn.assets.test/login"},
		{name: "password ref of type text", passwordType: textOf("text")},
		{name: "password ref without a type", passwordType: nil},
		{name: "hidden password", passwordProbe: hidden},
		{name: "disabled password", passwordProbe: disabled},
		{name: "read-only password", passwordProbe: readOnly},
		{name: "hidden username", usernameProbe: hidden},
		{name: "disabled username", usernameProbe: disabled},
		{name: "textarea username", usernameTag: "textarea"},
		{name: "checkbox username", usernameType: textOf("checkbox")},
		{name: "password ref used as username", usernameType: textOf("password")},
		{name: "cross-origin frame password", passwordField: signInField{frameOrigin: "https://evil.example"}},
		{name: "cross-origin frame username", usernameField: signInField{frameOrigin: "https://evil.example"}},
		{name: "unknown password ref", passwordRef: "e9"},
		{name: "unknown username ref", usernameRef: "e9"},
		{name: "same ref for both", usernameRef: "e3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newActionHarness(t, nil)
			page := newSignInPage(t, h)
			if tc.usernameTag == "" {
				tc.usernameTag = "input"
			}
			if tc.usernameType == nil {
				tc.usernameType = textOf("email")
			}
			if tc.passwordType == nil && tc.name != "password ref without a type" {
				tc.passwordType = textOf("password")
			}
			if tc.usernameProbe == (elementProbe{}) {
				tc.usernameProbe = visibleField()
			}
			if tc.passwordProbe == (elementProbe{}) {
				tc.passwordProbe = visibleField()
			}
			if tc.landing != "" {
				h.land("L9", tc.landing)
			}
			page.form(tc.usernameField, tc.passwordField, tc.usernameTag, tc.usernameType, tc.passwordType, tc.usernameProbe, tc.passwordProbe)
			action := signInAction(true)
			if tc.usernameRef != "" {
				action.UsernameRef = tc.usernameRef
			}
			if tc.passwordRef != "" {
				action.PasswordRef = tc.passwordRef
			}
			result := h.act(action)
			if result.Outcome != v1.AssistantBrowserActionFailed || result.FailureCode != v1.AssistantBrowserFailureSignInFieldInvalid {
				t.Fatalf("sign_in %+v", result)
			}
			for _, method := range []string{"Input.insertText", "DOM.focus", "Input.dispatchKeyEvent"} {
				if calls := h.browser.callsTo(method); len(calls) != 0 {
					t.Fatalf("%s called %+v", method, calls)
				}
			}
			h.page.mu.Lock()
			cleared := len(h.page.cleared)
			h.page.mu.Unlock()
			if cleared != 0 {
				t.Fatal("a field was cleared")
			}
			raw, _ := json.Marshal(h.events.all())
			assertNoCredential(t, "events", string(raw))
		})
	}
}

func TestSignInFailsWhenTheFieldLosesFocusBeforeTheFill(t *testing.T) {
	h := newActionHarness(t, nil)
	page := newSignInPage(t, h)
	page.form(signInField{}, signInField{losesFocus: true}, "input", textOf("email"), textOf("password"), visibleField(), visibleField())
	result := h.act(signInAction(true))
	if result.FailureCode != v1.AssistantBrowserFailureSignInFieldInvalid {
		t.Fatalf("sign_in %+v", result)
	}
	for _, call := range h.browser.callsTo("Input.insertText") {
		if strings.Contains(string(call.Params), "S3ntinel") {
			t.Fatal("the password was inserted without focus on the password field")
		}
	}
}

func TestSignInInsertsNothingWhenTheClearHandlerMovesFocus(t *testing.T) {
	h := newActionHarness(t, nil)
	page := newSignInPage(t, h)
	page.form(signInField{clearMovesFocus: true}, signInField{}, "input", textOf("email"), textOf("password"), visibleField(), visibleField())
	result := h.act(signInAction(true))
	if result.FailureCode != v1.AssistantBrowserFailureSignInFieldInvalid {
		t.Fatalf("sign_in %+v", result)
	}
	if inserted := h.browser.callsTo("Input.insertText"); len(inserted) != 0 {
		t.Fatalf("inserted %d texts after focus moved", len(inserted))
	}
	if keys := h.browser.callsTo("Input.dispatchKeyEvent"); len(keys) != 0 {
		t.Fatalf("sent %d key events after focus moved", len(keys))
	}
}

func TestSignInClearsTheFilledUsernameWhenThePasswordFillFails(t *testing.T) {
	h := newActionHarness(t, nil)
	page := newSignInPage(t, h)
	page.form(signInField{}, signInField{clearMovesFocus: true}, "input", textOf("email"), textOf("password"), visibleField(), visibleField())
	result := h.act(signInAction(true))
	if result.FailureCode != v1.AssistantBrowserFailureSignInFieldInvalid {
		t.Fatalf("sign_in %+v", result)
	}
	inserted := h.browser.callsTo("Input.insertText")
	if len(inserted) != 1 || strings.Contains(string(inserted[0].Params), "S3ntinel") {
		t.Fatalf("inserted %d texts", len(inserted))
	}
	h.page.mu.Lock()
	usernameClears := 0
	for _, id := range h.page.cleared {
		if id == 31 {
			usernameClears++
		}
	}
	h.page.mu.Unlock()
	if usernameClears != 2 {
		t.Fatalf("username cleared %d times, want once before the fill and once after the failed password fill", usernameClears)
	}
}

func TestSignInMasksTheCredentialInEveryLaterReport(t *testing.T) {
	logs := &lockedBuffer{}
	h := newConfiguredActionHarness(t, func(cfg *Config) {
		cfg.Logger = slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}, nil)
	page := newSignInPage(t, h)
	page.form(signInField{}, signInField{}, "input", textOf("email"), textOf("password"), visibleField(), visibleField())
	escapedPath := strings.ReplaceAll(url.PathEscape(signInPassword), "%2F", "/")
	h.browser.handle("Input.dispatchKeyEvent", func(raw json.RawMessage) (any, error) {
		if strings.Contains(string(raw), "keyUp") {
			reflected := "https://edge.preview.test/welcome/" + url.PathEscape(signInUsername) + "/" + escapedPath + "?u=" + url.QueryEscape(signInUsername) + "&p=" + url.QueryEscape(signInPassword)
			h.page.mu.Lock()
			h.page.title = "Hi " + signInUsername + " " + signInPassword
			h.page.bodyText = signInUsername
			h.page.mu.Unlock()
			h.browser.emit("S1", "Network.requestWillBeSent", map[string]any{"requestId": "doc5", "loaderId": "L5", "frameId": "MAIN", "type": "Document", "request": map[string]any{"url": reflected, "method": "POST"}})
			h.browser.emit("S1", "Network.responseReceived", map[string]any{"requestId": "doc5", "loaderId": "L5", "frameId": "MAIN", "type": "Document", "response": map[string]any{"url": reflected, "status": 200}})
			h.browser.emit("S1", "Page.frameNavigated", map[string]any{"frame": map[string]any{"id": "MAIN", "loaderId": "L5", "url": reflected}})
			h.browser.emit("S1", "Network.loadingFinished", map[string]any{"requestId": "doc5"})
			h.browser.emit("S1", "Page.lifecycleEvent", map[string]any{"frameId": "MAIN", "loaderId": "L5", "name": "load"})
		}
		return map[string]any{}, nil
	})
	result := h.act(signInAction(true))
	if result.Outcome != v1.AssistantBrowserActionCompleted || result.Page == nil || !strings.HasPrefix(result.Page.Path, "/welcome/") {
		t.Fatalf("sign_in %+v page %+v", result, result.Page)
	}
	body, _ := json.Marshal(map[string]string{"username": signInUsername, "password": signInPassword})
	h.browser.emit("S1", "Runtime.consoleAPICalled", map[string]any{"type": "log", "args": []any{map[string]any{"type": "string", "value": string(body)}}})
	h.browser.emit("S1", "Runtime.exceptionThrown", map[string]any{"exceptionDetails": map[string]any{"exception": map[string]any{"description": "Error: " + signInPassword}}})
	failing := "https://edge.preview.test/api/" + url.PathEscape(signInUsername) + "?p=" + url.QueryEscape(signInPassword)
	h.browser.emit("S1", "Network.requestWillBeSent", map[string]any{"requestId": "n1", "type": "Fetch", "request": map[string]any{"url": failing, "method": "POST"}})
	h.browser.emit("S1", "Network.responseReceived", map[string]any{"requestId": "n1", "type": "Fetch", "response": map[string]any{"url": failing, "status": 401}})
	h.page.addElement(&fakeElement{backendID: 41, probe: elementProbe{Found: true, Tag: "input", Visible: true, Editable: true}})
	echo := axTreeNode("2", "1", "textbox", "Echo "+signInUsername, 41)
	echo["value"] = map[string]any{"value": signInPassword + " " + url.QueryEscape(signInPassword)}
	h.page.setTree(axTreeNode("1", "", "RootWebArea", signInUsername, 1, "2"), echo)
	session := h.manager.session(testSessionID)
	waitFor(t, "observations", func() bool {
		return len(session.observations.consoleEntries()) == 2 && len(session.observations.networkErrors()) == 1
	})
	later := []v1.AssistantBrowserActionResultEvent{
		h.act(v1.AssistantBrowserAction{Kind: "snapshot"}),
		h.act(v1.AssistantBrowserAction{Kind: "console"}),
		h.act(v1.AssistantBrowserAction{Kind: "network_errors"}),
		h.act(v1.AssistantBrowserAction{Kind: "wait_for", Text: textOf("sntl")}),
		h.act(v1.AssistantBrowserAction{Kind: "screenshot"}),
		h.act(v1.AssistantBrowserAction{Kind: "click", Ref: "e999"}),
		h.act(v1.AssistantBrowserAction{Kind: "type", Ref: "e999", Text: textOf(signInPassword)}),
		h.act(v1.AssistantBrowserAction{Kind: "select", Ref: "e999", Values: []string{signInUsername}}),
	}
	h.navigateTo("L6", 200, "", true)
	later = append(later, h.act(v1.AssistantBrowserAction{Kind: "open", Path: "/echo/" + url.PathEscape(signInUsername) + "?p=" + url.QueryEscape(signInPassword)}))
	for _, result := range later[4:] {
		if result.Page == nil || !strings.Contains(result.Page.Title, "[redacted]") {
			t.Fatalf("result without a masked page %+v", result)
		}
	}
	if later[len(later)-1].Outcome != v1.AssistantBrowserActionCompleted || !strings.HasPrefix(later[len(later)-1].Page.Path, "/echo/") {
		t.Fatalf("open %+v page %+v", later[len(later)-1], later[len(later)-1].Page)
	}
	if later[0].Snapshot == nil || !strings.Contains(later[0].Snapshot.Text, "[redacted]") || len(later[1].Console.Entries) != 2 || len(later[2].NetworkErrors.Entries) != 1 {
		t.Fatalf("missing sections %+v", later)
	}
	raw, _ := json.Marshal(h.events.all())
	assertNoCredential(t, "events", string(raw))
	assertNoCredential(t, "logs", logs.String())
}
