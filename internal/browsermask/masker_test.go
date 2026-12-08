package browsermask

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

const (
	sentinelUsername = "sentinel-user-7c1f@example.test"
	sentinelPassword = "Sentinel pass/9!x"
)

func TestMaskerMasksEveryValueAndTheAccessToken(t *testing.T) {
	masker, err := NewMasker(sentinelUsername, sentinelPassword)
	if err != nil {
		t.Fatal(err)
	}
	result := masker.Result()
	got, err := result.Text("u=sentinel-user-7c1f%40example.test p=Sentinel+pass%2F9%21x t=meltora-preview-browser-v1.abc")
	if err != nil {
		t.Fatal(err)
	}
	if got != "u=[redacted] p=[redacted] t=[redacted]" {
		t.Fatalf("masked = %q", got)
	}
}

func TestMaskerWithoutValuesStillMasksTheAccessToken(t *testing.T) {
	masker, err := NewMasker()
	if err != nil {
		t.Fatal(err)
	}
	got, ok := masker.Result().Section("/__meltora/auth?t=meltora-preview-browser-v1.abc&r=/")
	if !ok || got != "/__meltora/auth?t=[redacted]&r=/" {
		t.Fatalf("masked = %q, %v", got, ok)
	}
}

func TestMaskerWithReturnsANewMaskerAndKeepsTheOldOne(t *testing.T) {
	first, err := NewMasker("first-value")
	if err != nil {
		t.Fatal(err)
	}
	second, err := first.With("second-value", "")
	if err != nil {
		t.Fatal(err)
	}
	text := "first-value second-value"
	if got, _ := first.Result().Section(text); got != "[redacted] second-value" {
		t.Fatalf("first masker = %q", got)
	}
	if got, _ := second.Result().Section(text); got != "[redacted] [redacted]" {
		t.Fatalf("second masker = %q", got)
	}
	var missing *Masker
	if _, err := missing.With("value"); !errors.Is(err, ErrMaskerUnavailable) {
		t.Fatalf("nil masker With: %v", err)
	}
}

func TestMaskerRefusesValuesItCannotMask(t *testing.T) {
	cases := map[string][]string{
		"invalid UTF-8": {"abc\xff"},
		"too long":      {strings.Repeat("v", MaxValueBytes+1)},
		"too many":      make([]string, MaxValues+1),
	}
	for index := range cases["too many"] {
		cases["too many"][index] = fmt.Sprintf("value-%03d", index)
	}
	for name, values := range cases {
		t.Run(name, func(t *testing.T) {
			masker, err := NewMasker(values...)
			if !errors.Is(err, ErrMaskerUnavailable) || masker != nil {
				t.Fatalf("NewMasker = %v, %v", masker, err)
			}
		})
	}
	full, err := NewMasker(cases["too many"][:MaxValues]...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := full.With("one-more"); !errors.Is(err, ErrMaskerUnavailable) {
		t.Fatalf("With over the count: %v", err)
	}
	if again, err := full.With(cases["too many"][0]); err != nil || again == nil {
		t.Fatalf("With a known value: %v", err)
	}
	if exact, err := NewMasker(strings.Repeat("v", MaxValueBytes)); err != nil || exact == nil {
		t.Fatalf("value at the byte bound: %v", err)
	}
}

func TestResultDropsEverySectionWhenTheMaskerCouldNotBeBuilt(t *testing.T) {
	var missing *Masker
	result := missing.Result()
	if got, ok := result.Section("Welcome"); ok || got != "" {
		t.Fatalf("section = %q, %v", got, ok)
	}
	if _, err := result.Text("Welcome"); !errors.Is(err, ErrMaskerUnavailable) {
		t.Fatalf("text: %v", err)
	}
	var none *Result
	if got, ok := none.Section("Welcome"); ok || got != "" {
		t.Fatalf("nil result section = %q, %v", got, ok)
	}
}

func TestResultDropsASectionThatWouldExceedTheBudgetAndKeepsMaskingSmallerOnes(t *testing.T) {
	masker, err := NewMasker(sentinelPassword)
	if err != nil {
		t.Fatal(err)
	}
	result := masker.Result()
	title, ok := result.Section("Title " + sentinelPassword)
	if !ok || title != "Title [redacted]" {
		t.Fatalf("title = %q, %v", title, ok)
	}
	path, ok := result.Section("/p/" + sentinelPassword)
	if !ok || path != "/p/[redacted]" {
		t.Fatalf("path = %q, %v", path, ok)
	}
	snapshot := strings.Repeat(sentinelPassword, MaxTextCharacters/len(sentinelPassword))
	if got, ok := result.Section(snapshot); ok || got != "" {
		t.Fatalf("snapshot over the budget = %d bytes, %v", len(got), ok)
	}
	if got, ok := result.Section("console " + sentinelPassword); !ok || got != "console [redacted]" {
		t.Fatalf("console after a dropped section = %q, %v", got, ok)
	}
	if remaining := result.Remaining(); remaining != MaxTextCharacters-len("Title "+sentinelPassword)-len("/p/"+sentinelPassword)-len("console "+sentinelPassword) {
		t.Fatalf("remaining = %d", remaining)
	}
	if _, err := result.Text(strings.Repeat("x", MaxTextCharacters)); !errors.Is(err, ErrTextLimit) {
		t.Fatalf("text over the remaining budget: %v", err)
	}
}

func TestMaskerAndResultNeverPrintTheirValues(t *testing.T) {
	masker, err := NewMasker(sentinelUsername, sentinelPassword)
	if err != nil {
		t.Fatal(err)
	}
	result := masker.Result()
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	logger.Debug("masker", "masker", masker, "result", result, "value", *masker)
	logger.Debug("text", slog.Any("masker", masker))
	printed := fmt.Sprintf("%v %+v %#v %s %q %x %v %+v %#v", masker, masker, masker, masker, masker, masker, result, result, result) +
		fmt.Sprintf("%v %+v %#v", *masker, *masker, *result)
	for _, output := range []string{printed, logs.String()} {
		for _, sentinel := range []string{sentinelUsername, sentinelPassword, "sentinel-user", "Sentinel"} {
			if strings.Contains(strings.ToLower(output), strings.ToLower(sentinel)) {
				t.Fatalf("output contains %q: %s", sentinel, output)
			}
		}
	}
	for _, failure := range []error{ErrTextLimit, ErrMaskerUnavailable} {
		if strings.Contains(failure.Error(), "Sentinel") {
			t.Fatal("error carries a value")
		}
	}
}
