package claudelogin

import (
	"bytes"
	"errors"
	"io"
	"strings"
)

const maxSetupTokenCollected = 256 * 1024

var (
	ErrSetupTokenNotShown = errors.New("the sign-in did not show a long-lived token")

	setupTokenSuccessMarker = []byte("Long-lived authentication token created")
	setupTokenIntroMarker   = "Your OAuth token (valid for" // #nosec G101 -- output marker text, not a credential
	setupTokenIntroEnd      = "):"
	setupTokenStoreMarker   = "Store this token securely"
	setupTokenSecretPrefix  = []byte("sk-ant-")
	setupTokenHiddenText    = []byte("[hidden]")
)

type SetupTokenCapture struct {
	forward    io.Writer
	pending    []byte
	hidden     bool
	collecting bool
	collected  []byte
}

func NewSetupTokenCapture(forward io.Writer) *SetupTokenCapture {
	return &SetupTokenCapture{forward: forward}
}

func (c *SetupTokenCapture) Write(p []byte) (int, error) {
	if c.collecting {
		c.collect(p)
		return len(p), nil
	}
	c.pending = append(c.pending, p...)
	if index := bytes.Index(c.pending, setupTokenSuccessMarker); index >= 0 {
		c.forwardVisible(c.pending[:index])
		c.collecting = true
		c.collect(c.pending[index:])
		c.pending = nil
		return len(p), nil
	}
	keep := heldMarkerPrefix(c.pending)
	c.forwardVisible(c.pending[:len(c.pending)-keep])
	c.pending = append([]byte(nil), c.pending[len(c.pending)-keep:]...)
	return len(p), nil
}

func (c *SetupTokenCapture) Flush() {
	if c.collecting || len(c.pending) == 0 {
		return
	}
	c.forwardVisible(c.pending)
	c.pending = nil
}

func (c *SetupTokenCapture) Token() (string, error) {
	if !c.collecting {
		return "", ErrSetupTokenNotShown
	}
	text := string(StripTerminalControls(c.collected))
	start := strings.Index(text, setupTokenIntroMarker)
	if start < 0 {
		return "", ErrSetupTokenNotShown
	}
	text = text[start+len(setupTokenIntroMarker):]
	introEnd := strings.Index(text, setupTokenIntroEnd)
	if introEnd < 0 {
		return "", ErrSetupTokenNotShown
	}
	text = text[introEnd+len(setupTokenIntroEnd):]
	end := strings.Index(text, setupTokenStoreMarker)
	if end < 0 {
		return "", ErrSetupTokenNotShown
	}
	var token strings.Builder
	for line := range strings.SplitSeq(text[:end], "\n") {
		token.WriteString(strings.Trim(line, " "))
	}
	if err := CheckSetupToken(token.String()); err != nil {
		return "", err
	}
	return token.String(), nil
}

func (c *SetupTokenCapture) collect(p []byte) {
	room := maxSetupTokenCollected - len(c.collected)
	if room <= 0 {
		return
	}
	c.collected = append(c.collected, p[:min(room, len(p))]...)
}

func (c *SetupTokenCapture) forwardVisible(p []byte) {
	if c.hidden || len(p) == 0 {
		return
	}
	if index := bytes.Index(p, setupTokenSecretPrefix); index >= 0 {
		c.hidden = true
		_, _ = c.forward.Write(append(append([]byte(nil), p[:index]...), setupTokenHiddenText...))
		return
	}
	_, _ = c.forward.Write(p)
}

func heldMarkerPrefix(pending []byte) int {
	longest := 0
	for _, marker := range [][]byte{setupTokenSuccessMarker, setupTokenSecretPrefix} {
		for size := min(len(marker)-1, len(pending)); size > longest; size-- {
			if bytes.HasSuffix(pending, marker[:size]) {
				longest = size
				break
			}
		}
	}
	return longest
}

func StripTerminalControls(data []byte) []byte {
	out := make([]byte, 0, len(data))
	for index := 0; index < len(data); index++ {
		value := data[index]
		switch {
		case value == 0x1b:
			index = skipEscape(data, index)
		case value == '\r' || value == '\n':
			out = append(out, '\n')
		case value == '\t':
			out = append(out, ' ')
		case value < 0x20 || value == 0x7f:
		default:
			out = append(out, value)
		}
	}
	return out
}

func skipEscape(data []byte, index int) int {
	if index+1 >= len(data) {
		return index
	}
	switch data[index+1] {
	case '[':
		for next := index + 2; next < len(data); next++ {
			if data[next] >= 0x40 && data[next] <= 0x7e {
				return next
			}
		}
		return len(data)
	case ']', 'P', 'X', '^', '_':
		for next := index + 2; next < len(data); next++ {
			if data[next] == 0x07 {
				return next
			}
			if data[next] == 0x1b && next+1 < len(data) && data[next+1] == '\\' {
				return next + 1
			}
		}
		return len(data)
	case '(', ')', '*', '+', '#', '%':
		return min(index+2, len(data))
	}
	return index + 1
}
