package v1

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

const (
	browserOpenedFixture    = "event--assistant-browser-session-state-opened.json"
	browserClosedFixture    = "event--assistant-browser-session-state-closed.json"
	browserFailedFixture    = "event--assistant-browser-session-state-failed.json"
	browserCompletedFixture = "event--assistant-browser-action-result-completed.json"
	browserScreenshotResult = "event--assistant-browser-action-result-screenshot.json"
	browserFailedResult     = "event--assistant-browser-action-result-failed.json"
)

func runAssistantBrowserEventMutations(t *testing.T, cases map[string]assistantBrowserMutation) {
	t.Helper()
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			payload := assistantBrowserFixturePayload(t, "valid", test.fixture)
			for path, value := range test.changes {
				setAssistantBrowserField(t, payload, path, value)
			}
			raw := marshalAssistantBrowserPayload(t, payload)
			var err error
			if strings.Contains(test.fixture, "session-state") {
				_, err = ParseAssistantBrowserSessionStateEvent(raw)
			} else {
				_, err = ParseAssistantBrowserActionResultEvent(raw)
			}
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

func TestAssistantBrowserSessionStateRules(t *testing.T) {
	cases := map[string]assistantBrowserMutation{
		"sequence zero":              {browserOpenedFixture, map[string]any{"sequence": 0}, "sequence", AssistantBrowserRuleOutOfRange},
		"sequence maximum":           {browserOpenedFixture, map[string]any{"sequence": 2147483647}, "", ""},
		"sequence over maximum":      {browserOpenedFixture, map[string]any{"sequence": 2147483648}, "sequence", AssistantBrowserRuleOutOfRange},
		"kind other":                 {browserOpenedFixture, map[string]any{"kind": "assistant_browser_action_result"}, "kind", AssistantBrowserRuleLiteral},
		"state unknown":              {browserOpenedFixture, map[string]any{"state": "paused"}, "state", AssistantBrowserRuleEnum},
		"opened without engine":      {browserOpenedFixture, map[string]any{"engine_version": assistantBrowserDeleteField}, "engine_version", AssistantBrowserRuleStateFields},
		"opened with failure":        {browserOpenedFixture, map[string]any{"failure_code": "page_crashed"}, "failure_code", AssistantBrowserRuleStateFields},
		"profile not fresh":          {browserOpenedFixture, map[string]any{"profile_fresh": false}, "profile_fresh", AssistantBrowserRuleLiteral},
		"engine version space":       {browserOpenedFixture, map[string]any{"engine_version": "131 beta"}, "engine_version", AssistantBrowserRulePattern},
		"engine version empty":       {browserOpenedFixture, map[string]any{"engine_version": ""}, "engine_version", AssistantBrowserRuleTooShort},
		"engine version 64":          {browserOpenedFixture, map[string]any{"engine_version": strings.Repeat("1", 64)}, "", ""},
		"engine version 65":          {browserOpenedFixture, map[string]any{"engine_version": strings.Repeat("1", 65)}, "engine_version", AssistantBrowserRuleTooLong},
		"closed with engine":         {browserClosedFixture, map[string]any{"engine_version": "1"}, "engine_version", AssistantBrowserRuleStateFields},
		"closed with profile":        {browserClosedFixture, map[string]any{"profile_fresh": true}, "profile_fresh", AssistantBrowserRuleStateFields},
		"closed with failure":        {browserClosedFixture, map[string]any{"failure_code": "page_crashed"}, "failure_code", AssistantBrowserRuleStateFields},
		"failed without code":        {browserFailedFixture, map[string]any{"failure_code": assistantBrowserDeleteField}, "failure_code", AssistantBrowserRuleStateFields},
		"failed with sign in code":   {browserFailedFixture, map[string]any{"failure_code": "sign_in_field_invalid"}, "failure_code", AssistantBrowserRuleEnum},
		"failed with unknown code":   {browserFailedFixture, map[string]any{"failure_code": "oops"}, "failure_code", AssistantBrowserRuleEnum},
		"failed with free text":      {browserFailedFixture, map[string]any{"message": "boom"}, "message", AssistantBrowserRuleUnknownField},
		"failed with browser launch": {browserFailedFixture, map[string]any{"failure_code": "browser_launch_failed"}, "", ""},
	}
	runAssistantBrowserEventMutations(t, cases)
}

func consoleEntries(count int, text string) []any {
	entries := make([]any, count)
	for index := range entries {
		entries[index] = map[string]any{"level": "log", "text": text, "path": "/"}
	}
	return entries
}

func networkEntries(count int, path string) []any {
	entries := make([]any, count)
	for index := range entries {
		entries[index] = map[string]any{"method": "GET", "host": "h.io", "path": path, "status": 404}
	}
	return entries
}

func TestAssistantBrowserActionResultRules(t *testing.T) {
	cases := map[string]assistantBrowserMutation{
		"duration maximum":              {browserCompletedFixture, map[string]any{"duration_ms": 600000}, "", ""},
		"duration over":                 {browserCompletedFixture, map[string]any{"duration_ms": 600001}, "duration_ms", AssistantBrowserRuleOutOfRange},
		"duration negative":             {browserCompletedFixture, map[string]any{"duration_ms": -1}, "duration_ms", AssistantBrowserRuleOutOfRange},
		"duration zero":                 {browserCompletedFixture, map[string]any{"duration_ms": 0}, "", ""},
		"outcome unknown":               {browserCompletedFixture, map[string]any{"outcome": "skipped"}, "outcome", AssistantBrowserRuleEnum},
		"cancelled without code":        {browserCompletedFixture, map[string]any{"outcome": "cancelled"}, "", ""},
		"completed with code":           {browserCompletedFixture, map[string]any{"failure_code": "page_crashed"}, "failure_code", AssistantBrowserRuleFailureCodePresence},
		"failed unknown code":           {browserFailedResult, map[string]any{"failure_code": "oops"}, "failure_code", AssistantBrowserRuleEnum},
		"page missing":                  {browserCompletedFixture, map[string]any{"page": assistantBrowserDeleteField}, "page", AssistantBrowserRuleRequired},
		"page null":                     {browserCompletedFixture, map[string]any{"page": nil}, "", ""},
		"page fragment":                 {browserCompletedFixture, map[string]any{"page.path": "/a#b"}, "page.path", AssistantBrowserRulePathFragment},
		"page scheme":                   {browserCompletedFixture, map[string]any{"page.path": "about:blank"}, "page.path", AssistantBrowserRulePathScheme},
		"page origin":                   {browserCompletedFixture, map[string]any{"page.origin": "https://a.example.com:444"}, "page.origin", AssistantBrowserRulePattern},
		"page title at limit":           {browserCompletedFixture, map[string]any{"page.title": strings.Repeat("é", 512)}, "", ""},
		"page title over limit":         {browserCompletedFixture, map[string]any{"page.title": strings.Repeat("é", 512) + "a"}, "page.title", AssistantBrowserRuleTooLong},
		"page title nul":                {browserCompletedFixture, map[string]any{"page.title": "a\u0000"}, "page.title", AssistantBrowserRuleNul},
		"page title control":            {browserCompletedFixture, map[string]any{"page.title": "a\u0001"}, "", ""},
		"page status low":               {browserCompletedFixture, map[string]any{"page.status_code": 99}, "page.status_code", AssistantBrowserRuleOutOfRange},
		"page status high":              {browserCompletedFixture, map[string]any{"page.status_code": 600}, "page.status_code", AssistantBrowserRuleOutOfRange},
		"page status omitted":           {browserCompletedFixture, map[string]any{"page.status_code": assistantBrowserDeleteField}, "", ""},
		"snapshot null":                 {browserCompletedFixture, map[string]any{"snapshot": nil}, "snapshot", AssistantBrowserRuleType},
		"snapshot at limit":             {browserCompletedFixture, map[string]any{"snapshot.text": strings.Repeat("s", 65536)}, "", ""},
		"snapshot truncated missing":    {browserCompletedFixture, map[string]any{"snapshot.truncated": assistantBrowserDeleteField}, "snapshot.truncated", AssistantBrowserRuleRequired},
		"console 200 entries":           {browserCompletedFixture, map[string]any{"console.entries": consoleEntries(200, "x")}, "", ""},
		"console entry at limit":        {browserCompletedFixture, map[string]any{"console.entries": consoleEntries(1, strings.Repeat("c", 1024))}, "", ""},
		"console entry over limit":      {browserCompletedFixture, map[string]any{"console.entries": consoleEntries(1, strings.Repeat("c", 1025))}, "console.entries[0].text", AssistantBrowserRuleTooLong},
		"console total at limit":        {browserCompletedFixture, map[string]any{"console.entries": consoleEntries(32, strings.Repeat("c", 1024))}, "", ""},
		"console total over limit":      {browserCompletedFixture, map[string]any{"console.entries": append(consoleEntries(32, strings.Repeat("c", 1024)), consoleEntries(1, "c")...)}, "console.entries", AssistantBrowserRuleTotalTooLarge},
		"console level":                 {browserCompletedFixture, map[string]any{"console.entries": []any{map[string]any{"level": "debug", "text": "x", "path": "/"}}}, "console.entries[0].level", AssistantBrowserRuleEnum},
		"console path over limit":       {browserCompletedFixture, map[string]any{"console.entries": []any{map[string]any{"level": "log", "text": "x", "path": strings.Repeat("p", 2049)}}}, "console.entries[0].path", AssistantBrowserRuleTooLong},
		"console entries null":          {browserCompletedFixture, map[string]any{"console.entries": nil}, "console.entries", AssistantBrowserRuleType},
		"network 200 entries":           {browserCompletedFixture, map[string]any{"network_errors.entries": networkEntries(200, "/")}, "", ""},
		"network 201 entries":           {browserCompletedFixture, map[string]any{"network_errors.entries": networkEntries(201, "/")}, "network_errors.entries", AssistantBrowserRuleTooMany},
		"network total at limit":        {browserCompletedFixture, map[string]any{"network_errors.entries": networkEntries(16, "/"+strings.Repeat("p", 2043))}, "", ""},
		"network total over limit":      {browserCompletedFixture, map[string]any{"network_errors.entries": append(networkEntries(16, "/"+strings.Repeat("p", 2043)), networkEntries(1, "")...)}, "network_errors.entries", AssistantBrowserRuleTotalTooLarge},
		"network status and code":       {browserCompletedFixture, map[string]any{"network_errors.entries": []any{map[string]any{"method": "GET", "host": "h.io", "path": "/", "status": 500, "error_code": "dns"}}}, "network_errors.entries[0]", AssistantBrowserRuleExactlyOne},
		"network neither":               {browserCompletedFixture, map[string]any{"network_errors.entries": []any{map[string]any{"method": "GET", "host": "h.io", "path": "/"}}}, "network_errors.entries[0]", AssistantBrowserRuleExactlyOne},
		"network unknown code":          {browserCompletedFixture, map[string]any{"network_errors.entries": []any{map[string]any{"method": "GET", "host": "h.io", "path": "/", "error_code": "refused"}}}, "network_errors.entries[0].error_code", AssistantBrowserRuleEnum},
		"network method lowercase":      {browserCompletedFixture, map[string]any{"network_errors.entries": []any{map[string]any{"method": "get", "host": "h.io", "path": "/", "status": 500}}}, "network_errors.entries[0].method", AssistantBrowserRulePattern},
		"network method 17 letters":     {browserCompletedFixture, map[string]any{"network_errors.entries": []any{map[string]any{"method": strings.Repeat("G", 17), "host": "h.io", "path": "/", "status": 500}}}, "network_errors.entries[0].method", AssistantBrowserRulePattern},
		"network host space":            {browserCompletedFixture, map[string]any{"network_errors.entries": []any{map[string]any{"method": "GET", "host": "h io", "path": "/", "status": 500}}}, "network_errors.entries[0].host", AssistantBrowserRulePattern},
		"network host empty":            {browserCompletedFixture, map[string]any{"network_errors.entries": []any{map[string]any{"method": "GET", "host": "", "path": "/", "status": 500}}}, "network_errors.entries[0].host", AssistantBrowserRuleTooShort},
		"network host 254":              {browserCompletedFixture, map[string]any{"network_errors.entries": []any{map[string]any{"method": "GET", "host": strings.Repeat("h", 254), "path": "/", "status": 500}}}, "network_errors.entries[0].host", AssistantBrowserRuleTooLong},
		"network every code":            {browserCompletedFixture, map[string]any{"network_errors.entries": everyNetworkErrorCode()}, "", ""},
		"screenshot media type":         {browserScreenshotResult, map[string]any{"screenshot.media_type": "image/jpeg"}, "screenshot.media_type", AssistantBrowserRuleLiteral},
		"screenshot three characters":   {browserScreenshotResult, map[string]any{"screenshot.data_base64": "AAA"}, "screenshot.data_base64", AssistantBrowserRuleTooShort},
		"screenshot one padding":        {browserScreenshotResult, map[string]any{"screenshot.data_base64": "AAA="}, "", ""},
		"screenshot unpadded":           {browserScreenshotResult, map[string]any{"screenshot.data_base64": "AAAAA"}, "screenshot.data_base64", AssistantBrowserRuleBase64},
		"screenshot url alphabet":       {browserScreenshotResult, map[string]any{"screenshot.data_base64": "AA-_"}, "screenshot.data_base64", AssistantBrowserRuleBase64},
		"screenshot decodes at limit":   {browserScreenshotResult, map[string]any{"screenshot.data_base64": strings.Repeat("A", 1398100) + "AA=="}, "", ""},
		"screenshot decodes over limit": {browserScreenshotResult, map[string]any{"screenshot.data_base64": strings.Repeat("A", 1398100) + "AAA="}, "screenshot.data_base64", AssistantBrowserRuleBase64DecodedTooLarge},
		"screenshot width":              {browserScreenshotResult, map[string]any{"screenshot.width": 1281}, "screenshot.width", AssistantBrowserRuleOutOfRange},
		"screenshot height":             {browserScreenshotResult, map[string]any{"screenshot.height": 8193}, "screenshot.height", AssistantBrowserRuleOutOfRange},
		"screenshot height maximum":     {browserScreenshotResult, map[string]any{"screenshot.height": 8192}, "", ""},
		"screenshot digest uppercase":   {browserScreenshotResult, map[string]any{"screenshot.sha256": strings.Repeat("A", 64)}, "screenshot.sha256", AssistantBrowserRulePattern},
	}
	runAssistantBrowserEventMutations(t, cases)
}

func everyNetworkErrorCode() []any {
	var entries []any
	for _, code := range AssistantBrowserNetworkErrorCodes() {
		entries = append(entries, map[string]any{"method": "GET", "host": "h.io", "path": "/", "error_code": code})
	}
	return entries
}

func largestActionResult(t *testing.T) map[string]any {
	t.Helper()
	payload := assistantBrowserFixturePayload(t, "valid", browserCompletedFixture)
	console := make([]any, 200)
	for index := range console {
		console[index] = map[string]any{"level": "log", "text": strings.Repeat("c", 163), "path": "/" + strings.Repeat("p", 2047)}
	}
	payload["console"] = map[string]any{"entries": console, "truncated": true}
	payload["snapshot"] = map[string]any{"text": strings.Repeat("\u0001", 65536), "truncated": true}
	png := []byte(strings.Repeat("P", 1048576))
	sum := sha256.Sum256(png)
	payload["screenshot"] = map[string]any{
		"media_type": "image/png", "data_base64": base64.StdEncoding.EncodeToString(png),
		"width": 1280, "height": 8192, "sha256": hex.EncodeToString(sum[:]),
	}
	return payload
}

func TestAssistantBrowserActionResultTotalSizeLimit(t *testing.T) {
	payload := largestActionResult(t)
	raw := marshalAssistantBrowserPayload(t, payload)
	_, err := ParseAssistantBrowserActionResultEvent(raw)
	assertAssistantBrowserRefusal(t, err, "", AssistantBrowserRuleResultTooLarge)

	value, err := decodePreviewBlueprintJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	size, err := PreviewBlueprintDraftJSONByteLength(value)
	if err != nil {
		t.Fatal(err)
	}
	over := size - AssistantBrowserMaxActionResultBytes
	removed := (over + 5) / 6
	padding := AssistantBrowserMaxActionResultBytes - (size - removed*6)
	text := strings.Repeat("\u0001", 65536-removed) + strings.Repeat("a", padding)
	payload["snapshot"].(map[string]any)["text"] = text
	atLimit := marshalAssistantBrowserPayload(t, payload)
	if _, err := ParseAssistantBrowserActionResultEvent(atLimit); err != nil {
		t.Fatalf("result at the limit refused: %v", err)
	}
	payload["snapshot"].(map[string]any)["text"] = text + "a"
	_, err = ParseAssistantBrowserActionResultEvent(marshalAssistantBrowserPayload(t, payload))
	assertAssistantBrowserRefusal(t, err, "", AssistantBrowserRuleResultTooLarge)
}

func TestAssistantBrowserOutgoingEventValidators(t *testing.T) {
	opened := AssistantBrowserSessionStateEvent{
		Kind: AssistantBrowserSessionStateEventKind, SchemaVersion: AssistantBrowserSchemaVersion,
		BrowserSessionID: "assistant_browser_0123456789abcdef0123456789abcdef", Sequence: 1,
		State: AssistantBrowserSessionOpened, EngineVersion: "131.0.6778.85", ProfileFresh: true,
	}
	if err := ValidateAssistantBrowserSessionStateEvent(opened); err != nil {
		t.Fatalf("opened refused: %v", err)
	}
	opened.ProfileFresh = false
	assertAssistantBrowserRefusal(t, ValidateAssistantBrowserSessionStateEvent(opened), "profile_fresh", AssistantBrowserRuleStateFields)

	result := AssistantBrowserActionResultEvent{
		Kind: AssistantBrowserActionResultEventKind, SchemaVersion: AssistantBrowserSchemaVersion,
		BrowserSessionID: "assistant_browser_0123456789abcdef0123456789abcdef",
		ActionID:         "assistant_browser_action_0123456789abcdef0123456789abcdef",
		Sequence:         2, Outcome: AssistantBrowserActionFailed, FailureCode: "element_not_found",
	}
	if err := ValidateAssistantBrowserActionResultEvent(result); err != nil {
		t.Fatalf("failed result refused: %v", err)
	}
	result.Console = &AssistantBrowserConsole{}
	assertAssistantBrowserRefusal(t, ValidateAssistantBrowserActionResultEvent(result), "console.entries", AssistantBrowserRuleType)
	result.Console = &AssistantBrowserConsole{Entries: []AssistantBrowserConsoleEntry{}}
	result.Page = &AssistantBrowserPage{Origin: "https://p.example.com", Path: "/a?b", Title: ""}
	if err := ValidateAssistantBrowserActionResultEvent(result); err != nil {
		t.Fatalf("result with page refused: %v", err)
	}
	result.FailureCode = ""
	assertAssistantBrowserRefusal(t, ValidateAssistantBrowserActionResultEvent(result), "failure_code", AssistantBrowserRuleFailureCodePresence)
	raw, err := json.Marshal(result)
	if err != nil || !strings.Contains(string(raw), `"page":{`) {
		t.Fatalf("raw=%s err=%v", raw, err)
	}
	result.Page = nil
	raw, _ = json.Marshal(result)
	if !strings.Contains(string(raw), `"page":null`) {
		t.Fatalf("a missing page must be sent as null: %s", raw)
	}
	if len(AssistantBrowserRunnerFailureCodes()) != 10 {
		t.Fatalf("runner failure codes = %d, want 10", len(AssistantBrowserRunnerFailureCodes()))
	}
}
