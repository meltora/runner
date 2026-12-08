package browsermask

import (
	"reflect"
	"testing"
)

var bothEscapes = escapeKinds{percent: true, json: true}

func decodedText(text string, kinds escapeKinds) string {
	return string(decodeEscapes(sourceMappedUTF8(text), kinds).bytes)
}

func TestDecodeEscapes(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		kinds escapeKinds
		want  string
	}{
		{"percent escapes in either hex case, one level per pass", "a%41%2f%2F%252B", bothEscapes, "aA//%2B"},
		{"UTF-8 percent escapes", "%C3%BC%e2%82%ac", bothEscapes, "ü€"},
		{"incomplete or invalid percent escapes", "100% %4 %zz %g1 %", bothEscapes, "100% %4 %zz %g1 %"},
		{"JSON short escapes", "\\\"q\\\" \\\\ \\/ \\b\\f\\n\\r\\t", bothEscapes, "\"q\" \\ / \b\f\n\r\t"},
		{"JSON unicode escapes", "\\u0041\\u00fc\\u20AC", bothEscapes, "Aü€"},
		{"JSON surrogate pair", "\\ud83d\\ude00", bothEscapes, "😀"},
		{"lone high surrogate escape", "\\ud83d!", bothEscapes, "�!"},
		{"lone low surrogate escape", "\\ude00", bothEscapes, "�"},
		{"high surrogate before another escape", "\\ud83d\\u0041", bothEscapes, "�A"},
		{"unknown or truncated JSON escape", "\\q \\u12 \\uZZZZ \\", bothEscapes, "\\q \\u12 \\uZZZZ \\"},
		{"percent only", "%41\\\"", escapeKinds{percent: true}, "A\\\""},
		{"JSON only", "%41\\\"", escapeKinds{json: true}, "%41\""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := decodedText(tc.text, tc.kinds); got != tc.want {
				t.Fatalf("decoded %q = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}

func TestDecodeEscapesMapsEveryDecodedByteToItsSourceSpan(t *testing.T) {
	got := mappedSpans(decodeEscapes(sourceMappedUTF8("x%C3%BCy"), bothEscapes))
	want := [][2]int32{{0, 1}, {1, 4}, {4, 7}, {7, 8}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("spans = %v, want %v", got, want)
	}
	got = mappedSpans(decodeEscapes(sourceMappedUTF8("\\ud83d\\ude00z"), bothEscapes))
	want = [][2]int32{{0, 12}, {0, 12}, {0, 12}, {0, 12}, {12, 13}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("spans = %v, want %v", got, want)
	}
}
