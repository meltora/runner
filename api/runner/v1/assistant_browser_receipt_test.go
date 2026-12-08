package v1

import (
	"encoding/json"
	"strings"
	"testing"
)

func assistantBrowserDigest(t *testing.T, payload any) string {
	t.Helper()
	digest, browser, err := AssistantBrowserCommandContentDigest(payload)
	if err != nil || !browser {
		t.Fatalf("digest browser=%v err=%v", browser, err)
	}
	return digest
}

func TestAssistantBrowserDigestIgnoresOnlyTheSecrets(t *testing.T) {
	open := assistantBrowserFixturePayload(t, "valid", browserOpenFixture)
	base := assistantBrowserDigest(t, open)
	plain, err := CommandContentDigest(open)
	if err != nil || plain == base {
		t.Fatalf("browser digest must differ from the plain digest: %v", err)
	}
	rotated := assistantBrowserFixturePayload(t, "valid", browserOpenFixture)
	setAssistantBrowserField(t, rotated, browserOpenOp+".access", map[string]any{"token": browserTokenSentinel, "expires_at": "2030-08-25T12:05:00Z"})
	if assistantBrowserDigest(t, rotated) != base {
		t.Fatal("a new access token changed the open digest")
	}
	for path, value := range map[string]any{
		browserOpenOp + ".browser_session_id":       "assistant_browser_ffffffffffffffffffffffffffffffff",
		browserOpenOp + ".preview.origin":           "https://other.preview.shortstack.dev",
		browserOpenOp + ".limits.max_actions":       5,
		browserOpenOp + ".egress.subresource_hosts": []any{},
	} {
		changed := assistantBrowserFixturePayload(t, "valid", browserOpenFixture)
		setAssistantBrowserField(t, changed, path, value)
		if assistantBrowserDigest(t, changed) == base {
			t.Fatalf("changing %s kept the open digest", path)
		}
	}

	signIn := assistantBrowserFixturePayload(t, "valid", browserActionFixture("sign_in"))
	signInDigest := assistantBrowserDigest(t, signIn)
	setAssistantBrowserField(t, signIn, browserActionOp+".action.credential", map[string]any{"username": "other-user", "password": "other-password"})
	if assistantBrowserDigest(t, signIn) != signInDigest {
		t.Fatal("a new credential changed the action digest")
	}
	setAssistantBrowserField(t, signIn, browserActionOp+".action.password_ref", "e9")
	if assistantBrowserDigest(t, signIn) == signInDigest {
		t.Fatal("a new password ref kept the action digest")
	}

	typed := assistantBrowserFixturePayload(t, "valid", browserActionFixture("type"))
	typedDigest := assistantBrowserDigest(t, typed)
	setAssistantBrowserField(t, typed, browserActionOp+".action.text", "something else")
	if assistantBrowserDigest(t, typed) != typedDigest {
		t.Fatal("new typed text changed the action digest")
	}
	setAssistantBrowserField(t, typed, browserActionOp+".action.ref", "e99")
	if assistantBrowserDigest(t, typed) == typedDigest {
		t.Fatal("a new ref kept the action digest")
	}

	closing := assistantBrowserFixturePayload(t, "valid", browserCloseFixture)
	closeDigest := assistantBrowserDigest(t, closing)
	setAssistantBrowserField(t, closing, browserCloseOp+".reason", "emergency_stop")
	if assistantBrowserDigest(t, closing) == closeDigest {
		t.Fatal("a new close reason kept the close digest")
	}

	if _, browser, err := AssistantBrowserCommandContentDigest(map[string]any{"command": CmdResumeRunner}); browser || err != nil {
		t.Fatalf("non-browser command browser=%v err=%v", browser, err)
	}
	if _, browser, err := AssistantBrowserCommandContentDigest(CommandPayload{Command: CmdResumeRunner}); browser || err != nil {
		t.Fatalf("typed non-browser command browser=%v err=%v", browser, err)
	}
	malformed := map[string]any{"command": CmdAssistantBrowserSessionOpen, CmdAssistantBrowserSessionOpen: "not an object", "access": "x"}
	if _, browser, err := AssistantBrowserCommandContentDigest(malformed); !browser || err != nil {
		t.Fatalf("malformed browser command browser=%v err=%v", browser, err)
	}
	if _, _, err := AssistantBrowserCommandContentDigest(map[string]any{"command": func() {}}); err == nil {
		t.Fatal("unmarshalable payload digested")
	}
}

func TestAssistantBrowserRoutingKeepsOnlyRoutingFields(t *testing.T) {
	for _, fixture := range []string{browserOpenFixture, browserCloseFixture, browserActionFixture("sign_in"), browserActionFixture("type")} {
		payload := assistantBrowserFixturePayload(t, "valid", fixture)
		routing, browser := AssistantBrowserCommandRoutingFor(payload)
		if !browser || routing.Command != payload["command"] || routing.BrowserSessionID != "assistant_browser_0123456789abcdef0123456789abcdef" {
			t.Fatalf("%s routing=%+v", fixture, routing)
		}
		raw, err := json.Marshal(routing)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"meltora-preview-browser-v1", "fixture-password-1", "fixture-user", "text", "credential", "access"} {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("%s routing carries %q: %s", fixture, secret, raw)
			}
		}
	}
	signIn := assistantBrowserFixturePayload(t, "valid", browserActionFixture("sign_in"))
	routing, _ := AssistantBrowserCommandRoutingFor(signIn)
	if routing.ActionID != "assistant_browser_action_0123456789abcdef0123456789abcdef" || routing.Kind != "sign_in" {
		t.Fatalf("action routing=%+v", routing)
	}
	forged := map[string]any{"command": CmdAssistantBrowserAction, CmdAssistantBrowserAction: map[string]any{
		"browser_session_id": "secret-looking value", "action_id": 7, "action": map[string]any{"kind": "evaluate"},
	}}
	routing, browser := AssistantBrowserCommandRoutingFor(forged)
	if !browser || routing != (AssistantBrowserCommandRouting{Command: CmdAssistantBrowserAction}) {
		t.Fatalf("forged routing=%+v", routing)
	}
	if _, browser := AssistantBrowserCommandRoutingFor(map[string]any{"command": CmdResumeRunner}); browser {
		t.Fatal("non-browser command routed as browser")
	}
	if _, browser := AssistantBrowserCommandRoutingFor(func() {}); browser {
		t.Fatal("unmarshalable payload routed as browser")
	}
	for _, command := range []string{CmdAssistantBrowserSessionOpen, CmdAssistantBrowserAction, CmdAssistantBrowserSessionClose} {
		if !IsAssistantBrowserCommand(command) {
			t.Fatalf("%s not a browser command", command)
		}
	}
	if IsAssistantBrowserCommand(CmdResumeRunner) {
		t.Fatal("resume runner is not a browser command")
	}
}
