package browsermask

import (
	"reflect"
	"testing"
)

func mappedSpans(mapped mappedBytes) [][2]int32 {
	spans := make([][2]int32, len(mapped.bytes))
	for index := range mapped.bytes {
		spans[index] = [2]int32{mapped.starts[index], mapped.ends[index]}
	}
	return spans
}

func TestSourceMappedUTF8EncodesValidTextUnchanged(t *testing.T) {
	for _, text := range []string{"ascii", "ü€", "a😀b", ""} {
		got := sourceMappedUTF8(text)
		if string(got.bytes) != text {
			t.Fatalf("bytes of %q = %q", text, got.bytes)
		}
	}
}

func TestSourceMappedUTF8MapsEachByteToItsSourceCharacter(t *testing.T) {
	got := mappedSpans(sourceMappedUTF8("aü😀"))
	want := [][2]int32{{0, 1}, {1, 3}, {1, 3}, {3, 7}, {3, 7}, {3, 7}, {3, 7}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("spans = %v, want %v", got, want)
	}
}

func TestSourceMappedUTF8ReplacesAnInvalidByteLikeALoneSurrogate(t *testing.T) {
	got := sourceMappedUTF8("a\xffb")
	if string(got.bytes) != "a�b" {
		t.Fatalf("bytes = %q", got.bytes)
	}
	want := [][2]int32{{0, 1}, {1, 2}, {1, 2}, {1, 2}, {2, 3}}
	if spans := mappedSpans(got); !reflect.DeepEqual(spans, want) {
		t.Fatalf("spans = %v, want %v", spans, want)
	}
	end := sourceMappedUTF8("a\xf0")
	if string(end.bytes) != "a�" {
		t.Fatalf("bytes = %q", end.bytes)
	}
	if spans := mappedSpans(end); !reflect.DeepEqual(spans, [][2]int32{{0, 1}, {1, 2}, {1, 2}, {1, 2}}) {
		t.Fatalf("spans = %v", spans)
	}
}
