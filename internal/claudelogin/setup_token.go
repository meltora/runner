package claudelogin

import (
	"errors"
	"io"
	"strings"
)

const maxSetupTokenAfterHiding = 256 * 1024

var (
	ErrSetupTokenNotShown = errors.New("the sign-in did not show a long-lived token")

	setupTokenSuccessMarker = "Long-livedauthenticationtokencreated"
	setupTokenIntroMarker   = "YourOAuth"
	setupTokenIntroEnd      = "):"
	setupTokenStoreMarker   = "Storethis"
	setupTokenSecretPrefix  = "sk-ant-"
	setupTokenHiddenText    = "[hidden]"
	setupTokenClearBelow    = "\r\x1b[J"
)

type SetupTokenCapture struct {
	forward     io.Writer
	screen      terminalScreen
	hiding      bool
	afterHiding int
}

func NewSetupTokenCapture(forward io.Writer) *SetupTokenCapture {
	return &SetupTokenCapture{forward: forward}
}

func (c *SetupTokenCapture) Write(p []byte) (int, error) {
	if c.hiding {
		c.feedHidden(p)
		return len(p), nil
	}
	for index, value := range p {
		if !c.screen.put(value) {
			continue
		}
		secret := c.screen.rowContains(setupTokenSecretPrefix)
		if !secret && !c.screen.rowContains(setupTokenSuccessMarker) && !c.screen.rowContains(setupTokenIntroMarker) {
			continue
		}
		c.hiding = true
		ending := c.screen.modes.restore() + setupTokenClearBelow
		if secret {
			ending = c.screen.modes.restore() + setupTokenHiddenText
		}
		_, _ = c.forward.Write(append(append([]byte(nil), p[:index]...), ending...))
		c.feedHidden(p[index+1:])
		return len(p), nil
	}
	if len(p) > 0 {
		_, _ = c.forward.Write(p)
	}
	return len(p), nil
}

func (c *SetupTokenCapture) feedHidden(p []byte) {
	room := maxSetupTokenAfterHiding - c.afterHiding
	if room <= 0 {
		return
	}
	p = p[:min(room, len(p))]
	c.afterHiding += len(p)
	c.screen.write(p)
}

func (c *SetupTokenCapture) Token() (string, error) {
	rows, found := lastTokenRows(c.screen.lines())
	if !found {
		return "", ErrSetupTokenNotShown
	}
	token, err := joinTokenRows(rows)
	if err != nil {
		return "", err
	}
	if err := CheckSetupToken(token); err != nil {
		return "", err
	}
	return token, nil
}

func lastTokenRows(lines []string) ([]string, bool) {
	var rows, last []string
	found, intro, introEnded := false, false, false
	for _, line := range lines {
		text := strings.Trim(line, " ")
		compact := strings.ReplaceAll(text, " ", "")
		switch {
		case strings.HasPrefix(compact, setupTokenIntroMarker):
			intro, introEnded, rows = true, strings.HasSuffix(text, setupTokenIntroEnd), nil
		case intro && !introEnded:
			introEnded = strings.HasSuffix(text, setupTokenIntroEnd)
		case intro && strings.HasPrefix(compact, setupTokenStoreMarker):
			found, intro, last = true, false, rows
		case intro:
			rows = append(rows, text)
		}
	}
	return last, found
}

func joinTokenRows(rows []string) (string, error) {
	for len(rows) > 0 && rows[0] == "" {
		rows = rows[1:]
	}
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	if len(rows) == 0 {
		return "", ErrInvalidSetupToken
	}
	for index, row := range rows {
		if row == "" || len(row) > len(rows[0]) || (index < len(rows)-1 && len(row) != len(rows[0])) {
			return "", ErrInvalidSetupToken
		}
	}
	token := strings.Join(rows, "")
	if !strings.HasPrefix(token, setupTokenSecretPrefix) {
		return "", ErrInvalidSetupToken
	}
	for _, glyph := range token {
		if !(glyph >= 'a' && glyph <= 'z' || glyph >= 'A' && glyph <= 'Z' || glyph >= '0' && glyph <= '9' || glyph == '-' || glyph == '_') {
			return "", ErrInvalidSetupToken
		}
	}
	return token, nil
}
