package browsermask

import (
	"reflect"
	"testing"
)

func TestValueVariants(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  []string
	}{
		{"only the raw value when nothing can be trimmed or decoded", "plain-value", []string{"plain-value"}},
		{"N16b-14 forms a URL parser trims at either edge", " pad pass\u0001 ", []string{" pad pass\u0001 ", "pad pass\u0001 ", " pad pass", "pad pass"}},
		{"N16b-15 form without a trailing backslash", "pass word\\", []string{"pass word\\", "pass word"}},
		{"B16-R4-01 stray n", "new pass", []string{"new pass", "\new pass"}},
		{"B16-R4-01 stray t", "test", []string{"test", "\test"}},
		{"B16-R4-01 stray b", "bill", []string{"bill", "\bill"}},
		{"B16-R4-01 stray f", "fred", []string{"fred", "\fred"}},
		{"B16-R4-01 stray r", "rñ/", []string{"rñ/", "\rñ/"}},
		{"B16-R4-01 stray u with four hex digits", "u00e9 pass", []string{"u00e9 pass", "é pass"}},
		{"B16-R4-01 stray u without four hex digits", "u00g9 pass", []string{"u00g9 pass"}},
		{"B16-R4-01 nothing derived after a slash", "/path", []string{"/path"}},
		{"B16-R4-01 nothing derived after a quote", "\"quoted", []string{"\"quoted"}},
		{"B16-R4-01 nothing derived after a backslash", "\\\"quoted\\", []string{"\\\"quoted\\", "\\\"quoted"}},
		{"short trimmed forms", " ab ", []string{" ab ", "ab ", " ab"}},
		{"short raw value kept", " a ", []string{" a "}},
		{"short stripped form skipped", "ab\\", []string{"ab\\"}},
		{"three code point control form", "nab", []string{"nab", "\nab"}},
		{"short unicode form skipped", "u0041x", []string{"u0041x"}},
		{"three code point unicode form", "u0041xy", []string{"u0041xy", "Axy"}},
		{"whitespace only", "  ", []string{"  "}},
		{"B16-R5-01 u0074est derives test", "u0074est", []string{"u0074est", "test"}},
		{"B16-R5-01 u0032024 derives 2024", "u0032024", []string{"u0032024", "2024"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := valueVariants(tc.value); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("variants of %q = %q, want %q", tc.value, got, tc.want)
			}
		})
	}
}
