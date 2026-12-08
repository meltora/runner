package v1

import (
	"encoding/json"
	"strings"
	"testing"
)

func assistantBrowserFixturePayload(t *testing.T, directory, name string) map[string]any {
	t.Helper()
	envelope := readAssistantBrowserFixture(t, directory, name)
	var payload map[string]any
	if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func setAssistantBrowserField(t *testing.T, payload map[string]any, path string, value any) {
	t.Helper()
	keys := strings.Split(path, ".")
	current := payload
	for _, key := range keys[:len(keys)-1] {
		next, ok := current[key].(map[string]any)
		if !ok {
			t.Fatalf("no object at %s in %s", key, path)
		}
		current = next
	}
	last := keys[len(keys)-1]
	if value == assistantBrowserDeleteField {
		delete(current, last)
		return
	}
	current[last] = value
}

type assistantBrowserDeleteMarker struct{}

var assistantBrowserDeleteField = assistantBrowserDeleteMarker{}

func marshalAssistantBrowserPayload(t *testing.T, payload map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type assistantBrowserMutation struct {
	fixture string
	changes map[string]any
	path    string
	rule    string
}

func runAssistantBrowserCommandMutations(t *testing.T, cases map[string]assistantBrowserMutation) {
	t.Helper()
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			payload := assistantBrowserFixturePayload(t, "valid", test.fixture)
			for path, value := range test.changes {
				setAssistantBrowserField(t, payload, path, value)
			}
			_, err := ParseAssistantBrowserCommandPayload(marshalAssistantBrowserPayload(t, payload))
			if test.rule == "" {
				if err != nil {
					t.Fatalf("accepted case refused: %v", err)
				}
				return
			}
			assertAssistantBrowserRefusal(t, err, test.path, test.rule)
		})
	}
}

const (
	browserOpenFixture   = "command--assistant-browser-session-open.json"
	browserCloseFixture  = "command--assistant-browser-session-close.json"
	browserOpenOp        = "assistant_browser_session_open"
	browserActionOp      = "assistant_browser_action"
	browserCloseOp       = "assistant_browser_session_close"
	browserTokenSentinel = "meltora-preview-browser-v1.c2VudGluZWw.dG9rZW4tc2VudGluZWw"
)

func browserActionFixture(kind string) string {
	return "command--assistant-browser-action-" + strings.ReplaceAll(kind, "_", "-") + ".json"
}

func repeatHosts(count int) []any {
	hosts := make([]any, count)
	for index := range hosts {
		hosts[index] = "h" + strings.Repeat("x", index%10) + string(rune('a'+index%26)) + ".example.com"
	}
	seen := map[any]bool{}
	for index, host := range hosts {
		for seen[host] {
			host = "n" + host.(string)
		}
		seen[host] = true
		hosts[index] = host
	}
	return hosts
}

func TestAssistantBrowserSessionOpenRules(t *testing.T) {
	op := browserOpenOp + "."
	cases := map[string]assistantBrowserMutation{
		"schema version 2":              {browserOpenFixture, map[string]any{op + "schema_version": 2}, op + "schema_version", AssistantBrowserRuleLiteral},
		"schema version 1.0":            {browserOpenFixture, map[string]any{op + "schema_version": json.RawMessage("1.0")}, "", ""},
		"schema version text":           {browserOpenFixture, map[string]any{op + "schema_version": "1"}, op + "schema_version", AssistantBrowserRuleType},
		"session id uppercase":          {browserOpenFixture, map[string]any{op + "browser_session_id": "assistant_browser_0123456789ABCDEF0123456789abcdef"}, op + "browser_session_id", AssistantBrowserRulePattern},
		"session id null":               {browserOpenFixture, map[string]any{op + "browser_session_id": nil}, op + "browser_session_id", AssistantBrowserRuleType},
		"engine firefox":                {browserOpenFixture, map[string]any{op + "engine": "firefox"}, op + "engine", AssistantBrowserRuleEnum},
		"profile persistent":            {browserOpenFixture, map[string]any{op + "profile": "persistent"}, op + "profile", AssistantBrowserRuleLiteral},
		"viewport width":                {browserOpenFixture, map[string]any{op + "viewport.width": 1281}, op + "viewport.width", AssistantBrowserRuleLiteral},
		"viewport extra":                {browserOpenFixture, map[string]any{op + "viewport.scale": 1}, op + "viewport.scale", AssistantBrowserRuleUnknownField},
		"origin http":                   {browserOpenFixture, map[string]any{op + "preview.origin": "http://p.preview.shortstack.dev"}, op + "preview.origin", AssistantBrowserRulePattern},
		"origin port":                   {browserOpenFixture, map[string]any{op + "preview.origin": "https://p.preview.shortstack.dev:8443"}, op + "preview.origin", AssistantBrowserRulePattern},
		"origin uppercase":              {browserOpenFixture, map[string]any{op + "preview.origin": "https://P.preview.shortstack.dev"}, op + "preview.origin", AssistantBrowserRulePattern},
		"origin too long":               {browserOpenFixture, map[string]any{op + "preview.origin": "https://" + strings.Repeat("a.", 127)}, op + "preview.origin", AssistantBrowserRuleTooLong},
		"auth path":                     {browserOpenFixture, map[string]any{op + "preview.auth_path": "/auth"}, op + "preview.auth_path", AssistantBrowserRuleLiteral},
		"token prefix":                  {browserOpenFixture, map[string]any{op + "access.token": "meltora-preview-v1.a.b"}, op + "access.token", AssistantBrowserRulePattern},
		"token too long":                {browserOpenFixture, map[string]any{op + "access.token": "meltora-preview-browser-v1.a." + strings.Repeat("b", 4096-29+1)}, op + "access.token", AssistantBrowserRuleTooLong},
		"token at limit":                {browserOpenFixture, map[string]any{op + "access.token": "meltora-preview-browser-v1.a." + strings.Repeat("b", 4096-29)}, "", ""},
		"access extra":                  {browserOpenFixture, map[string]any{op + "access.refresh": "x"}, op + "access.refresh", AssistantBrowserRuleUnknownField},
		"expires without seconds":       {browserOpenFixture, map[string]any{op + "access.expires_at": "2030-08-25T12:01Z"}, op + "access.expires_at", AssistantBrowserRuleDateTime},
		"expires lowercase":             {browserOpenFixture, map[string]any{op + "access.expires_at": "2030-08-25t12:01:00z"}, op + "access.expires_at", AssistantBrowserRuleDateTime},
		"expires february 30":           {browserOpenFixture, map[string]any{op + "access.expires_at": "2030-02-30T12:01:00Z"}, op + "access.expires_at", AssistantBrowserRuleDateTime},
		"expires 2100 leap day":         {browserOpenFixture, map[string]any{op + "access.expires_at": "2100-02-29T12:01:00Z"}, op + "access.expires_at", AssistantBrowserRuleDateTime},
		"expires 2028 leap day":         {browserOpenFixture, map[string]any{op + "access.expires_at": "2028-02-29T12:01:00Z"}, "", ""},
		"expires offset and fraction":   {browserOpenFixture, map[string]any{op + "access.expires_at": "2030-08-25T12:01:00.123456789+02:00"}, "", ""},
		"expires compact offset":        {browserOpenFixture, map[string]any{op + "access.expires_at": "2030-08-25T12:01:00+0200"}, op + "access.expires_at", AssistantBrowserRuleDateTime},
		"expires hour 24":               {browserOpenFixture, map[string]any{op + "access.expires_at": "2030-08-25T24:00:00Z"}, op + "access.expires_at", AssistantBrowserRuleDateTime},
		"two navigation origins":        {browserOpenFixture, map[string]any{op + "egress.navigation_origins": []any{"https://p-0123456789abcdef.preview.shortstack.dev", "https://b.example.com"}}, op + "egress.navigation_origins", AssistantBrowserRuleLength},
		"no navigation origin":          {browserOpenFixture, map[string]any{op + "egress.navigation_origins": []any{}}, op + "egress.navigation_origins", AssistantBrowserRuleLength},
		"navigation origin not https":   {browserOpenFixture, map[string]any{op + "egress.navigation_origins": []any{"http://a.example.com"}}, op + "egress.navigation_origins[0]", AssistantBrowserRulePattern},
		"no subresource hosts":          {browserOpenFixture, map[string]any{op + "egress.subresource_hosts": []any{}}, "", ""},
		"32 subresource hosts":          {browserOpenFixture, map[string]any{op + "egress.subresource_hosts": repeatHosts(32)}, "", ""},
		"33 subresource hosts":          {browserOpenFixture, map[string]any{op + "egress.subresource_hosts": repeatHosts(33)}, op + "egress.subresource_hosts", AssistantBrowserRuleTooMany},
		"duplicate subresource host":    {browserOpenFixture, map[string]any{op + "egress.subresource_hosts": []any{"a.example.com", "a.example.com"}}, op + "egress.subresource_hosts", AssistantBrowserRuleDuplicate},
		"uppercase subresource host":    {browserOpenFixture, map[string]any{op + "egress.subresource_hosts": []any{"A.example.com"}}, op + "egress.subresource_hosts[0]", AssistantBrowserRulePattern},
		"bare wildcard tld":             {browserOpenFixture, map[string]any{op + "egress.subresource_hosts": []any{"*.com"}}, op + "egress.subresource_hosts[0]", AssistantBrowserRulePattern},
		"subresource host too long":     {browserOpenFixture, map[string]any{op + "egress.subresource_hosts": []any{strings.Repeat("a.", 127) + "com"}}, op + "egress.subresource_hosts[0]", AssistantBrowserRuleTooLong},
		"max actions zero":              {browserOpenFixture, map[string]any{op + "limits.max_actions": 0}, op + "limits.max_actions", AssistantBrowserRuleOutOfRange},
		"max actions 201":               {browserOpenFixture, map[string]any{op + "limits.max_actions": 201}, op + "limits.max_actions", AssistantBrowserRuleOutOfRange},
		"max actions fraction":          {browserOpenFixture, map[string]any{op + "limits.max_actions": json.RawMessage("1.5")}, op + "limits.max_actions", AssistantBrowserRuleNotInteger},
		"max snapshot bytes over":       {browserOpenFixture, map[string]any{op + "limits.max_snapshot_bytes": 65537}, op + "limits.max_snapshot_bytes", AssistantBrowserRuleOutOfRange},
		"max log entries over":          {browserOpenFixture, map[string]any{op + "limits.max_log_entries": 201}, op + "limits.max_log_entries", AssistantBrowserRuleOutOfRange},
		"max log bytes over":            {browserOpenFixture, map[string]any{op + "limits.max_log_bytes": 32769}, op + "limits.max_log_bytes", AssistantBrowserRuleOutOfRange},
		"max screenshot bytes over":     {browserOpenFixture, map[string]any{op + "limits.max_screenshot_bytes": 1048577}, op + "limits.max_screenshot_bytes", AssistantBrowserRuleOutOfRange},
		"max full page height over":     {browserOpenFixture, map[string]any{op + "limits.max_full_page_height": 8193}, op + "limits.max_full_page_height", AssistantBrowserRuleOutOfRange},
		"limits at minimum":             {browserOpenFixture, map[string]any{op + "limits.max_actions": 1, op + "limits.max_snapshot_bytes": 1, op + "limits.max_log_entries": 1, op + "limits.max_log_bytes": 1, op + "limits.max_screenshot_bytes": 1, op + "limits.max_full_page_height": 1}, "", ""},
		"deadline missing":              {browserOpenFixture, map[string]any{op + "limits.deadline_at": assistantBrowserDeleteField}, op + "limits.deadline_at", AssistantBrowserRuleRequired},
		"case variant key":              {browserOpenFixture, map[string]any{op + "Schema_version": 1}, op + "Schema_version", AssistantBrowserRuleUnknownField},
		"operation missing":             {browserOpenFixture, map[string]any{browserOpenOp: assistantBrowserDeleteField}, browserOpenOp, AssistantBrowserRuleRequired},
		"other operation key":           {browserOpenFixture, map[string]any{"job": map[string]any{}}, "job", AssistantBrowserRuleUnknownField},
		"operation is not an object":    {browserOpenFixture, map[string]any{browserOpenOp: []any{}}, browserOpenOp, AssistantBrowserRuleType},
		"unknown browser command":       {browserOpenFixture, map[string]any{"command": "assistant_browser_session_reset"}, "command", AssistantBrowserRuleEnum},
		"open body under close command": {browserOpenFixture, map[string]any{"command": browserCloseOp}, browserCloseOp, AssistantBrowserRuleRequired},
	}
	runAssistantBrowserCommandMutations(t, cases)
}

func TestAssistantBrowserSessionCloseRules(t *testing.T) {
	op := browserCloseOp + "."
	cases := map[string]assistantBrowserMutation{
		"unknown reason":   {browserCloseFixture, map[string]any{op + "reason": "bored"}, op + "reason", AssistantBrowserRuleEnum},
		"reason missing":   {browserCloseFixture, map[string]any{op + "reason": assistantBrowserDeleteField}, op + "reason", AssistantBrowserRuleRequired},
		"session id short": {browserCloseFixture, map[string]any{op + "browser_session_id": "assistant_browser_0123"}, op + "browser_session_id", AssistantBrowserRulePattern},
	}
	for _, reason := range AssistantBrowserCloseReasons() {
		cases["reason "+reason] = assistantBrowserMutation{browserCloseFixture, map[string]any{op + "reason": reason}, "", ""}
	}
	runAssistantBrowserCommandMutations(t, cases)
	if len(AssistantBrowserCloseReasons()) != 12 {
		t.Fatalf("close reasons = %d, want 12", len(AssistantBrowserCloseReasons()))
	}
}

func TestAssistantBrowserActionRules(t *testing.T) {
	op := browserActionOp + "."
	action := op + "action."
	emoji := "\U0001F600"
	cases := map[string]assistantBrowserMutation{
		"action id pattern":            {browserActionFixture("click"), map[string]any{op + "action_id": "assistant_browser_action_xyz"}, op + "action_id", AssistantBrowserRulePattern},
		"action index zero":            {browserActionFixture("click"), map[string]any{op + "action_index": 0}, op + "action_index", AssistantBrowserRuleOutOfRange},
		"action index 200":             {browserActionFixture("click"), map[string]any{op + "action_index": 200}, "", ""},
		"action index 201":             {browserActionFixture("click"), map[string]any{op + "action_index": 201}, op + "action_index", AssistantBrowserRuleOutOfRange},
		"deadline bad":                 {browserActionFixture("click"), map[string]any{op + "deadline_at": "tomorrow"}, op + "deadline_at", AssistantBrowserRuleDateTime},
		"action not an object":         {browserActionFixture("click"), map[string]any{op + "action": "click"}, op + "action", AssistantBrowserRuleType},
		"kind missing":                 {browserActionFixture("click"), map[string]any{action + "kind": assistantBrowserDeleteField}, action + "kind", AssistantBrowserRuleRequired},
		"ref seven digits":             {browserActionFixture("click"), map[string]any{action + "ref": "e1234567"}, action + "ref", AssistantBrowserRulePattern},
		"ref six digits":               {browserActionFixture("click"), map[string]any{action + "ref": "e123456"}, "", ""},
		"ref uppercase":                {browserActionFixture("click"), map[string]any{action + "ref": "E1"}, action + "ref", AssistantBrowserRulePattern},
		"click extra":                  {browserActionFixture("click"), map[string]any{action + "selector": "#x"}, action + "selector", AssistantBrowserRuleUnknownField},
		"type empty text":              {browserActionFixture("type"), map[string]any{action + "text": ""}, "", ""},
		"type text at limit":           {browserActionFixture("type"), map[string]any{action + "text": strings.Repeat("a", 2000)}, "", ""},
		"type text over limit":         {browserActionFixture("type"), map[string]any{action + "text": strings.Repeat("a", 2001)}, action + "text", AssistantBrowserRuleTooLong},
		"type astral at limit":         {browserActionFixture("type"), map[string]any{action + "text": strings.Repeat(emoji, 2000)}, "", ""},
		"type astral over limit":       {browserActionFixture("type"), map[string]any{action + "text": strings.Repeat(emoji, 2001)}, action + "text", AssistantBrowserRuleTooLong},
		"select astral at limit":       {browserActionFixture("select"), map[string]any{action + "values": []any{strings.Repeat(emoji, 200)}}, "", ""},
		"select astral over limit":     {browserActionFixture("select"), map[string]any{action + "values": []any{strings.Repeat(emoji, 201)}}, action + "values[0]", AssistantBrowserRuleTooLong},
		"wait for astral at limit":     {browserActionFixture("wait_for"), map[string]any{action + "text": strings.Repeat(emoji, 200)}, "", ""},
		"wait for astral over limit":   {browserActionFixture("wait_for"), map[string]any{action + "text": strings.Repeat(emoji, 201)}, action + "text", AssistantBrowserRuleTooLong},
		"type submit missing":          {browserActionFixture("type"), map[string]any{action + "submit": assistantBrowserDeleteField}, action + "submit", AssistantBrowserRuleRequired},
		"type submit text":             {browserActionFixture("type"), map[string]any{action + "submit": "true"}, action + "submit", AssistantBrowserRuleType},
		"select no values":             {browserActionFixture("select"), map[string]any{action + "values": []any{}}, action + "values", AssistantBrowserRuleTooFew},
		"select 21 values":             {browserActionFixture("select"), map[string]any{action + "values": repeatValues(21, "v")}, action + "values", AssistantBrowserRuleTooMany},
		"select 20 values":             {browserActionFixture("select"), map[string]any{action + "values": repeatValues(20, "v")}, "", ""},
		"select empty value":           {browserActionFixture("select"), map[string]any{action + "values": []any{""}}, action + "values[0]", AssistantBrowserRuleTooShort},
		"select long value":            {browserActionFixture("select"), map[string]any{action + "values": []any{strings.Repeat("v", 201)}}, action + "values[0]", AssistantBrowserRuleTooLong},
		"select value at limit":        {browserActionFixture("select"), map[string]any{action + "values": []any{strings.Repeat("v", 200)}}, "", ""},
		"wait for nothing":             {browserActionFixture("wait_for"), map[string]any{action + "text": assistantBrowserDeleteField, action + "ref": assistantBrowserDeleteField, action + "load_state": assistantBrowserDeleteField}, op + "action", AssistantBrowserRuleExactlyOne},
		"wait for two targets":         {browserActionFixture("wait_for"), map[string]any{action + "ref": "e1", action + "load_state": "load"}, op + "action", AssistantBrowserRuleExactlyOne},
		"wait for timeout low":         {browserActionFixture("wait_for"), map[string]any{action + "timeout_ms": 99}, action + "timeout_ms", AssistantBrowserRuleOutOfRange},
		"wait for timeout high":        {browserActionFixture("wait_for"), map[string]any{action + "timeout_ms": 30001}, action + "timeout_ms", AssistantBrowserRuleOutOfRange},
		"wait for timeout bounds":      {browserActionFixture("wait_for"), map[string]any{action + "timeout_ms": 30000}, "", ""},
		"wait for load state":          {browserActionFixture("wait_for"), map[string]any{action + "load_state": "domcontentloaded"}, action + "load_state", AssistantBrowserRuleEnum},
		"wait for empty text":          {browserActionFixture("wait_for"), map[string]any{action + "text": ""}, action + "text", AssistantBrowserRuleTooShort},
		"wait for long text":           {browserActionFixture("wait_for"), map[string]any{action + "text": strings.Repeat("w", 201)}, action + "text", AssistantBrowserRuleTooLong},
		"screenshot full page missing": {browserActionFixture("screenshot"), map[string]any{action + "full_page": assistantBrowserDeleteField}, action + "full_page", AssistantBrowserRuleRequired},
		"snapshot extra":               {browserActionFixture("snapshot"), map[string]any{action + "depth": 2}, action + "depth", AssistantBrowserRuleUnknownField},
		"console extra":                {browserActionFixture("console"), map[string]any{action + "level": "error"}, action + "level", AssistantBrowserRuleUnknownField},
		"network errors extra":         {browserActionFixture("network_errors"), map[string]any{action + "all": true}, action + "all", AssistantBrowserRuleUnknownField},
		"open query":                   {browserActionFixture("open"), map[string]any{action + "path": "/a?b=c"}, action + "path", AssistantBrowserRulePathQuery},
		"open fragment":                {browserActionFixture("open"), map[string]any{action + "path": "/a#b"}, action + "path", AssistantBrowserRulePathFragment},
		"open delete character":        {browserActionFixture("open"), map[string]any{action + "path": "/a\u007f"}, action + "path", AssistantBrowserRulePathControlCharacter},
		"open path at limit":           {browserActionFixture("open"), map[string]any{action + "path": "/" + strings.Repeat("é", 1023) + "a"}, "", ""},
		"open path over limit":         {browserActionFixture("open"), map[string]any{action + "path": "/" + strings.Repeat("é", 1024)}, action + "path", AssistantBrowserRulePathTooLong},
		"open root":                    {browserActionFixture("open"), map[string]any{action + "path": "/"}, "", ""},
	}
	runAssistantBrowserCommandMutations(t, cases)
}

func repeatValues(count int, prefix string) []any {
	values := make([]any, count)
	for index := range values {
		values[index] = prefix + strings.Repeat("x", index)
	}
	return values
}

func TestAssistantBrowserSignInRules(t *testing.T) {
	action := browserActionOp + ".action."
	credential := action + "credential."
	fixture := browserActionFixture("sign_in")
	emoji := "\U0001F600"
	cases := map[string]assistantBrowserMutation{
		"account uppercase":           {fixture, map[string]any{action + "account_id": "Admin"}, action + "account_id", AssistantBrowserRulePattern},
		"account 40 characters":       {fixture, map[string]any{action + "account_id": "a" + strings.Repeat("b", 39)}, "", ""},
		"account 41 characters":       {fixture, map[string]any{action + "account_id": "a" + strings.Repeat("b", 40)}, action + "account_id", AssistantBrowserRulePattern},
		"username ref omitted":        {fixture, map[string]any{action + "username_ref": assistantBrowserDeleteField}, "", ""},
		"username ref bad":            {fixture, map[string]any{action + "username_ref": "#user"}, action + "username_ref", AssistantBrowserRulePattern},
		"submit missing":              {fixture, map[string]any{action + "submit": assistantBrowserDeleteField}, action + "submit", AssistantBrowserRuleRequired},
		"credential extra":            {fixture, map[string]any{credential + "otp": "123456"}, credential + "otp", AssistantBrowserRuleUnknownField},
		"credential null":             {fixture, map[string]any{action + "credential": nil}, action + "credential", AssistantBrowserRuleType},
		"username two characters":     {fixture, map[string]any{credential + "username": "ab"}, credential + "username", AssistantBrowserRuleSignInLength},
		"username three characters":   {fixture, map[string]any{credential + "username": "abc"}, "", ""},
		"username 254 astral":         {fixture, map[string]any{credential + "username": strings.Repeat(emoji, 254)}, "", ""},
		"username 255 characters":     {fixture, map[string]any{credential + "username": strings.Repeat("u", 255)}, credential + "username", AssistantBrowserRuleSignInLength},
		"username leading space":      {fixture, map[string]any{credential + "username": " user"}, credential + "username", AssistantBrowserRuleUsernameWhitespace},
		"username trailing nbsp":      {fixture, map[string]any{credential + "username": "user\u00a0"}, credential + "username", AssistantBrowserRuleUsernameWhitespace},
		"username trailing ideograph": {fixture, map[string]any{credential + "username": "user\u3000"}, credential + "username", AssistantBrowserRuleUsernameWhitespace},
		"username leading bom":        {fixture, map[string]any{credential + "username": "\ufeffuser"}, credential + "username", AssistantBrowserRuleUsernameWhitespace},
		"username inner space":        {fixture, map[string]any{credential + "username": "fixture user"}, "", ""},
		"username zero width space":   {fixture, map[string]any{credential + "username": "user\u200b"}, "", ""},
		"username tab":                {fixture, map[string]any{credential + "username": "us\ter"}, credential + "username", AssistantBrowserRuleSignInControlCharacter},
		"password seven":              {fixture, map[string]any{credential + "password": "1234567"}, credential + "password", AssistantBrowserRuleSignInLength},
		"password eight":              {fixture, map[string]any{credential + "password": "12345678"}, "", ""},
		"password 256":                {fixture, map[string]any{credential + "password": strings.Repeat("p", 256)}, "", ""},
		"password 256 astral":         {fixture, map[string]any{credential + "password": strings.Repeat(emoji, 256)}, "", ""},
		"password 257":                {fixture, map[string]any{credential + "password": strings.Repeat("p", 257)}, credential + "password", AssistantBrowserRuleSignInLength},
		"password delete character":   {fixture, map[string]any{credential + "password": "password\u007f"}, credential + "password", AssistantBrowserRuleSignInControlCharacter},
		"password leading space":      {fixture, map[string]any{credential + "password": " password"}, "", ""},
	}
	runAssistantBrowserCommandMutations(t, cases)
}

func TestAssistantBrowserCommandErrorsNeverCarrySecrets(t *testing.T) {
	payload := assistantBrowserFixturePayload(t, "valid", browserOpenFixture)
	setAssistantBrowserField(t, payload, browserOpenOp+".access.token", browserTokenSentinel+"!")
	_, err := ParseAssistantBrowserCommandPayload(marshalAssistantBrowserPayload(t, payload))
	if err == nil || strings.Contains(err.Error(), "dG9rZW4tc2VudGluZWw") {
		t.Fatalf("token error = %v", err)
	}
	signIn := assistantBrowserFixturePayload(t, "valid", browserActionFixture("sign_in"))
	setAssistantBrowserField(t, signIn, browserActionOp+".action.credential.password", "sentinel-password\u0001")
	_, err = ParseAssistantBrowserCommandPayload(marshalAssistantBrowserPayload(t, signIn))
	if err == nil || strings.Contains(err.Error(), "sentinel-password") {
		t.Fatalf("password error = %v", err)
	}
}

func TestAssistantBrowserSecretsAreRedactedWhenFormatted(t *testing.T) {
	command, err := ParseAssistantBrowserCommandPayload(readAssistantBrowserFixture(t, "valid", browserActionFixture("sign_in")).Payload)
	if err != nil {
		t.Fatal(err)
	}
	credential := *command.Action.Action.Credential
	open, err := ParseAssistantBrowserCommandPayload(readAssistantBrowserFixture(t, "valid", browserOpenFixture).Payload)
	if err != nil {
		t.Fatal(err)
	}
	access := open.SessionOpen.Access
	for _, formatted := range []string{
		credential.String(), credential.GoString(), credential.LogValue().String(),
		access.String(), access.GoString(), access.LogValue().String(),
	} {
		if strings.Contains(formatted, "fixture-password-1") || strings.Contains(formatted, "fixture-user") || strings.Contains(formatted, "c2lnbmF0dXJl") {
			t.Fatalf("formatted secret %q", formatted)
		}
	}
}

func TestAssistantBrowserCommandRefusesMalformedJSON(t *testing.T) {
	for name, raw := range map[string]string{
		"not json":        `{`,
		"trailing":        `{"command":"assistant_browser_session_close"} {}`,
		"array":           `[]`,
		"command number":  `{"command":1}`,
		"command missing": `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseAssistantBrowserCommandPayload([]byte(raw)); err == nil {
				t.Fatal("malformed payload accepted")
			}
		})
	}
}

func TestAssistantBrowserCommandUsesTheLastDuplicateKey(t *testing.T) {
	raw := readAssistantBrowserFixture(t, "valid", browserCloseFixture).Payload
	duplicated := strings.Replace(string(raw), `"reason"`, `"reason": "bored", "reason"`, 1)
	command, err := ParseAssistantBrowserCommandPayload([]byte(duplicated))
	if err != nil || command.SessionClose == nil || command.SessionClose.Reason == "bored" {
		t.Fatalf("command=%+v err=%v", command, err)
	}
}
