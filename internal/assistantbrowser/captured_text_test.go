package assistantbrowser

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/example/app-runner/internal/browsermask"
)

func testResult(t *testing.T, values ...string) *browsermask.Result {
	t.Helper()
	masker, err := browsermask.NewMasker(values...)
	if err != nil {
		t.Fatal(err)
	}
	return masker.Result()
}

func TestCapturedTextIsMaskedBeforeItIsTruncated(t *testing.T) {
	raw := strings.Repeat("a", 1020) + testToken + " tail"
	text, truncated, ok := captureText(raw, 1024).report(testResult(t, testToken), 1024)
	if !ok || !truncated || len(text) != 1024 || strings.Contains(text, "tok_") {
		t.Fatalf("ok %v truncated %v len %d text %q", ok, truncated, len(text), text[1000:])
	}
	if !strings.HasPrefix(text[1020:], "[red") {
		t.Fatalf("tail %q", text[1020:])
	}
}

func TestCapturedTextKeepsTokensFarPastTheLimitMasked(t *testing.T) {
	raw := strings.Repeat("b", 2000) + testToken
	captured := captureText(raw, 1024)
	if captured.cut || captured.text != raw {
		t.Fatalf("capture cut %v", captured.cut)
	}
	text, truncated, ok := captured.report(testResult(t, testToken), 4096)
	if !ok || truncated || text != strings.Repeat("b", 2000)+"[redacted]" {
		t.Fatalf("ok %v truncated %v text %q", ok, truncated, text[1990:])
	}
}

func TestCapturedTextNeverReportsAValueCutAtTheCaptureBound(t *testing.T) {
	long := "tok_sentinel_" + strings.Repeat("Z", 3987)
	raw := strings.Repeat(long+" ", 10)
	captured := captureText(raw, 1024)
	if !captured.cut || len(captured.text) != 1024+captureMargin {
		t.Fatalf("capture cut %v len %d", captured.cut, len(captured.text))
	}
	text, truncated, ok := captured.report(testResult(t, long), 1024)
	if !ok || !truncated || strings.Contains(text, "tok_") || strings.Contains(text, "ZZ") {
		t.Fatalf("ok %v truncated %v text %q", ok, truncated, text)
	}
}

func TestCapturedTextCutsOnARuneBoundary(t *testing.T) {
	raw := strings.Repeat("é", 600)
	text, truncated, ok := captureText(raw, 1023).report(testResult(t, testToken), 1023)
	if !ok || !truncated || !utf8.ValidString(text) || len(text) != 1022 {
		t.Fatalf("ok %v truncated %v len %d", ok, truncated, len(text))
	}
}

func TestCapturedTextFailsClosedWithoutAMasker(t *testing.T) {
	var result *browsermask.Result
	text, truncated, ok := captureText(testToken, 1024).report(result, 1024)
	if ok || !truncated || text != "" {
		t.Fatalf("ok %v truncated %v text %q", ok, truncated, text)
	}
}

func TestCapturedTextFailsClosedWhenTheBudgetIsSpent(t *testing.T) {
	result := testResult(t, testToken)
	if _, ok := result.Section(strings.Repeat("x", browsermask.MaxTextCharacters-10)); !ok {
		t.Fatal("budget fill failed")
	}
	text, truncated, ok := captureText(strings.Repeat("y", 100), 1024).report(result, 1024)
	if ok || !truncated || text != "" {
		t.Fatalf("ok %v truncated %v text %q", ok, truncated, text)
	}
}

func TestReportedPathsAreSafeForTheProtocol(t *testing.T) {
	cases := map[string]string{
		"":                  "/",
		"relative":          "/",
		"//double/slash":    "/double/slash",
		`/back\slash`:       "/back%5Cslash",
		"/hash#frag":        "/hash%23frag",
		"/ctl\x01x\x7f":     "/ctl%01x%7F",
		"/ok?q=1":           "/ok?q=1",
		"/[redacted]?t=abc": "/[redacted]?t=abc",
	}
	for raw, want := range cases {
		if got := protocolPath(raw); got != want {
			t.Errorf("protocolPath(%q) = %q, want %q", raw, got, want)
		}
	}
	long := protocolPath("/" + strings.Repeat(`\`, 1000))
	if len(long) > 2048 || !strings.HasPrefix(long, "/%5C") {
		t.Fatalf("long path len %d", len(long))
	}
}
