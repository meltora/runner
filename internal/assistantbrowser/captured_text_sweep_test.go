package assistantbrowser

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/browsermask"
)

type tokenForm struct {
	name   string
	encode func(string) string
}

func percentEncoded(value, format string) string {
	var builder strings.Builder
	for _, b := range []byte(value) {
		fmt.Fprintf(&builder, format, b)
	}
	return builder.String()
}

func percentUpper(value string) string { return percentEncoded(value, "%%%02X") }

func percentLower(value string) string { return percentEncoded(value, "%%%02x") }

func jsonUnicodeLower(value string) string { return percentEncoded(value, `\u%04x`) }

func jsonUnicodeUpper(value string) string { return percentEncoded(value, `\u%04X`) }

var sweepTokenForms = []tokenForm{
	{"raw", func(value string) string { return value }},
	{"percent", percentUpper},
	{"percent lower", percentLower},
	{"double percent", func(value string) string { return percentUpper(percentUpper(value)) }},
	{"double percent lower", func(value string) string { return percentLower(percentLower(value)) }},
	{"triple percent", func(value string) string { return percentUpper(percentUpper(percentUpper(value))) }},
	{"json escape", jsonUnicodeLower},
	{"json escape upper", jsonUnicodeUpper},
	{"json escape then percent", func(value string) string {
		return strings.ReplaceAll(jsonUnicodeLower(value), `\`, "%5C")
	}},
	{"percent then json escape", func(value string) string {
		return strings.ReplaceAll(percentUpper(value), "%", jsonUnicodeLower("%"))
	}},
}

type sweepField struct {
	name   string
	limit  int
	report func(*browsermask.Result, capturedText) (string, bool)
}

func reportedWithin(limit int) func(*browsermask.Result, capturedText) (string, bool) {
	return func(result *browsermask.Result, captured capturedText) (string, bool) {
		text, _, ok := captured.report(result, limit)
		return text, ok
	}
}

var sweepFields = []sweepField{
	{"title", v1.AssistantBrowserMaxTitleBytes, reportedWithin(v1.AssistantBrowserMaxTitleBytes)},
	{"console text", v1.AssistantBrowserMaxLogEntryBytes, reportedWithin(v1.AssistantBrowserMaxLogEntryBytes)},
	{"network host", v1.AssistantBrowserMaxHostLength, reportedWithin(v1.AssistantBrowserMaxHostLength)},
	{"snapshot", 4096, reportedWithin(4096)},
	{"page path", v1.AssistantBrowserMaxPathBytes, func(result *browsermask.Result, captured capturedText) (string, bool) {
		return reportPath(result, captured), true
	}},
}

func decodedEscapesOnce(text string) string {
	var builder strings.Builder
	for index := 0; index < len(text); {
		if text[index] == '%' && index+2 < len(text) {
			if value, err := strconv.ParseUint(text[index+1:index+3], 16, 8); err == nil {
				builder.WriteByte(byte(value))
				index += 3
				continue
			}
		}
		if text[index] == '\\' && index+5 < len(text) && text[index+1] == 'u' {
			if value, err := strconv.ParseUint(text[index+2:index+6], 16, 16); err == nil && value < 0x80 {
				builder.WriteByte(byte(value))
				index += 6
				continue
			}
		}
		builder.WriteByte(text[index])
		index++
	}
	return builder.String()
}

func fullyDecoded(text string) string {
	for range 5 {
		next := decodedEscapesOnce(text)
		if next == text {
			break
		}
		text = next
	}
	return text
}

func leakedTokenPrefix(text string) int {
	decoded := fullyDecoded(text)
	longest := 0
	for start := strings.Index(decoded, testToken[:1]); start >= 0; {
		length := 0
		for length < len(testToken) && start+length < len(decoded) && decoded[start+length] == testToken[length] {
			length++
		}
		longest = max(longest, length)
		next := strings.Index(decoded[start+1:], testToken[:1])
		if next < 0 {
			break
		}
		start += next + 1
	}
	return longest
}

func TestNoTokenPrefixLeaksAtTheCaptureBoundary(t *testing.T) {
	masker, err := browsermask.NewMasker(testToken)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range sweepFields {
		t.Run(field.name, func(t *testing.T) {
			t.Parallel()
			for _, form := range sweepTokenForms {
				unit := form.encode(testToken)
				bound := field.limit + captureMargin
				worst, worstShift := 0, 0
				for shift := range len(unit) {
					text := strings.Repeat("x", shift) + strings.Repeat(unit, (bound-shift)/len(unit)+2)
					captured := captureText(text, field.limit)
					if !captured.cut {
						t.Fatalf("%s shift %d was not cut", form.name, shift)
					}
					out, ok := field.report(masker.Result(), captured)
					if !ok {
						t.Fatalf("%s shift %d failed closed", form.name, shift)
					}
					if leaked := leakedTokenPrefix(out); leaked > worst {
						worst, worstShift = leaked, shift
					}
				}
				if worst >= 4 {
					t.Errorf("%s: %d token characters leak at shift %d", form.name, worst, worstShift)
				}
			}
		})
	}
}

func TestCutTextWithoutSecretsKeepsTheWholeLimit(t *testing.T) {
	raw := testToken + strings.Repeat("plain text ", 3000)
	text, truncated, ok := captureText(raw, 1024).report(testResult(t, testToken), 1024)
	if !ok || !truncated || len(text) != 1024 || !strings.HasPrefix(text, "[redacted]plain") {
		t.Fatalf("ok %v truncated %v len %d", ok, truncated, len(text))
	}
}

func TestLeakDetectorFindsEncodedPrefixes(t *testing.T) {
	cases := map[string]int{
		"x[redacted]tok_s":                       5,
		"x" + percentUpper("tok_sen"):            7,
		"x" + percentLower(percentLower("tok_")): 4,
		"x" + jsonUnicodeUpper("tok"):            3,
		"[redacted]":                             1,
		"plain":                                  0,
	}
	for text, want := range cases {
		if got := leakedTokenPrefix(text); got != want {
			t.Errorf("leakedTokenPrefix(%q) = %d, want %d", text, got, want)
		}
	}
}
