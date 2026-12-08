package previewdraft

import (
	"errors"
	"strings"
	"testing"
)

func TestDecodeJSONEnforcesTheDepthLimit(t *testing.T) {
	nested := func(levels int) string {
		return strings.Repeat(`{"a":`, levels-1) + `[]` + strings.Repeat(`}`, levels-1)
	}
	if _, err := decodeJSON([]byte(nested(32))); err != nil {
		t.Fatalf("32 levels: %v", err)
	}
	if _, err := decodeJSON([]byte(nested(33))); !errors.Is(err, ErrLimit) {
		t.Fatalf("33 levels: %v", err)
	}
	if _, err := decodeJSON([]byte(strings.Repeat("[", 40) + strings.Repeat("]", 40))); !errors.Is(err, ErrLimit) {
		t.Fatalf("deep arrays: %v", err)
	}
}

func TestDecodeJSONRefusesMalformedDocuments(t *testing.T) {
	for _, document := range []string{``, `{`, `{"a":1}{}`, `{"a":1} x`, `{"a":}`} {
		if _, err := decodeJSON([]byte(document)); err == nil || errors.Is(err, ErrLimit) {
			t.Fatalf("%q: %v", document, err)
		}
	}
	value, err := decodeJSON([]byte(` {"scripts":{"build":"x"}} `))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := value.(map[string]any)["scripts"].(map[string]any)["build"]; !ok {
		t.Fatalf("decoded %#v", value)
	}
}
