package browsermask

import (
	"errors"
	"strings"
	"testing"
)

func TestMaskerWithBytesMasksLikeWithAndKeepsNoReferenceToTheBuffers(t *testing.T) {
	base, err := NewMasker()
	if err != nil {
		t.Fatal(err)
	}
	username := []byte(sentinelUsername)
	password := []byte(sentinelPassword)
	masker, err := base.WithBytes(username, password, nil)
	if err != nil {
		t.Fatal(err)
	}
	clear(username)
	clear(password)
	got, ok := masker.Result().Section("u=sentinel-user-7c1f%40example.test p=Sentinel+pass%2F9%21x raw=" + sentinelPassword)
	if !ok || got != "u=[redacted] p=[redacted] raw=[redacted]" {
		t.Fatalf("masked = %q, %v", got, ok)
	}
	if got, _ := base.Result().Section(sentinelPassword); got != sentinelPassword {
		t.Fatalf("WithBytes changed the base masker: %q", got)
	}
}

func TestMaskerWithBytesRefusesValuesItCannotMask(t *testing.T) {
	base, _ := NewMasker()
	for name, value := range map[string][]byte{
		"invalid utf-8": {0xff, 0xfe},
		"too long":      []byte(strings.Repeat("a", MaxValueBytes+1)),
	} {
		if _, err := base.WithBytes(value); !errors.Is(err, ErrMaskerUnavailable) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var missing *Masker
	if _, err := missing.WithBytes([]byte("value")); !errors.Is(err, ErrMaskerUnavailable) {
		t.Fatalf("nil masker: %v", err)
	}
}
