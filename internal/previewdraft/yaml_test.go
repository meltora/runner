package previewdraft

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

func TestDecodeYAMLRefusesAliasBombs(t *testing.T) {
	var bomb strings.Builder
	bomb.WriteString("a: &a [x, x]\n")
	for index := range 101 {
		bomb.WriteString("k" + strconv.Itoa(index) + ": *a\n")
	}
	if _, err := decodeYAML([]byte(bomb.String())); !errors.Is(err, ErrLimit) {
		t.Fatalf("101 aliases: %v", err)
	}
	classic := "a0: &a0 [lol, lol, lol, lol, lol, lol, lol, lol, lol, lol, lol, lol]\n"
	for level := 1; level <= 9; level++ {
		previous := "*a" + strconv.Itoa(level-1)
		classic += "a" + strconv.Itoa(level) + ": &a" + strconv.Itoa(level) + " [" + strings.Repeat(previous+", ", 11) + previous + "]\n"
	}
	if _, err := decodeYAML([]byte(classic)); !errors.Is(err, ErrLimit) {
		t.Fatalf("billion laughs: %v", err)
	}
	var fine strings.Builder
	fine.WriteString("a: &a x\n")
	for index := range 100 {
		fine.WriteString("k" + strconv.Itoa(index) + ": *a\n")
	}
	if _, err := decodeYAML([]byte(fine.String())); err != nil {
		t.Fatalf("100 aliases: %v", err)
	}
}

func TestDecodeYAMLAllowsOnlyCoreTags(t *testing.T) {
	for _, document := range []string{
		"a: !custom x\n",
		"a: !!python/object:os.system x\n",
		"a: !<tag:example.com,2000:x> y\n",
		"a: !!set {x}\n",
	} {
		if _, err := decodeYAML([]byte(document)); !errors.Is(err, ErrLimit) {
			t.Fatalf("%q: %v", document, err)
		}
	}
	core := "a: !!str 1\nb: !!int 2\nc: !!float 1.5\nd: !!bool true\ne: !!null ~\nf: !!binary aGk=\ng: !!timestamp 2026-01-01\nh: !!map {x: 1}\ni: !!seq [1]\nbase: &base {x: 1}\nj:\n  <<: *base\n"
	if _, err := decodeYAML([]byte(core)); err != nil {
		t.Fatalf("core tags: %v", err)
	}
}

func TestDecodeYAMLBoundsTheDocument(t *testing.T) {
	if _, err := decodeYAML([]byte("a: " + strings.Repeat("x", 262145))); !errors.Is(err, ErrLimit) {
		t.Fatalf("oversize: %v", err)
	}
	if _, err := decodeYAML([]byte("a: [\n")); err == nil || errors.Is(err, ErrLimit) {
		t.Fatalf("malformed: %v", err)
	}
	if _, err := decodeYAML([]byte(strings.Repeat("[", 40) + strings.Repeat("]", 40))); !errors.Is(err, ErrLimit) {
		t.Fatalf("deep: %v", err)
	}
	node, err := decodeYAML([]byte("services:\n  web:\n    build: .\n"))
	if err != nil || yamlMapValue(node, "services") == nil {
		t.Fatalf("decoded %v %v", node, err)
	}
}
