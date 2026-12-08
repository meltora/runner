package browsermask

import (
	"fmt"
	"strings"
	"testing"
)

const prefixToken = "tok_prefix_QWERTYUIOPASDFGHJKLZXCVBNM"

func prefixPercent(value string) string {
	var builder strings.Builder
	for _, b := range []byte(value) {
		fmt.Fprintf(&builder, "%%%02X", b)
	}
	return builder.String()
}

func prefixResult(t *testing.T) *Result {
	t.Helper()
	masker, err := NewMasker(prefixToken)
	if err != nil {
		t.Fatal(err)
	}
	return masker.Result()
}

func TestPrefixSectionDropsAnUnfinishedValueAtTheEnd(t *testing.T) {
	cases := []struct {
		name string
		text string
		want string
	}{
		{"plain text stays whole", "plain text, nothing secret.", "plain text, nothing secret."},
		{"a letter that starts the value is held back", "plain text, nothing secret", "plain text, nothing secre"},
		{"finished value", "a " + prefixToken + " b", "a [redacted] b"},
		{"raw prefix", "a " + prefixToken[:9], "a "},
		{"value then raw prefix", prefixToken + prefixToken + prefixToken[:20], "[redacted]"},
		{"percent prefix", "a " + prefixPercent(prefixToken)[:31], "a "},
		{"percent prefix inside an escape", "a " + prefixPercent(prefixToken)[:32], "a "},
		{"double percent prefix", "a " + prefixPercent(prefixPercent(prefixToken))[:47], "a "},
		{"json escape prefix", "a " + strings.ReplaceAll(prefixPercent(prefixToken[:12]), "%", `\u00`)[:40], "a "},
		{"stray escape near the end", "a b%2", "a b"},
		{"access token literal", "t=meltora-preview-browser-v1.abc", "t=[redacted]"},
	}
	for _, tc := range cases {
		got, ok := prefixResult(t).PrefixSection(tc.text)
		if !ok || got != tc.want {
			t.Errorf("%s: PrefixSection = %q, %v; want %q", tc.name, got, ok, tc.want)
		}
	}
}

func TestPrefixSectionNeverEndsWithAPartialRune(t *testing.T) {
	got, ok := prefixResult(t).PrefixSection("é" + prefixToken[:5])
	if !ok || got != "é" {
		t.Fatalf("PrefixSection = %q, %v", got, ok)
	}
}

func TestPrefixSectionFailsClosed(t *testing.T) {
	var missing *Result
	if got, ok := missing.PrefixSection("x"); ok || got != "" {
		t.Fatalf("nil result gave %q, %v", got, ok)
	}
	result := prefixResult(t)
	if _, ok := result.PrefixSection(strings.Repeat("x", MaxTextCharacters+1)); ok {
		t.Fatal("text over the budget was reported")
	}
}

func TestPrefixSectionWithoutValuesMasksOnlyTheAccessToken(t *testing.T) {
	masker, err := NewMasker()
	if err != nil {
		t.Fatal(err)
	}
	got, ok := masker.Result().PrefixSection("x meltora-preview-browser-v1.abc")
	if !ok || got != "x [redacted]" {
		t.Fatalf("PrefixSection = %q, %v", got, ok)
	}
}
