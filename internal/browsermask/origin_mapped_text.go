package browsermask

type originMappedText struct {
	bytes   []byte
	origins []int
}

func newOriginMappedText(capacity int) originMappedText {
	return originMappedText{bytes: make([]byte, 0, capacity), origins: make([]int, 0, capacity)}
}

func (mapped *originMappedText) keep(source originMappedText, from, to int) {
	mapped.bytes = append(mapped.bytes, source.bytes[from:to]...)
	mapped.origins = append(mapped.origins, source.origins[from:to]...)
}

func (mapped *originMappedText) replace(origin int) {
	for range len(Replacement) {
		mapped.origins = append(mapped.origins, origin)
	}
	mapped.bytes = append(mapped.bytes, Replacement...)
}

func identityMapped(text string) originMappedText {
	mapped := newOriginMappedText(len(text))
	mapped.bytes = append(mapped.bytes, text...)
	for index := range len(text) {
		mapped.origins = append(mapped.origins, index)
	}
	return mapped
}

func (redactor *valueRedactor) redactMapped(text string) originMappedText {
	source := identityMapped(text)
	if redactor == nil {
		return source
	}
	coverage := redactor.coveredSpans(text)
	if coverage == nil {
		return source
	}
	output := newOriginMappedText(len(text))
	walkCovered(len(text), coverage,
		func(from, to int) { output.keep(source, from, to) },
		output.replace)
	return output
}

func secretsRedactedMapped(source originMappedText) originMappedText {
	matches := secretPattern.FindAllIndex(source.bytes, -1)
	if matches == nil {
		return source
	}
	output := newOriginMappedText(len(source.bytes))
	last := 0
	for _, match := range matches {
		output.keep(source, last, match[0])
		output.replace(source.origins[match[0]])
		last = match[1]
	}
	output.keep(source, last, len(source.bytes))
	return output
}
