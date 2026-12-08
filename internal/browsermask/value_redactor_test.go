package browsermask

import "testing"

func redactWithHash(text string, values []string) string {
	redactor := newValueRedactor(valuePatterns(values), "#")
	if redactor == nil {
		return text
	}
	return redactor.redact(text)
}

func TestValueRedactorHasNothingToRedactWithoutANonEmptyValue(t *testing.T) {
	if newValueRedactor(valuePatterns(nil), "#") != nil {
		t.Fatal("redactor built without values")
	}
	if newValueRedactor(valuePatterns([]string{"", ""}), "#") != nil {
		t.Fatal("redactor built from empty values")
	}
}

func TestValueRedactor(t *testing.T) {
	cases := []struct {
		name   string
		text   string
		values []string
		want   string
	}{
		{"covered runs", "a secret b secretsecret c", []string{"secret"}, "a # b # c"},
		{"whole text", "secret", []string{"secret"}, "#"},
		{"no match", "nothing here", []string{"secret"}, "nothing here"},
		{"three passes", "[a%252520b]", []string{"a b"}, "[#]"},
		{"four passes", "[a%25252520b]", []string{"a b"}, "[a%25252520b]"},
		{"plus and space in text", "a+b a%2Bb a%20b a b", []string{"a b"}, "# # # #"},
		{"plus and space in value", "a b", []string{"a+b"}, "#"},
		{"mid-character match", "x€y", []string{"\u0082¬"}, "x€y"},
		{"percent value", "x€y", []string{"%82%AC"}, "x#y"},
		{"multi-byte value", "xü€y", []string{"ü€"}, "x#y"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactWithHash(tc.text, tc.values); got != tc.want {
				t.Fatalf("redacted %q = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}

func TestValueRedactorDecodesAtMostThreePasses(t *testing.T) {
	if maxDecodePasses != 3 {
		t.Fatalf("decode passes = %d", maxDecodePasses)
	}
}
