package assistantbrowser

import (
	"fmt"
	"log/slog"
)

type secretText []byte

const hexDigits = "0123456789abcdef"

func (s secretText) MarshalJSON() ([]byte, error) {
	out := make([]byte, 0, len(s)+2)
	out = append(out, '"')
	for _, b := range s {
		switch {
		case b == '"' || b == '\\':
			out = append(out, '\\', b)
		case b < 0x20 || b == '<' || b == '>' || b == '&':
			out = append(out, '\\', 'u', '0', '0', hexDigits[b>>4], hexDigits[b&0xf])
		default:
			out = append(out, b)
		}
	}
	return append(out, '"'), nil
}

func (secretText) Format(state fmt.State, _ rune) {
	_, _ = state.Write([]byte("[redacted]"))
}

func (secretText) LogValue() slog.Value {
	return slog.StringValue("[redacted]")
}
