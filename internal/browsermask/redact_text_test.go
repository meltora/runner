package browsermask

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestRedactText(t *testing.T) {
	cases := []struct {
		name   string
		text   string
		values []string
		want   string
	}{
		{"token in text", "before meltora-preview-browser-v1.eyJleHAiOjF9.c2lnbmF0dXJl after", []string{}, "before [redacted] after"},
		{"token in auth query", "/__meltora/auth?t=meltora-preview-browser-v1.eyJleHAiOjF9.c2lnbmF0dXJl&r=/", []string{}, "/__meltora/auth?t=[redacted]&r=/"},
		{"cookie name and value", "cookie __Host-meltora_preview_browser=abcDEF_123-x; a=b", []string{}, "cookie [redacted]; a=b"},
		{"cookie name alone", "name __Host-meltora_preview_browser", []string{}, "name [redacted]"},
		{"human preview cookie", "__Host-meltora_preview=xyz", []string{}, "[redacted]"},
		{"bare token context", "meltora-preview-browser-v1.", []string{}, "[redacted]"},
		{"unrelated text", "Welcome to the dashboard", []string{}, "Welcome to the dashboard"},
		{"REQ-47 raw values", "hi fixture-user@example.test and fixture password/1&x", []string{"fixture-user@example.test", "fixture password/1&x"}, "hi [redacted] and [redacted]"},
		{"REQ-47 percent-encoded values with the token", "/login?u=fixture-user%40example.test&p=fixture%20password%2F1%26x&t=meltora-preview-browser-v1.eyJleHAiOjF9.c2lnbmF0dXJl", []string{"fixture-user@example.test", "fixture password/1&x"}, "/login?u=[redacted]&p=[redacted]&t=[redacted]"},
		{"REQ-47 longer value first", "secret-longer", []string{"secret", "secret-longer"}, "[redacted]"},
		{"REQ-47 empty value", "plain", []string{""}, "plain"},
		{"REQ-47 no values", "plain", []string{}, "plain"},
		{"REQ-47 encodeURI form", "/login/fixture%20password/1&x", []string{"fixture-user@example.test", "fixture password/1&x"}, "/login/[redacted]"},
		{"B16-R1-01 raw", "/login?u=qa user+1@example.test&p=horse batt!ery*('x')~%&next=%2Fhome", []string{"qa user+1@example.test", "horse batt!ery*('x')~%"}, "/login?u=[redacted]&p=[redacted]&next=%2Fhome"},
		{"B16-R1-01 encodeURIComponent", "/login?u=qa%20user%2B1%40example.test&p=horse%20batt!ery*('x')~%25&next=%2Fhome", []string{"qa user+1@example.test", "horse batt!ery*('x')~%"}, "/login?u=[redacted]&p=[redacted]&next=%2Fhome"},
		{"B16-R1-01 encodeURI", "/login?u=qa%20user+1@example.test&p=horse%20batt!ery*('x')~%25&next=%2Fhome", []string{"qa user+1@example.test", "horse batt!ery*('x')~%"}, "/login?u=[redacted]&p=[redacted]&next=%2Fhome"},
		{"B16-R1-01 application/x-www-form-urlencoded", "/login?u=qa+user%2B1%40example.test&p=horse+batt%21ery*%28%27x%27%29%7E%25&next=%2Fhome", []string{"qa user+1@example.test", "horse batt!ery*('x')~%"}, "/login?u=[redacted]&p=[redacted]&next=%2Fhome"},
		{"B16-R1-01 encodeURIComponent with lowercase escapes", "/login?u=qa%20user%2b1%40example.test&p=horse%20batt!ery*('x')~%25&next=%2Fhome", []string{"qa user+1@example.test", "horse batt!ery*('x')~%"}, "/login?u=[redacted]&p=[redacted]&next=%2Fhome"},
		{"B16-R1-01 form-urlencoded with lowercase escapes", "/login?u=qa+user%2b1%40example.test&p=horse+batt%21ery*%28%27x%27%29%7e%25&next=%2Fhome", []string{"qa user+1@example.test", "horse batt!ery*('x')~%"}, "/login?u=[redacted]&p=[redacted]&next=%2Fhome"},
		{"B16-R1-01 URL parser path segment", "/login?u=qa%20user+1@example.test&p=horse%20batt!ery*('x')~%&next=%2Fhome", []string{"qa user+1@example.test", "horse batt!ery*('x')~%"}, "/login?u=[redacted]&p=[redacted]&next=%2Fhome"},
		{"B16-R1-01 URL parser query value", "/login?u=qa%20user+1@example.test&p=horse%20batt!ery*(%27x%27)~%25&next=%2Fhome", []string{"qa user+1@example.test", "horse batt!ery*('x')~%"}, "/login?u=[redacted]&p=[redacted]&next=%2Fhome"},
		{"B16-R1-01 double encodeURIComponent", "/login?u=qa%2520user%252B1%2540example.test&p=horse%2520batt!ery*('x')~%2525&next=%2Fhome", []string{"qa user+1@example.test", "horse batt!ery*('x')~%"}, "/login?u=[redacted]&p=[redacted]&next=%2Fhome"},
		{"B16-R1-01 form value inside an encoded redirect target", "/login?u=qa%2Buser%252B1%2540example.test&p=horse%2Bbatt%2521ery*%2528%2527x%2527%2529%257E%2525&next=%2Fhome", []string{"qa user+1@example.test", "horse batt!ery*('x')~%"}, "/login?u=[redacted]&p=[redacted]&next=%2Fhome"},
		{"B16-R1-01 form path", "/login?p=horse+batt%21ery*%28%27x%27%29%7E%2F%25", []string{"qa user+1@example.test", "horse batt!ery*('x')~/%"}, "/login?p=[redacted]"},
		{"B16-R1-01 form title", "Login", []string{"qa user+1@example.test", "horse batt!ery*('x')~/%"}, "Login"},
		{"B16-R1-01 form console", "submitted p=horse+batt%21ery*%28%27x%27%29%7E%2F%25 ok", []string{"qa user+1@example.test", "horse batt!ery*('x')~/%"}, "submitted p=[redacted] ok"},
		{"B16-R1-01 UTF-8 percent escapes", "/x?p=p%C3%A4ssw%C3%B6rd+%C5%BE%211&q=p%C3%A4ssw%C3%B6rd%20%C5%BE!1", []string{"pässwörd ž!1"}, "/x?p=[redacted]&q=[redacted]"},
		{"B16-R1-01 regexp dot literal", "axb a.b", []string{"a.b"}, "axb [redacted]"},
		{"B16-R1-01 regexp group literal", "x(y)z+ x(y)z", []string{"x(y)z+"}, "[redacted] x(y)z"},
		{"B16-R1-01 unrelated escapes", "/search?q=%2fhome+page&lang=de%2Dat", []string{"qa user+1@example.test", "horse batt!ery*('x')~/%"}, "/search?q=%2fhome+page&lang=de%2Dat"},
		{"B16-R2-01 JSON string escape", "log {\"u\":\"qa \\\"lead\\\"\\\\ops@example.test\",\"p\":\"say \\\"hi\\\"\\\\now ünï!*\"} end", []string{"qa \"lead\"\\ops@example.test", "say \"hi\"\\now ünï!*"}, "log {\"u\":\"[redacted]\",\"p\":\"[redacted]\"} end"},
		{"B16-R2-01 JSON string escape of every character", "log {\"u\":\"\\u0071\\u0061\\u0020\\u0022\\u006c\\u0065\\u0061\\u0064\\u0022\\u005c\\u006f\\u0070\\u0073\\u0040\\u0065\\u0078\\u0061\\u006d\\u0070\\u006c\\u0065\\u002e\\u0074\\u0065\\u0073\\u0074\",\"p\":\"\\u0073\\u0061\\u0079\\u0020\\u0022\\u0068\\u0069\\u0022\\u005c\\u006e\\u006f\\u0077\\u0020\\u00fc\\u006e\\u00ef\\u0021\\u002a\"} end", []string{"qa \"lead\"\\ops@example.test", "say \"hi\"\\now ünï!*"}, "log {\"u\":\"[redacted]\",\"p\":\"[redacted]\"} end"},
		{"B16-R2-01 JSON string escape inside a percent-encoded query", "log {\"u\":\"qa%20%5C%22lead%5C%22%5C%5Cops%40example.test\",\"p\":\"say%20%5C%22hi%5C%22%5C%5Cnow%20%C3%BCn%C3%AF!*\"} end", []string{"qa \"lead\"\\ops@example.test", "say \"hi\"\\now ünï!*"}, "log {\"u\":\"[redacted]\",\"p\":\"[redacted]\"} end"},
		{"B16-R2-01 percent encoding inside a JSON string", "log {\"u\":\"qa%20%22lead%22%5Cops%40example.test\",\"p\":\"say%20%22hi%22%5Cnow%20%C3%BCn%C3%AF!*\"} end", []string{"qa \"lead\"\\ops@example.test", "say \"hi\"\\now ünï!*"}, "log {\"u\":\"[redacted]\",\"p\":\"[redacted]\"} end"},
		{"B16-R2-01 triple encodeURIComponent", "log {\"u\":\"qa%252520%252522lead%252522%25255Cops%252540example.test\",\"p\":\"say%252520%252522hi%252522%25255Cnow%252520%2525C3%2525BCn%2525C3%2525AF!*\"} end", []string{"qa \"lead\"\\ops@example.test", "say \"hi\"\\now ünï!*"}, "log {\"u\":\"[redacted]\",\"p\":\"[redacted]\"} end"},
		{"B16-R2-01 console JSON", "console {\"body\":{\"username\":\"qa \\\"lead\\\"\\\\ops@example.test\",\"password\":\"say \\\"hi\\\"\\\\now ünï!*\"}}", []string{"qa \"lead\"\\ops@example.test", "say \"hi\"\\now ünï!*"}, "console {\"body\":{\"username\":\"[redacted]\",\"password\":\"[redacted]\"}}"},
		{"B16-R2-01 surrogate pair escapes", "x emoji \\ud83d\\ude00 pass y", []string{"emoji 😀 pass"}, "x [redacted] y"},
		{"B16-R2-01 escape-like value raw", "[p%41ss\\\"w%zz]", []string{"p%41ss\\\"w%zz"}, "[[redacted]]"},
		{"B16-R2-01 escape-like value encodeURIComponent", "[p%2541ss%5C%22w%25zz]", []string{"p%41ss\\\"w%zz"}, "[[redacted]]"},
		{"B16-R2-01 escape-like value double encodeURIComponent", "[p%252541ss%255C%2522w%2525zz]", []string{"p%41ss\\\"w%zz"}, "[[redacted]]"},
		{"B16-R2-01 escape-like value JSON escape", "[p%41ss\\\\\\\"w%zz]", []string{"p%41ss\\\"w%zz"}, "[[redacted]]"},
		{"B16-R2-01 escape-like value URL path", "[p%41ss%22w%zz]", []string{"p%41ss\"w%zz"}, "[[redacted]]"},
		{"B16-R2-01 escape-like value URL query", "[p%41ss%22w%zz]", []string{"p%41ss\"w%zz"}, "[[redacted]]"},
		{"B16-R2-01 unrelated escapes", "{\"a\":\"x\\\"y\\\\z\\u0041\"} 50%+ %zz %4 \\q a+b", []string{"qa \"lead\"\\ops@example.test", "say \"hi\"\\now ünï!*"}, "{\"a\":\"x\\\"y\\\\z\\u0041\"} 50%+ %zz %4 \\q a+b"},
		{"B16-R3-01 URL path backslash", "/r/Pass/word%201!/x", []string{"Pass\\word 1!"}, "/r/[redacted]/x"},
		{"B16-R3-01 decoded path", "/r/Pass/word 1!/x", []string{"Pass\\word 1!"}, "/r/[redacted]/x"},
		{"B16-R3-01 slash for backslash", "a/b", []string{"a\\b"}, "[redacted]"},
		{"B16-R3-01 backslash for slash", "a\\b", []string{"a/b"}, "[redacted]"},
		{"N16b-14 trimmed query", "?p=%20padded%20password", []string{" padded password "}, "?p=[redacted]"},
		{"N16b-14 trimmed path", "/r/%20padded%20password", []string{" padded password "}, "/r/[redacted]"},
		{"N16b-15 trailing backslash", "{\"p\":\"fixture%20pass\\\"}", []string{"fixture pass\\"}, "{\"p\":\"[redacted]\\\"}"},
		{"N16b-10 control escape", "C:\\new%20pass!", []string{"new pass!"}, "C:[redacted]"},
		{"N16b-10 unicode escape", "C:\\u00e9%20pass!", []string{"u00e9 pass!"}, "C:[redacted]"},
		{"B16-R4-01 short n", "C:\\n%61b", []string{"nab"}, "C:[redacted]"},
		{"B16-R4-01 short t", "C:\\t%40x", []string{"t@x"}, "C:[redacted]"},
		{"B16-R4-01 short r", "C:\\r%C3%B1%2F", []string{"rñ/"}, "C:[redacted]"},
		{"B16-R4-01 test", "C:\\test", []string{"test"}, "C:[redacted]"},
		{"short trimmed skipped", "xaby", []string{" ab "}, "xaby"},
		{"short trimmed raw kept", "x= ab y", []string{" ab "}, "x=[redacted]y"},
		{"short stripped skipped", "xaby", []string{"ab\\"}, "xaby"},
		{"short stripped raw kept", "x ab\\ y", []string{"ab\\"}, "x [redacted] y"},
		{"overlap at different start", "abcdef", []string{"abcd", "cdef"}, "[redacted]"},
		{"overlap apart", "abcd cdef", []string{"abcd", "cdef"}, "[redacted] [redacted]"},
		{"B16-R5-01 real tab", "billing\tomitted", []string{"tom"}, "billing[redacted]itted"},
		{"B16-R5-01 real newline", "Status:\ninactive", []string{"nina"}, "Status:[redacted]ctive"},
		{"B16-R5-01 real backspace", "X\bob Y", []string{"bob"}, "X[redacted] Y"},
		{"B16-R5-01 real form feed", "X\fred Y", []string{"fred"}, "X[redacted] Y"},
		{"B16-R5-01 real carriage return", "X\robot", []string{"rob"}, "X[redacted]ot"},
		{"B16-R5-01 u variant test", "latest", []string{"u0074est"}, "la[redacted]"},
		{"B16-R5-01 u variant 2024", "in 2024", []string{"u0032024"}, "in [redacted]"},
		{"B16-R5-01 C:\\u0074est%21", "C:\\u0074est%21", []string{"u0074est!"}, "C:[redacted]"},
		{"B16-R5-01 C:\\u0031999%20x", "C:\\u0031999%20x", []string{"u0031999 x"}, "C:[redacted]"},
		{"B16-R5-01 C:\\u00e9%20pass!", "C:\\u00e9%20pass!", []string{"u00e9 pass!"}, "C:[redacted]"},
		{"B16-R7-01 gap partial unicode escape", "C:\\ucafe%2Bword", []string{"cafe word"}, "C:\\ucafe%2Bword"},
		{"B16-R7-01 gap stray percent", "x%25ab12%2520pass", []string{"ab12 pass"}, "x%25ab12%2520pass"},
		{"B16-R7-01 raw value still masked after a broken escape", "C:\\ucafe word", []string{"cafe word"}, "C:\\u[redacted]"},
		{"invalid UTF-8 value", "a\xffb", []string{"a\uFFFDb"}, "[redacted]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RedactText(tc.text, tc.values)
			if err != nil {
				t.Fatalf("RedactText: %v", err)
			}
			if got != tc.want {
				t.Fatalf("redacted %q = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}

func TestRedactTextUsesTheJavaScriptWhitespaceClassInTheCookiePattern(t *testing.T) {
	for _, space := range []string{"\t", "\n", "\v", "\f", "\r", " ", "\u00a0", "\u1680", "\u2000", "\u200a", "\u2028", "\u2029", "\u202f", "\u205f", "\u3000", "\ufeff"} {
		got, err := RedactText("__Host-meltora_preview=abc"+space+"tail", nil)
		if err != nil {
			t.Fatal(err)
		}
		if want := "[redacted]" + space + "tail"; got != want {
			t.Fatalf("cookie before %U = %q, want %q", []rune(space)[0], got, want)
		}
	}
	got, err := RedactText("__Host-meltora_preview=abc\u0085tail", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != "[redacted]" {
		t.Fatalf("cookie before U+0085 = %q", got)
	}
}

func TestRedactTextMasksOnlyRealOccurrencesOfShortUsernamesInInterfaceText(t *testing.T) {
	page := strings.Repeat(strings.Join([]string{
		"Latest deployments",
		"Request a review from the team",
		"Contest the result or restore the backup",
		"Interest is shown on the billing page",
		"Run the test suite again",
		"Billable hours will fill the form",
		"Filled in by Alfred and Freddie",
		"Credentials are stored and shredded later",
		"Preferred region: Frankfurt",
		"Retest after the illness report",
	}, "\n"), 40)
	for _, value := range []string{"test", "fred", "bill"} {
		redacted, err := RedactText(page, []string{value})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := strings.Count(redacted, Replacement), strings.Count(page, value); got != want {
			t.Fatalf("%s: %d redactions, %d occurrences", value, got, want)
		}
		if strings.ReplaceAll(redacted, Replacement, value) != page {
			t.Fatalf("%s: redaction changed other text", value)
		}
	}
}

func TestRedactValueRefusesUnsupportedTypes(t *testing.T) {
	secret := "hunter22"
	pointer := &secret
	cases := []struct {
		name  string
		value any
	}{
		{name: "string slice", value: []string{secret}},
		{name: "string map", value: map[string]string{"x": secret}},
		{name: "struct", value: struct{ S string }{S: secret}},
		{name: "string pointer", value: pointer},
		{name: "int keyed map", value: map[int]any{1: secret}},
		{name: "int", value: int(5)},
		{name: "byte slice", value: []byte(secret)},
		{name: "nested string slice", value: map[string]any{"a": []string{secret}}},
		{name: "nested string map", value: []any{map[string]string{"x": secret}}},
		{name: "nested struct", value: map[string]any{"c": struct{ S string }{S: secret}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RedactValue(tc.value, []string{secret})
			if !errors.Is(err, ErrUnsupportedValue) {
				t.Fatalf("error = %v, value = %#v", err, got)
			}
			if got != nil {
				t.Fatalf("value returned with error: %#v", got)
			}
		})
	}
}

func TestRedactValuePassesThroughAllowedScalars(t *testing.T) {
	cases := []any{nil, true, false, float64(1.5), json.Number("42")}
	for _, value := range cases {
		got, err := RedactValue(value, []string{"hunter22"})
		if err != nil {
			t.Fatalf("value %#v: %v", value, err)
		}
		if !reflect.DeepEqual(got, value) {
			t.Fatalf("value %#v changed to %#v", value, got)
		}
	}
	nested := map[string]any{"a": []any{nil, true, float64(2), json.Number("3"), "hunter22"}}
	got, err := RedactValue(nested, []string{"hunter22"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"a": []any{nil, true, float64(2), json.Number("3"), "[redacted]"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("value = %#v", got)
	}
}

func TestRedactValue(t *testing.T) {
	token := "meltora-preview-browser-v1.eyJleHAiOjF9.c2lnbmF0dXJl"
	got, err := RedactValue(map[string]any{
		"title":     token,
		"entries":   []any{map[string]any{"text": "x " + token, "status": float64(500)}},
		"truncated": false,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"title":     "[redacted]",
		"entries":   []any{map[string]any{"text": "x [redacted]", "status": float64(500)}},
		"truncated": false,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("value = %#v", got)
	}

	username := "fixture-user@example.test"
	password := "fixture password/1&x"
	got, err = RedactValue(map[string]any{
		"page":    map[string]any{"title": "Hello " + username, "path": "/"},
		"entries": []any{map[string]any{"host": password, "status": float64(1)}},
	}, []string{username, password})
	if err != nil {
		t.Fatal(err)
	}
	want = map[string]any{
		"page":    map[string]any{"title": "Hello [redacted]", "path": "/"},
		"entries": []any{map[string]any{"host": "[redacted]", "status": float64(1)}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("value = %#v", got)
	}

	formPassword := "horse batt!ery*('x')~/%"
	got, err = RedactValue(map[string]any{
		"page":    map[string]any{"path": "/login?p=horse+batt%21ery*%28%27x%27%29%7E%2F%25", "title": "Login"},
		"console": []any{map[string]any{"text": "submitted p=horse+batt%21ery*%28%27x%27%29%7E%2F%25 ok"}},
	}, []string{"qa user+1@example.test", formPassword})
	if err != nil {
		t.Fatal(err)
	}
	want = map[string]any{
		"page":    map[string]any{"path": "/login?p=[redacted]", "title": "Login"},
		"console": []any{map[string]any{"text": "submitted p=[redacted] ok"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("value = %#v", got)
	}
}

func TestRedactTextRefusesTextOverTheBoundBeforeDoingAnyWork(t *testing.T) {
	got, err := RedactText(strings.Repeat("x", MaxTextCharacters), []string{"x"})
	if err != nil || got != "[redacted]" {
		t.Fatalf("at the bound: %q, %v", got[:min(len(got), 20)], err)
	}
	if _, err := RedactText(strings.Repeat("x", MaxTextCharacters+1), []string{"x"}); !errors.Is(err, ErrTextLimit) {
		t.Fatalf("over the bound: %v", err)
	}
	if _, err := RedactValue(map[string]any{"a": strings.Repeat("x", MaxTextCharacters), "b": []any{"y"}}, nil); !errors.Is(err, ErrTextLimit) {
		t.Fatalf("value over the bound: %v", err)
	}
	under := strings.Repeat("x", MaxTextCharacters-1)
	value, err := RedactValue(map[string]any{"a": under}, nil)
	if err != nil || !reflect.DeepEqual(value, map[string]any{"a": under}) {
		t.Fatalf("value under the bound: %v", err)
	}
}

func TestRedactTextCountsTheBoundInUTF16CodeUnits(t *testing.T) {
	pairs := strings.Repeat("😀", MaxTextCharacters/2)
	if _, err := RedactText(pairs, nil); err != nil {
		t.Fatalf("at the bound: %v", err)
	}
	if _, err := RedactText(pairs+"x", nil); !errors.Is(err, ErrTextLimit) {
		t.Fatalf("over the bound: %v", err)
	}
	if _, err := RedactText(strings.Repeat("€", MaxTextCharacters), nil); err != nil {
		t.Fatalf("three-byte characters at the bound: %v", err)
	}
}
