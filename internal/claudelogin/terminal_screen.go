package claudelogin

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	maxScreenRows      = 512
	maxScreenColumns   = 512
	maxEscapeParamSize = 64
	maxEscapeNumber    = 1 << 16
)

type escapeState int

const (
	stateGround escapeState = iota
	stateEscape
	stateCharset
	stateCSI
	stateString
	stateStringEscape
)

type terminalModes struct {
	syncOutput      bool
	cursorHidden    bool
	bracketedPaste  bool
	focusEvents     bool
	modifyOtherKeys bool
	alternateScreen bool
	cursorKeys      bool
	keypad          bool
	mouse           map[int]bool
	keyboardPushes  int
}

var trackedMouseModes = []int{1000, 1002, 1003, 1005, 1006, 1015}

type terminalScreen struct {
	rows     [][]rune
	row      int
	col      int
	savedRow int
	savedCol int
	state    escapeState
	params   []byte
	glyph    []byte
	modes    terminalModes
}

func (s *terminalScreen) write(data []byte) {
	for _, value := range data {
		s.put(value)
	}
}

func (s *terminalScreen) put(value byte) bool {
	if s.state != stateGround && (value == 0x18 || value == 0x1a) {
		s.state = stateGround
		return false
	}
	switch s.state {
	case stateEscape:
		s.escape(value)
	case stateCharset:
		s.state = stateGround
	case stateCSI:
		s.csi(value)
	case stateString:
		switch value {
		case 0x07:
			s.state = stateGround
		case 0x1b:
			s.state = stateStringEscape
		}
	case stateStringEscape:
		if value == '\\' {
			s.state = stateGround
			return false
		}
		s.escape(value)
	default:
		return s.ground(value)
	}
	return false
}

func (s *terminalScreen) ground(value byte) bool {
	if value >= 0x80 {
		s.glyph = append(s.glyph, value)
		if !utf8.FullRune(s.glyph) {
			return false
		}
		glyph, _ := utf8.DecodeRune(s.glyph)
		s.glyph = s.glyph[:0]
		s.draw(glyph)
		return true
	}
	drew := false
	if len(s.glyph) > 0 {
		s.glyph = s.glyph[:0]
		s.draw(utf8.RuneError)
		drew = true
	}
	switch {
	case value == 0x1b:
		s.state = stateEscape
	case value == '\r':
		s.col = 0
	case value == '\n':
		s.lineFeed(s.col)
	case value == '\b':
		s.moveTo(s.row, s.col-1)
	case value == '\t':
		s.moveTo(s.row, (s.col/8+1)*8)
	case value < 0x20 || value == 0x7f:
	default:
		s.draw(rune(value))
		return true
	}
	return drew
}

func (s *terminalScreen) escape(value byte) {
	s.state = stateGround
	switch value {
	case '[':
		s.state = stateCSI
		s.params = s.params[:0]
	case ']', 'P', 'X', '^', '_':
		s.state = stateString
	case '(', ')', '*', '+', '#', '%', ' ':
		s.state = stateCharset
	case '7':
		s.savedRow, s.savedCol = s.row, s.col
	case '8':
		s.moveTo(s.savedRow, s.savedCol)
	case 'D':
		s.lineFeed(s.col)
	case 'E':
		s.lineFeed(0)
	case 'M':
		s.moveTo(s.row-1, s.col)
	case '=':
		s.modes.keypad = true
	case '>':
		s.modes.keypad = false
	case 'c':
		*s = terminalScreen{}
	}
}

func (s *terminalScreen) csi(value byte) {
	switch {
	case value >= 0x40 && value <= 0x7e:
		s.state = stateGround
		s.dispatch(value)
	case value == 0x1b:
		s.state = stateEscape
	case value >= 0x20 && len(s.params) < maxEscapeParamSize:
		s.params = append(s.params, value)
	}
}

func (s *terminalScreen) numbers() []int {
	values := []int{0}
	for _, value := range s.params {
		switch {
		case value >= '0' && value <= '9':
			last := len(values) - 1
			values[last] = min(values[last]*10+int(value-'0'), maxEscapeNumber)
		case value == ';' || value == ':':
			values = append(values, 0)
		}
	}
	return values
}

func countOrOne(values []int, index int) int {
	if index < len(values) && values[index] > 0 {
		return values[index]
	}
	return 1
}

func (s *terminalScreen) dispatch(final byte) {
	prefix := byte(0)
	if len(s.params) > 0 && s.params[0] >= '<' && s.params[0] <= '?' {
		prefix = s.params[0]
	}
	for _, value := range s.params {
		if value >= 0x20 && value <= 0x2f {
			return
		}
	}
	values := s.numbers()
	if prefix != 0 {
		s.privateMode(prefix, final, values)
		return
	}
	count := countOrOne(values, 0)
	switch final {
	case 'A':
		s.moveTo(s.row-count, s.col)
	case 'B', 'e':
		s.moveTo(s.row+count, s.col)
	case 'C', 'a':
		s.moveTo(s.row, s.col+count)
	case 'D':
		s.moveTo(s.row, s.col-count)
	case 'E':
		s.moveTo(s.row+count, 0)
	case 'F':
		s.moveTo(s.row-count, 0)
	case 'G', '`':
		s.moveTo(s.row, count-1)
	case 'd':
		s.moveTo(count-1, s.col)
	case 'H', 'f':
		s.moveTo(count-1, countOrOne(values, 1)-1)
	case 'J':
		s.eraseDisplay(values[0])
	case 'K':
		s.eraseLine(values[0])
	case 'X':
		s.blank(s.col, s.col+count)
	case 'r':
		s.moveTo(0, 0)
	}
}

func (s *terminalScreen) privateMode(prefix, final byte, values []int) {
	switch {
	case prefix == '?' && (final == 'h' || final == 'l'):
		set := final == 'h'
		for _, mode := range values {
			switch mode {
			case 1:
				s.modes.cursorKeys = set
			case 25:
				s.modes.cursorHidden = !set
			case 47, 1047, 1049:
				s.modes.alternateScreen = set
			case 1004:
				s.modes.focusEvents = set
			case 2004:
				s.modes.bracketedPaste = set
			case 2026:
				s.modes.syncOutput = set
			case 1000, 1002, 1003, 1005, 1006, 1015:
				if s.modes.mouse == nil {
					s.modes.mouse = map[int]bool{}
				}
				s.modes.mouse[mode] = set
			}
		}
	case prefix == '>' && final == 'u':
		s.modes.keyboardPushes = min(s.modes.keyboardPushes+1, maxEscapeNumber)
	case prefix == '<' && final == 'u':
		s.modes.keyboardPushes = max(s.modes.keyboardPushes-countOrOne(values, 0), 0)
	case prefix == '>' && final == 'm' && values[0] == 4:
		s.modes.modifyOtherKeys = len(values) > 1 && values[1] > 0
	}
}

func (s *terminalScreen) moveTo(row, col int) {
	s.col = min(max(col, 0), maxScreenColumns-1)
	s.row = min(max(row, 0), maxScreenRows-1)
}

func (s *terminalScreen) lineFeed(col int) {
	if s.row < maxScreenRows-1 {
		s.moveTo(s.row+1, col)
		return
	}
	if len(s.rows) > 0 {
		kept := copy(s.rows, s.rows[1:])
		clear(s.rows[kept:])
		s.rows = s.rows[:kept]
	}
	s.savedRow = max(s.savedRow-1, 0)
	s.moveTo(s.row, col)
}

func (s *terminalScreen) draw(glyph rune) {
	for len(s.rows) <= s.row {
		s.rows = append(s.rows, nil)
	}
	line := s.rows[s.row]
	for len(line) <= s.col {
		line = append(line, ' ')
	}
	line[s.col] = glyph
	s.rows[s.row] = line
	s.col = min(s.col+1, maxScreenColumns-1)
}

func (s *terminalScreen) blank(from, to int) {
	if s.row >= len(s.rows) {
		return
	}
	line := s.rows[s.row]
	for index := max(from, 0); index < min(to, len(line)); index++ {
		line[index] = ' '
	}
}

func (s *terminalScreen) eraseLine(mode int) {
	if s.row >= len(s.rows) {
		return
	}
	switch mode {
	case 0:
		s.rows[s.row] = s.rows[s.row][:min(s.col, len(s.rows[s.row]))]
	case 1:
		s.blank(0, s.col+1)
	case 2:
		s.rows[s.row] = nil
	}
}

func (s *terminalScreen) eraseDisplay(mode int) {
	switch mode {
	case 0:
		s.eraseLine(0)
		if s.row+1 < len(s.rows) {
			clear(s.rows[s.row+1:])
			s.rows = s.rows[:s.row+1]
		}
	case 1:
		clear(s.rows[:min(s.row, len(s.rows))])
		s.eraseLine(1)
	case 2:
		clear(s.rows)
		s.rows = s.rows[:0]
	}
}

func (s *terminalScreen) rowContains(marker string) bool {
	if s.row >= len(s.rows) || marker == "" {
		return false
	}
	line := s.rows[s.row]
	for start := range line {
		if line[start] != rune(marker[0]) {
			continue
		}
		matched := 0
		for index := start; index < len(line) && matched < len(marker); index++ {
			switch line[index] {
			case ' ':
			case rune(marker[matched]):
				matched++
			default:
				index = len(line)
			}
		}
		if matched == len(marker) {
			return true
		}
	}
	return false
}

func (s *terminalScreen) lines() []string {
	lines := make([]string, len(s.rows))
	for index, row := range s.rows {
		lines[index] = strings.TrimRight(string(row), " ")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func (m terminalModes) restore() string {
	var out strings.Builder
	if m.syncOutput {
		out.WriteString("\x1b[?2026l")
	}
	out.WriteString("\x1b[0m")
	if m.alternateScreen {
		out.WriteString("\x1b[?1049l")
	}
	if m.cursorHidden {
		out.WriteString("\x1b[?25h")
	}
	if m.bracketedPaste {
		out.WriteString("\x1b[?2004l")
	}
	if m.focusEvents {
		out.WriteString("\x1b[?1004l")
	}
	for _, mode := range trackedMouseModes {
		if m.mouse[mode] {
			fmt.Fprintf(&out, "\x1b[?%dl", mode)
		}
	}
	if m.cursorKeys {
		out.WriteString("\x1b[?1l")
	}
	if m.keypad {
		out.WriteString("\x1b>")
	}
	if m.modifyOtherKeys {
		out.WriteString("\x1b[>4m")
	}
	if m.keyboardPushes > 0 {
		fmt.Fprintf(&out, "\x1b[<%du", m.keyboardPushes)
	}
	return out.String()
}
