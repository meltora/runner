package browsermask

import (
	"math"
	"unicode/utf8"
)

type mappedBytes struct {
	bytes  []byte
	starts []int32
	ends   []int32
}

func newMappedBytes(capacity int) mappedBytes {
	return mappedBytes{
		bytes:  make([]byte, 0, capacity),
		starts: make([]int32, 0, capacity),
		ends:   make([]int32, 0, capacity),
	}
}

func (mapped *mappedBytes) append(encoded []byte, start, end int32) {
	for _, value := range encoded {
		mapped.bytes = append(mapped.bytes, value)
		mapped.starts = append(mapped.starts, start)
		mapped.ends = append(mapped.ends, end)
	}
}

func checkedInt32(offset int) int32 {
	if offset < 0 || offset > math.MaxInt32 {
		panic("browsermask: offset out of int32 range")
	}
	return int32(offset)
}

func sourceMappedUTF8(text string) mappedBytes {
	mapped := newMappedBytes(len(text) + len(text)/2)
	var encoded [utf8.UTFMax]byte
	for index := 0; index < len(text); {
		codePoint, width := utf8.DecodeRuneInString(text[index:])
		written := utf8.EncodeRune(encoded[:], codePoint)
		mapped.append(encoded[:written], checkedInt32(index), checkedInt32(index+width))
		index += width
	}
	return mapped
}
