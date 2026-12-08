package browsermask

import (
	"strings"
	"unicode/utf8"
)

const minDerivedValueCodePoints = 3

func trimmedByURLParser(character rune) bool {
	return character <= ' '
}

func withoutTrailingBackslash(value string) string {
	return strings.TrimSuffix(value, "\\")
}

func strayControlEscape(first byte) (byte, bool) {
	switch first {
	case 'b':
		return '\b', true
	case 'f':
		return '\f', true
	case 'n':
		return '\n', true
	case 'r':
		return '\r', true
	case 't':
		return '\t', true
	}
	return 0, false
}

func withStrayEscapeDecoded(value string) string {
	if strings.HasPrefix(value, "u") {
		if unit := hexAt([]byte(value), 1, 4); unit >= 0 {
			return string(utf8.AppendRune(nil, unit)) + value[5:]
		}
	}
	if value == "" {
		return value
	}
	if control, ok := strayControlEscape(value[0]); ok {
		return string(control) + value[1:]
	}
	return value
}

func longEnough(value string) bool {
	return utf8.RuneCountInString(value) >= minDerivedValueCodePoints
}

func valueVariants(value string) []string {
	trimmedStart := strings.TrimLeftFunc(value, trimmedByURLParser)
	trimmedEnd := strings.TrimRightFunc(value, trimmedByURLParser)
	trimmed := strings.TrimRightFunc(trimmedStart, trimmedByURLParser)
	bases := []string{value, trimmedStart, trimmedEnd, trimmed}
	stripped := make([]string, len(bases))
	for index, base := range bases {
		stripped[index] = withoutTrailingBackslash(base)
	}
	derived := append(append([]string{}, bases...), stripped...)
	for _, candidate := range append(append([]string{}, bases...), stripped...) {
		derived = append(derived, withStrayEscapeDecoded(candidate))
	}
	variants := []string{value}
	seen := map[string]bool{value: true}
	for _, candidate := range derived {
		if seen[candidate] || !longEnough(candidate) {
			continue
		}
		seen[candidate] = true
		variants = append(variants, candidate)
	}
	return variants
}
