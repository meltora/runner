package browsermask

import (
	"sort"
	"unicode/utf8"
)

const maxEscapeLookahead = 11

func (result *Result) PrefixSection(text string) (string, bool) {
	if result == nil || result.masker == nil {
		return "", false
	}
	if err := result.budget.take(text); err != nil {
		return "", false
	}
	values := result.masker.values
	return maskedBefore(text, values, values.unfinishedStart(text)), true
}

func maskedBefore(text string, values *valueRedactor, end int) string {
	masked := secretsRedactedMapped(values.redactMapped(text))
	cut := sort.Search(len(masked.origins), func(index int) bool { return masked.origins[index] >= end })
	for cut > 0 && cut < len(masked.bytes) && !utf8.RuneStart(masked.bytes[cut]) {
		cut--
	}
	return string(masked.bytes[:cut])
}

func pendingEscape(certain []byte) int {
	for index := max(0, len(certain)-maxEscapeLookahead); index < len(certain); index++ {
		if certain[index] == '%' || certain[index] == '\\' {
			return index
		}
	}
	return -1
}

func (redactor *valueRedactor) unfinishedStart(text string) int {
	if redactor == nil {
		return len(text)
	}
	level := sourceMappedUTF8(text)
	unfinished := len(text)
	knownBefore := len(text)
	for pass := 0; ; pass++ {
		certain := sort.Search(len(level.starts), func(index int) bool { return int(level.starts[index]) >= knownBefore })
		if start := redactor.matcher.unfinishedFrom(level.bytes[:certain]); start < len(level.bytes) {
			unfinished = min(unfinished, int(level.starts[start]))
		}
		if pass == maxDecodePasses {
			return unfinished
		}
		if pending := pendingEscape(level.bytes[:certain]); pending >= 0 {
			knownBefore = min(knownBefore, int(level.starts[pending]))
		}
		level = decodeEscapes(level, allEscapes)
	}
}
