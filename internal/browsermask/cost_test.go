package browsermask

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func costBound(bound time.Duration) time.Duration {
	return bound * costScale
}

func twentyValues(build func(index int) string) []string {
	values := make([]string, 20)
	for index := range values {
		values[index] = build(index)
	}
	return values
}

func fastest(runs int, run func()) time.Duration {
	best := time.Duration(1<<63 - 1)
	for range runs {
		started := time.Now()
		run()
		best = min(best, time.Since(started))
	}
	return best
}

func median(runs int, run func()) time.Duration {
	durations := make([]time.Duration, runs)
	for index := range durations {
		started := time.Now()
		run()
		durations[index] = time.Since(started)
	}
	slices.Sort(durations)
	return durations[runs/2]
}

func TestRedactTextFloodsAboveTheProtocolLimitsStayCheap(t *testing.T) {
	floods := []struct {
		name   string
		text   string
		values []string
	}{
		{"a shared prefix", strings.Repeat("v", 262_144), twentyValues(func(index int) string {
			return strings.Repeat("v", 250) + fmt.Sprintf("%06d", index)
		})},
		{"%2525 text", strings.Repeat("%2525", 52_429), twentyValues(func(index int) string {
			return strings.Repeat("%", 250) + "x" + fmt.Sprintf("%05d", index)
		})},
		{"%2B text", strings.Repeat("%2B", 87_382), twentyValues(func(index int) string {
			return strings.Repeat(" +", 125) + "z" + fmt.Sprintf("%05d", index)
		})},
	}
	for _, flood := range floods {
		t.Run(flood.name, func(t *testing.T) {
			if len(flood.text) < 262_144 {
				t.Fatalf("text has %d characters", len(flood.text))
			}
			elapsed := fastest(3, func() {
				if _, err := RedactText(flood.text, flood.values); err != nil {
					t.Fatal(err)
				}
			})
			if elapsed > costBound(250*time.Millisecond) {
				t.Fatalf("redaction took %v", elapsed)
			}
		})
	}
}

func adversarialValues() []string {
	return twentyValues(func(index int) string {
		if index%2 == 0 {
			return strings.Repeat("%", 250) + fmt.Sprintf("x%05d", index)
		}
		return strings.Repeat("ab", 125) + fmt.Sprintf("q%05d", index)
	})
}

func adversarialText(size int, values []string) string {
	var text strings.Builder
	text.Grow(size + 1024)
	for index := 0; text.Len() < size; index++ {
		switch index % 3 {
		case 0:
			text.WriteString(strings.Repeat("%2525", 400))
		case 1:
			value := values[index%len(values)]
			text.WriteString(value[:len(value)-1])
		default:
			text.WriteString(strings.Repeat("%25", 300))
		}
	}
	return text.String()[:size]
}

func TestRedactTextIsLinearOnAdversarialInput(t *testing.T) {
	values := adversarialValues()
	half := adversarialText(256*1024, values)
	full := adversarialText(512*1024, values)
	var masked string
	fullTime := median(5, func() {
		var err error
		masked, err = RedactText(full, values)
		if err != nil {
			t.Fatal(err)
		}
	})
	if masked != full {
		t.Fatal("adversarial prefixes were redacted")
	}
	halfTime := median(5, func() {
		if _, err := RedactText(half, values); err != nil {
			t.Fatal(err)
		}
	})
	if fullTime > costBound(2*time.Second) {
		t.Fatalf("512 KiB took %v", fullTime)
	}
	if fullTime > 3*halfTime {
		t.Fatalf("doubling the text took %v after %v", fullTime, halfTime)
	}
	t.Logf("256 KiB median %v, 512 KiB median %v", halfTime, fullTime)
}

func TestValueRedactorIsLinearBeyondTheTextBound(t *testing.T) {
	values := adversarialValues()
	redactor := newValueRedactor(valuePatterns(values), Replacement)
	full := adversarialText(512*1024, values)
	double := adversarialText(1024*1024, values)
	fullTime := median(5, func() { redactor.redact(full) })
	doubleTime := median(5, func() { redactor.redact(double) })
	if doubleTime > 3*fullTime {
		t.Fatalf("doubling the text took %v after %v", doubleTime, fullTime)
	}
	t.Logf("512 KiB median %v, 1 MiB median %v", fullTime, doubleTime)
}

func TestRedactTextFindsAValueHiddenInAnAdversarialFlood(t *testing.T) {
	values := adversarialValues()
	text := adversarialText(256*1024, values) + values[3] + strings.Repeat("%2525", 10)
	masked, err := RedactText(text, values)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(masked, values[3]) || strings.Count(masked, Replacement) != 1 {
		t.Fatal("hidden value was not masked once")
	}
}
