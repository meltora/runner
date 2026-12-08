package browsermask

import (
	"unicode/utf16"
	"unicode/utf8"
)

type escapeKinds struct {
	percent bool
	json    bool
}

type decodedEscape struct {
	value    rune
	raw      byte
	consumed int
	utf8     bool
}

const notHex byte = 0xff

func jsonShortEscape(next byte) (byte, bool) {
	switch next {
	case '"', '\\', '/':
		return next, true
	case 'b':
		return '\b', true
	case 'f':
		return '\f', true
	case 'n':
		return '\n', true
	case 'r':
		return '\r', true
	case 't':
		return '\t', true
	}
	return 0, false
}

func hexDigit(value byte) byte {
	switch {
	case value >= '0' && value <= '9':
		return value - '0'
	case value >= 'A' && value <= 'F':
		return value - 'A' + 10
	case value >= 'a' && value <= 'f':
		return value - 'a' + 10
	}
	return notHex
}

func hexAt(input []byte, offset, digits int) rune {
	if offset < 0 || offset+digits > len(input) {
		return -1
	}
	value := rune(0)
	for index := range digits {
		digit := hexDigit(input[offset+index])
		if digit == notHex {
			return -1
		}
		value = value*16 + rune(digit)
	}
	return value
}

func percentEscape(input []byte, index int) (decodedEscape, bool) {
	if index+2 >= len(input) {
		return decodedEscape{}, false
	}
	high := hexDigit(input[index+1])
	low := hexDigit(input[index+2])
	if high == notHex || low == notHex {
		return decodedEscape{}, false
	}
	return decodedEscape{raw: high<<4 | low, consumed: 3}, true
}

func unicodeEscape(input []byte, index int) rune {
	if index+1 >= len(input) || input[index+1] != 'u' {
		return -1
	}
	return hexAt(input, index+2, 4)
}

func isHighSurrogate(unit rune) bool {
	return unit >= 0xd800 && unit <= 0xdbff
}

func isLowSurrogate(unit rune) bool {
	return unit >= 0xdc00 && unit <= 0xdfff
}

func jsonUnicodeEscape(input []byte, index int) (decodedEscape, bool) {
	unit := unicodeEscape(input, index)
	if unit < 0 {
		return decodedEscape{}, false
	}
	if isHighSurrogate(unit) && index+6 < len(input) && input[index+6] == '\\' {
		low := unicodeEscape(input, index+6)
		if isLowSurrogate(low) {
			return decodedEscape{value: utf16.DecodeRune(unit, low), consumed: 12, utf8: true}, true
		}
	}
	if isHighSurrogate(unit) || isLowSurrogate(unit) {
		return decodedEscape{value: utf8.RuneError, consumed: 6, utf8: true}, true
	}
	return decodedEscape{value: unit, consumed: 6, utf8: true}, true
}

func jsonEscape(input []byte, index int) (decodedEscape, bool) {
	if index+1 >= len(input) {
		return decodedEscape{}, false
	}
	if short, ok := jsonShortEscape(input[index+1]); ok {
		return decodedEscape{raw: short, consumed: 2}, true
	}
	return jsonUnicodeEscape(input, index)
}

func escapeAt(input []byte, index int, kinds escapeKinds) (decodedEscape, bool) {
	switch {
	case kinds.percent && input[index] == '%':
		return percentEscape(input, index)
	case kinds.json && input[index] == '\\':
		return jsonEscape(input, index)
	}
	return decodedEscape{}, false
}

func decodeEscapes(input mappedBytes, kinds escapeKinds) mappedBytes {
	output := newMappedBytes(len(input.bytes))
	var encoded [utf8.UTFMax]byte
	for index := 0; index < len(input.bytes); {
		decoded, ok := escapeAt(input.bytes, index, kinds)
		if !ok {
			output.append(input.bytes[index:index+1], input.starts[index], input.ends[index])
			index++
			continue
		}
		written := 1
		encoded[0] = decoded.raw
		if decoded.utf8 {
			written = utf8.EncodeRune(encoded[:], decoded.value)
		}
		output.append(encoded[:written], input.starts[index], input.ends[index+decoded.consumed-1])
		index += decoded.consumed
	}
	return output
}
