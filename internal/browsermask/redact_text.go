package browsermask

import (
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"
)

const (
	Replacement       = "[redacted]"
	MaxTextCharacters = 524_288
)

var (
	ErrTextLimit         = errors.New("browsermask: text exceeds the masking limit")
	ErrMaskerUnavailable = errors.New("browsermask: masker is unavailable")
	ErrUnsupportedValue  = errors.New("browsermask: value type cannot be masked")
)

var secretPattern = regexp.MustCompile(`meltora-preview-browser-v1\.[A-Za-z0-9_.-]*|__Host-meltora_preview(?:_browser)?(?:=[^;\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]*)?`)

func utf16Length(text string) int {
	length := 0
	for _, character := range text {
		if character >= 0x10000 {
			length += 2
		} else {
			length++
		}
	}
	return length
}

type budget struct {
	remaining int
}

func (current *budget) take(text string) error {
	if len(text) > 3*current.remaining {
		return ErrTextLimit
	}
	length := utf16Length(text)
	if length > current.remaining {
		return ErrTextLimit
	}
	current.remaining -= length
	return nil
}

func redactWith(text string, values *valueRedactor, current *budget) (string, error) {
	if err := current.take(text); err != nil {
		return "", err
	}
	withoutValues := text
	if values != nil {
		withoutValues = values.redact(text)
	}
	return secretPattern.ReplaceAllLiteralString(withoutValues, Replacement), nil
}

func RedactText(text string, values []string) (string, error) {
	return redactWith(text, newValueRedactor(valuePatterns(values), Replacement), &budget{remaining: MaxTextCharacters})
}

func redactValueWith(value any, values *valueRedactor, current *budget) (any, error) {
	switch typed := value.(type) {
	case string:
		return redactWith(typed, values, current)
	case []any:
		redacted := make([]any, len(typed))
		for index, entry := range typed {
			next, err := redactValueWith(entry, values, current)
			if err != nil {
				return nil, err
			}
			redacted[index] = next
		}
		return redacted, nil
	case map[string]any:
		redacted := make(map[string]any, len(typed))
		for _, key := range slices.Sorted(maps.Keys(typed)) {
			next, err := redactValueWith(typed[key], values, current)
			if err != nil {
				return nil, err
			}
			redacted[key] = next
		}
		return redacted, nil
	case nil, bool, float64, json.Number:
		return value, nil
	}
	return nil, ErrUnsupportedValue
}

func RedactValue(value any, values []string) (any, error) {
	return redactValueWith(value, newValueRedactor(valuePatterns(values), Replacement), &budget{remaining: MaxTextCharacters})
}
