package browsermask

import (
	"crypto/sha256"
	"fmt"
	"log/slog"
	"maps"
	"unicode/utf8"
)

const (
	MaxValues     = 64
	MaxValueBytes = 4096
)

type Masker struct {
	digests  map[[sha256.Size]byte]struct{}
	patterns map[string]struct{}
	values   *valueRedactor
}

func NewMasker(values ...string) (*Masker, error) {
	empty := &Masker{digests: map[[sha256.Size]byte]struct{}{}, patterns: map[string]struct{}{}}
	return empty.With(values...)
}

func (masker *Masker) With(values ...string) (*Masker, error) {
	if masker == nil {
		return nil, ErrMaskerUnavailable
	}
	digests := maps.Clone(masker.digests)
	patterns := maps.Clone(masker.patterns)
	added := false
	for _, value := range values {
		if value == "" {
			continue
		}
		if len(value) > MaxValueBytes || !utf8.ValidString(value) {
			return nil, ErrMaskerUnavailable
		}
		digest := sha256.Sum256([]byte(value))
		if _, known := digests[digest]; known {
			continue
		}
		digests[digest] = struct{}{}
		if len(digests) > MaxValues {
			return nil, ErrMaskerUnavailable
		}
		addValueForms(patterns, value)
		added = true
	}
	next := &Masker{digests: digests, patterns: patterns, values: masker.values}
	if added {
		next.values = newValueRedactor(patterns, Replacement)
	}
	return next, nil
}

func (masker *Masker) WithBytes(values ...[]byte) (*Masker, error) {
	if masker == nil {
		return nil, ErrMaskerUnavailable
	}
	text := make([]string, 0, len(values))
	for _, value := range values {
		if len(value) > MaxValueBytes {
			return nil, ErrMaskerUnavailable
		}
		text = append(text, string(value))
	}
	return masker.With(text...)
}

func (masker *Masker) Result() *Result {
	return &Result{masker: masker, budget: budget{remaining: MaxTextCharacters}}
}

func (Masker) Format(state fmt.State, _ rune) {
	_, _ = state.Write([]byte("browsermask.Masker{}"))
}

func (Masker) LogValue() slog.Value {
	return slog.StringValue("browsermask.Masker{}")
}

type Result struct {
	masker *Masker
	budget budget
}

func (result *Result) Text(text string) (string, error) {
	if result == nil || result.masker == nil {
		return "", ErrMaskerUnavailable
	}
	return redactWith(text, result.masker.values, &result.budget)
}

func (result *Result) Section(text string) (string, bool) {
	masked, err := result.Text(text)
	if err != nil {
		return "", false
	}
	return masked, true
}

func (result *Result) Remaining() int {
	if result == nil {
		return 0
	}
	return result.budget.remaining
}

func (Result) Format(state fmt.State, _ rune) {
	_, _ = state.Write([]byte("browsermask.Result{}"))
}

func (Result) LogValue() slog.Value {
	return slog.StringValue("browsermask.Result{}")
}
