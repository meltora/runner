package browsermask

import "strings"

const maxDecodePasses = 3

var allEscapes = escapeKinds{percent: true, json: true}

var valueEscapeVariants = []escapeKinds{
	{percent: true},
	{json: true},
	allEscapes,
}

var browserEquivalentBytes = func() *[alphabet]byte {
	var fold [alphabet]byte
	for index := range fold {
		fold[index] = byte(index)
	}
	fold['+'] = ' '
	fold['\\'] = '/'
	return &fold
}()

type valueRedactor struct {
	matcher     *literalMatcher
	replacement string
}

func foldedForm(form []byte) string {
	folded := make([]byte, len(form))
	for index, value := range form {
		folded[index] = browserEquivalentBytes[value]
	}
	return string(folded)
}

func addValueForms(forms map[string]struct{}, value string) {
	for _, variant := range valueVariants(value) {
		raw := sourceMappedUTF8(variant)
		forms[foldedForm(raw.bytes)] = struct{}{}
		for _, kinds := range valueEscapeVariants {
			forms[foldedForm(decodeEscapes(raw, kinds).bytes)] = struct{}{}
		}
	}
}

func valuePatterns(values []string) map[string]struct{} {
	forms := map[string]struct{}{}
	for _, value := range values {
		if value != "" {
			addValueForms(forms, value)
		}
	}
	return forms
}

func newValueRedactor(patterns map[string]struct{}, replacement string) *valueRedactor {
	encoded := make([][]byte, 0, len(patterns))
	for pattern := range patterns {
		encoded = append(encoded, []byte(pattern))
	}
	matcher := newLiteralMatcher(encoded, browserEquivalentBytes)
	if matcher == nil {
		return nil
	}
	return &valueRedactor{matcher: matcher, replacement: replacement}
}

func (redactor *valueRedactor) markMatches(level mappedBytes, coverage []int32) bool {
	found := false
	redactor.matcher.scan(level.bytes, func(lastIndex, length int) {
		coverage[level.starts[lastIndex-length+1]]++
		coverage[level.ends[lastIndex]]--
		found = true
	})
	return found
}

func (redactor *valueRedactor) coveredSpans(text string) []int32 {
	coverage := make([]int32, len(text)+1)
	level := sourceMappedUTF8(text)
	found := redactor.markMatches(level, coverage)
	for range maxDecodePasses {
		next := decodeEscapes(level, allEscapes)
		if len(next.bytes) == len(level.bytes) {
			break
		}
		level = next
		found = redactor.markMatches(level, coverage) || found
	}
	if !found {
		return nil
	}
	return coverage
}

func walkCovered(length int, coverage []int32, keep func(from, to int), replace func(at int)) {
	depth := int32(0)
	copyFrom := 0
	for index := range length {
		before := depth
		depth += coverage[index]
		if before == 0 && depth > 0 {
			keep(copyFrom, index)
			replace(index)
		}
		if before > 0 && depth == 0 {
			copyFrom = index
		}
	}
	if depth == 0 {
		keep(copyFrom, length)
	}
}

func replaceCovered(text string, coverage []int32, replacement string) string {
	var output strings.Builder
	output.Grow(len(text))
	walkCovered(len(text), coverage,
		func(from, to int) { output.WriteString(text[from:to]) },
		func(int) { output.WriteString(replacement) })
	return output.String()
}

func (redactor *valueRedactor) redact(text string) string {
	coverage := redactor.coveredSpans(text)
	if coverage == nil {
		return text
	}
	return replaceCovered(text, coverage, redactor.replacement)
}
