package claudelogin

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
)

const fakeOAuthURL = "https://claude.ai/oauth/authorize?code=true&client_id=fake-client&response_type=code&scope=user%3Ainference&state=fake-state"

func split(text string, width int) []string {
	var rows []string
	for len(text) > width {
		rows = append(rows, text[:width])
		text = text[width:]
	}
	return append(rows, text)
}

func wrapped(token string, width int, colourEachLine bool) string {
	lines := split(token, width)
	if colourEachLine {
		for index := range lines {
			lines[index] = "\x1b[33m" + lines[index] + "\x1b[39m"
		}
		return strings.Join(lines, "\r\n")
	}
	return "\x1b[33m" + strings.Join(lines, "\r\n") + "\x1b[39m"
}

func inkSignInScreen() string {
	return "\x1b[?25l\x1b[2K\x1b[1A\x1b[2K\x1b[G" +
		"\x1b[1mWelcome to Claude Code\x1b[22m\r\n\r\n" +
		"Browser didn't open? Use the url below to sign in (c to copy)\r\n\r\n" +
		"\x1b]8;;" + fakeOAuthURL + "\x07" + fakeOAuthURL + "\x1b]8;;\x07\r\n\r\n" +
		"Paste code here if prompted > "
}

func inkTokenFrame(token string, width int, colourEachLine bool) string {
	return "\x1b[2K\x1b[1A\x1b[2K\x1b[1A\x1b[2K\x1b[G" +
		"\r\n\x1b[32m✓ Long-lived authentication token created\x1b[39m\r\n\r\n" +
		"Your OAuth token (valid for 1 year):\r\n\r\n" +
		wrapped(token, width, colourEachLine) + "\r\n\r\n" +
		"\x1b[2mStore this token securely. You won't be able to see it again.\x1b[22m\r\n\r\n" +
		"\x1b[2mUse this token by setting: export CLAUDE_CODE_OAUTH_TOKEN=<token>\x1b[22m\r\n\r\n" +
		"\x1b[2mYou can revoke it later at \x1b]8;;https://claude.ai/settings\x07https://claude.ai/settings\x1b]8;;\x07\x1b[22m\r\n"
}

func inkStream(token string, width int, colourEachLine bool) (stream []byte, frameStart int) {
	screen := inkSignInScreen()
	frame := inkTokenFrame(token, width, colourEachLine)
	return []byte(screen + frame + frame + "\x1b[?25h"), len(screen)
}

func columnMoves(line string) string {
	var out strings.Builder
	column := 1
	for index, word := range strings.Split(line, " ") {
		if index > 0 {
			column++
		}
		if word != "" {
			fmt.Fprintf(&out, "\x1b[%dG%s", column, word)
		}
		column += len([]rune(word))
	}
	return out.String()
}

type tokenRowStyle func(row string) string

func contiguousRow(row string) string {
	return "\x1b[38;2;255;193;7m" + row + "\x1b[39m"
}

func piecesRow(row string) string {
	var out strings.Builder
	for start := 0; start < len(row); start += 7 {
		fmt.Fprintf(&out, "\x1b[%dG\x1b[38;2;255;193;7m%s\x1b[39m", start+1, row[start:min(start+7, len(row))])
	}
	return out.String()
}

func tailFirstRow(row string) string {
	half := len(row) / 2
	return fmt.Sprintf("\x1b[%dG%s\x1b[1G%s", half+1, row[half:], row[:half])
}

func rendererSignInScreen() (string, int) {
	lines := []string{
		columnMoves(" Welcome to Claude Code"),
		"",
		columnMoves(" Browser didn't open? Use the url below to sign in (c to copy)"),
		"",
	}
	for _, row := range split(fakeOAuthURL, 80) {
		lines = append(lines, "\x1b]8;id=fake1;"+fakeOAuthURL+"\x07"+row+"\x1b]8;;\x07")
	}
	lines = append(lines, "", "\x1b[7m"+columnMoves(" Paste code here if prompted >")+"\x1b[27m")
	screen := "\x1b[>4;2m\x1b[>5u\x1b[?2004h\x1b[?1004h\x1b[?2026h\x1b[?25l" +
		strings.Join(lines, "\r\n") +
		"\x1b[?2026l\x1b7\x1b[r\x1b8\x1b[?2026h\r\x1b[1C\x1b[1A\x1b[1B\x1b[31G\x1b[?2026l"
	return screen, len(lines)
}

func rendererTokenFrame(token string, width int, style tokenRowStyle, signInRows int) string {
	lines := []string{
		"",
		"\x1b[38;2;78;186;101m" + columnMoves("✓ Long-lived authentication token created") + "\x1b[39m",
		"",
		columnMoves("Your OAuth token (valid for 1 year):"),
		"",
	}
	for _, row := range split(token, width) {
		lines = append(lines, style(row))
	}
	lines = append(lines,
		"",
		"\x1b[2m"+columnMoves("Store this token securely. You won't be able to see it again.")+"\x1b[22m",
		"",
		"\x1b[2m"+columnMoves("Use this token by setting: export CLAUDE_CODE_OAUTH_TOKEN=<token>")+"\x1b[22m",
		"",
		"\x1b[2m"+columnMoves("You can revoke it later at")+"\x1b[28G\x1b]8;id=fake2;https://claude.ai/settings\x07https://claude.ai/settings\x1b]8;;\x07\x1b[22m",
	)
	var out strings.Builder
	fmt.Fprintf(&out, "\x1b[?2026h\x1b[%dA\r", signInRows-1)
	for index, line := range lines {
		if index > 0 {
			out.WriteString("\r\n")
		}
		out.WriteString("\x1b[2K" + line)
	}
	out.WriteString("\x1b[J\x1b[?2026l")
	return out.String()
}

func rendererStream(token string, width int, style tokenRowStyle) (stream []byte, frameStart int) {
	screen, rows := rendererSignInScreen()
	frame := rendererTokenFrame(token, width, style, rows)
	return []byte(screen + frame + "\x1b[?25h\x1b[?2004l\x1b[<u"), len(screen)
}

func feed(t *testing.T, capture *SetupTokenCapture, stream []byte, size int) {
	t.Helper()
	for start := 0; start < len(stream); start += size {
		end := min(start+size, len(stream))
		if n, err := capture.Write(stream[start:end]); err != nil || n != end-start {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
}

func chunkSizes() []int {
	sizes := []int{}
	for size := 1; size <= 97; size++ {
		sizes = append(sizes, size)
	}
	return append(sizes, 128, 256, 1000, 4096, 32*1024, 64*1024)
}

func assertNoTokenMaterial(t *testing.T, forwarded []byte, token string) {
	t.Helper()
	if bytes.Contains(forwarded, []byte("sk-ant-")) {
		t.Fatalf("forwarded an sk-ant- run: %q", forwarded)
	}
	for start := 0; start+12 <= len(token); start++ {
		if bytes.Contains(forwarded, []byte(token[start:start+12])) {
			t.Fatalf("forwarded part of the token at offset %d", start)
		}
	}
}

func assertCapturesTheToken(t *testing.T, stream []byte, frameStart int) {
	t.Helper()
	for _, size := range chunkSizes() {
		var forwarded bytes.Buffer
		capture := NewSetupTokenCapture(&forwarded)
		feed(t, capture, stream, size)
		token, err := capture.Token()
		if err != nil {
			t.Fatalf("size %d: Token: %v", size, err)
		}
		if token != fakeLongLivedToken {
			t.Fatalf("size %d: token = %q", size, token)
		}
		if !bytes.HasPrefix(forwarded.Bytes(), stream[:frameStart]) {
			t.Fatalf("size %d: forwarded %d bytes, want the stream's first %d bytes at least", size, forwarded.Len(), frameStart)
		}
		assertNoTokenMaterial(t, forwarded.Bytes(), fakeLongLivedToken)
	}
}

func TestSetupTokenCaptureReadsTheTokenFromTheRendererScreen(t *testing.T) {
	t.Parallel()
	for _, width := range []int{80, 40} {
		for name, style := range map[string]tokenRowStyle{
			"contiguous":        contiguousRow,
			"split by cursor":   piecesRow,
			"second half first": tailFirstRow,
		} {
			t.Run(fmt.Sprintf("%s width %d", name, width), func(t *testing.T) {
				t.Parallel()
				stream, frameStart := rendererStream(fakeLongLivedToken, width, style)
				if bytes.Contains(stream, []byte("Long-lived authentication")) || bytes.Contains(stream, []byte("Store this token")) {
					t.Fatal("the renderer stream has literal spaces between words")
				}
				assertCapturesTheToken(t, stream, frameStart)
			})
		}
	}
}

func TestSetupTokenCaptureLeavesTheTerminalAsItFoundIt(t *testing.T) {
	t.Parallel()
	stream, _ := rendererStream(fakeLongLivedToken, 80, contiguousRow)
	var forwarded bytes.Buffer
	capture := NewSetupTokenCapture(&forwarded)
	feed(t, capture, stream, 4096)
	want := "\x1b[?2026l\x1b[0m\x1b[?25h\x1b[?2004l\x1b[?1004l\x1b[>4m\x1b[<1u\r\x1b[J"
	if !strings.HasSuffix(forwarded.String(), want) {
		t.Fatalf("forwarded ends with %q, want %q", forwarded.String()[max(forwarded.Len()-80, 0):], want)
	}
	signIn, _ := rendererSignInScreen()
	var plain bytes.Buffer
	capture = NewSetupTokenCapture(&plain)
	feed(t, capture, []byte(signIn+"\x1b[?25h\x1b[?2004l\x1b[?1004l\x1b[>4m\x1b[<u\r\n"+columnMoves("your token:")+" sk-ant-"), 4096)
	if !strings.HasSuffix(plain.String(), "your\x1b[6Gtoken: sk-ant\x1b[0m[hidden]") {
		t.Fatalf("forwarded %q", plain.String())
	}
}

func wrapWords(text string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Split(text, " ") {
		switch {
		case line == "":
			line = word
		case len([]rune(line))+1+len([]rune(word)) <= width:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}
	return append(lines, line)
}

func narrowStream(token string, width int) []byte {
	signIn, rows := rendererSignInScreen()
	var lines []string
	add := func(text string) {
		for _, line := range wrapWords(text, width) {
			lines = append(lines, columnMoves(line))
		}
		lines = append(lines, "")
	}
	lines = append(lines, "")
	add("✓ Long-lived authentication token created")
	add("Your OAuth token (valid for 1 year):")
	for _, row := range split(token, width) {
		lines = append(lines, contiguousRow(row))
	}
	lines = append(lines, "")
	add("Store this token securely. You won't be able to see it again.")
	add("Use this token by setting: export CLAUDE_CODE_OAUTH_TOKEN=<token>")
	var out strings.Builder
	fmt.Fprintf(&out, "%s\x1b[?2026h\x1b[%dA\r", signIn, rows-1)
	for index, line := range lines {
		if index > 0 {
			out.WriteString("\r\n")
		}
		out.WriteString("\x1b[2K" + line)
	}
	out.WriteString("\x1b[J\x1b[?2026l")
	return []byte(out.String())
}

func TestSetupTokenCaptureReadsTheTokenOnANarrowTerminal(t *testing.T) {
	t.Parallel()
	signIn, _ := rendererSignInScreen()
	for _, width := range []int{36, 35, 30, 20, 12} {
		stream := narrowStream(fakeLongLivedToken, width)
		for _, size := range []int{1, 7, 4096} {
			var forwarded bytes.Buffer
			capture := NewSetupTokenCapture(&forwarded)
			feed(t, capture, stream, size)
			token, err := capture.Token()
			if err != nil || token != fakeLongLivedToken {
				t.Fatalf("width %d size %d: Token = %q, %v", width, size, token, err)
			}
			if !bytes.HasPrefix(forwarded.Bytes(), []byte(signIn)) {
				t.Fatalf("width %d size %d: the sign-in screen was not forwarded", width, size)
			}
			assertNoTokenMaterial(t, forwarded.Bytes(), fakeLongLivedToken)
		}
	}
}

func TestSetupTokenCaptureKeepsTheFrameWhenTheScrollbackIsCleared(t *testing.T) {
	t.Parallel()
	stream, _ := rendererStream(fakeLongLivedToken, 80, contiguousRow)
	capture := NewSetupTokenCapture(&bytes.Buffer{})
	feed(t, capture, append(stream, "\x1b[3J"...), 4096)
	if token, err := capture.Token(); err != nil || token != fakeLongLivedToken {
		t.Fatalf("Token = %q, %v", token, err)
	}
}

func TestSetupTokenCaptureRefusesTokenRowsThatDoNotLineUp(t *testing.T) {
	t.Parallel()
	signIn, rows := rendererSignInScreen()
	for name, style := range map[string]tokenRowStyle{
		"stale cells after the last row": func(row string) string {
			if len(row) == 40 {
				return row
			}
			return row + strings.Repeat("x", 50-len(row))
		},
		"a short middle row": func(row string) string {
			if len(row) == 40 && !strings.HasPrefix(row, "sk-ant-") {
				return row[:30]
			}
			return row
		},
		"no sk-ant- prefix": func(row string) string {
			return strings.Replace(row, "sk-ant-", "sk-xyz-", 1)
		},
		"punctuation": func(row string) string {
			return strings.Replace(row, "FAKE", "FA.E", 1)
		},
	} {
		stream := signIn + rendererTokenFrame(fakeLongLivedToken, 40, style, rows)
		capture := NewSetupTokenCapture(&bytes.Buffer{})
		feed(t, capture, []byte(stream), 4096)
		if token, err := capture.Token(); !errors.Is(err, ErrInvalidSetupToken) || token != "" {
			t.Fatalf("%s: Token = %q, %v", name, token, err)
		}
	}
}

func TestTerminalModesRestoreWhatWasTurnedOn(t *testing.T) {
	t.Parallel()
	screen := &terminalScreen{}
	screen.write([]byte("\x1b[?1049h\x1b[?1000h\x1b[?1006h\x1b[?1h\x1b=\x1b[?1002h\x1b[?1002l"))
	want := "\x1b[0m\x1b[?1049l\x1b[?1000l\x1b[?1006l\x1b[?1l\x1b>"
	if got := screen.modes.restore(); got != want {
		t.Fatalf("restore = %q, want %q", got, want)
	}
}

func TestSetupTokenCaptureFindsTheTokenAndForwardsNoneOfIt(t *testing.T) {
	t.Parallel()
	for _, layout := range []struct {
		name   string
		width  int
		colour bool
	}{
		{"width 80", 80, false},
		{"width 80 coloured per line", 80, true},
		{"width 200", 200, false},
		{"width 40", 40, true},
	} {
		t.Run(layout.name, func(t *testing.T) {
			t.Parallel()
			stream, frameStart := inkStream(fakeLongLivedToken, layout.width, layout.colour)
			assertCapturesTheToken(t, stream, frameStart)
		})
	}
}

func TestSetupTokenCaptureForwardsScreenOutputAtOnce(t *testing.T) {
	t.Parallel()
	rendered, _ := rendererSignInScreen()
	for _, screen := range []string{inkSignInScreen(), rendered} {
		var forwarded bytes.Buffer
		capture := NewSetupTokenCapture(&forwarded)
		if _, err := capture.Write([]byte(screen)); err != nil {
			t.Fatal(err)
		}
		if forwarded.String() != screen {
			t.Fatalf("forwarded %q, want the whole screen without waiting", forwarded.String())
		}
		if _, err := capture.Write([]byte("\r\nabc Long-li")); err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(forwarded.String(), "abc Long-li") {
			t.Fatalf("forwarded %q", forwarded.String())
		}
	}
}

func TestSetupTokenCaptureHidesAnSkAntRunBeforeTheMarker(t *testing.T) {
	t.Parallel()
	signIn, _ := rendererSignInScreen()
	for name, stream := range map[string][]byte{
		"literal":         []byte(inkSignInScreen() + "\r\nyour token: \x1b[33m" + wrapped(fakeLongLivedToken, 40, true) + "\r\nmore text after it\r\n"),
		"split by cursor": []byte(signIn + "\r\n" + columnMoves("your token:") + "\r\n" + piecesRow(fakeLongLivedToken[:80]) + "\r\n" + piecesRow(fakeLongLivedToken[80:]) + "\r\n"),
	} {
		for _, size := range chunkSizes() {
			var forwarded bytes.Buffer
			capture := NewSetupTokenCapture(&forwarded)
			feed(t, capture, stream, size)
			assertNoTokenMaterial(t, forwarded.Bytes(), fakeLongLivedToken)
			if !bytes.HasSuffix(forwarded.Bytes(), []byte("[hidden]")) || !bytes.Contains(forwarded.Bytes(), []byte("Paste")) {
				t.Fatalf("%s size %d: forwarded %q", name, size, forwarded.Bytes())
			}
			if _, err := capture.Token(); !errors.Is(err, ErrSetupTokenNotShown) {
				t.Fatalf("%s size %d: Token err = %v", name, size, err)
			}
		}
	}
}

func TestSetupTokenCaptureFailures(t *testing.T) {
	t.Parallel()
	signIn, rows := rendererSignInScreen()
	frameWith := func(token string) string {
		return signIn + rendererTokenFrame(token, 80, columnMoves, rows)
	}
	for name, test := range map[string]struct {
		stream string
		want   error
	}{
		"no marker":              {signIn + "\r\n" + columnMoves("OAuth error: request failed") + "\r\n", ErrSetupTokenNotShown},
		"marker without a token": {signIn + "\r\n" + columnMoves("✓ Long-lived authentication token created") + "\r\n", ErrSetupTokenNotShown},
		"no store line":          {signIn + "\r\n" + columnMoves("Your OAuth token (valid for 1 year):") + "\r\n" + fakeLongLivedToken + "\r\n", ErrSetupTokenNotShown},
		"empty token":            {frameWith(""), ErrInvalidSetupToken},
		"token with a space":     {frameWith("sk-ant-oat01-FAKE012345 6789abcdefghijklmnop"), ErrInvalidSetupToken},
		"token too long":         {frameWith("sk-ant-oat01-" + strings.Repeat("F", 4096)), ErrInvalidSetupToken},
		"token not ascii":        {frameWith("sk-ant-oat01-FAKEéabcdefghijklmnopqrst"), ErrInvalidSetupToken},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var forwarded bytes.Buffer
			capture := NewSetupTokenCapture(&forwarded)
			feed(t, capture, []byte(test.stream), 7)
			token, err := capture.Token()
			if !errors.Is(err, test.want) || token != "" {
				t.Fatalf("Token = %q, %v; want %v", token, err, test.want)
			}
			if strings.Contains(err.Error(), "sk-ant") || strings.Contains(err.Error(), "FAKE") {
				t.Fatalf("error carries a value: %v", err)
			}
			if bytes.Contains(forwarded.Bytes(), []byte("sk-ant-")) {
				t.Fatalf("forwarded %q", forwarded.Bytes())
			}
		})
	}
}

func TestSetupTokenCaptureBoundsWhatItKeeps(t *testing.T) {
	t.Parallel()
	capture := NewSetupTokenCapture(&bytes.Buffer{})
	if _, err := capture.Write([]byte(columnMoves("✓ Long-lived authentication token created") + "\r\n")); err != nil {
		t.Fatal(err)
	}
	noise := bytes.Repeat([]byte("\x1b[999999999;999999999Hx\x1b[999999999Bx\r\nxyz"), 1<<12)
	for range 8 {
		if _, err := capture.Write(noise); err != nil {
			t.Fatal(err)
		}
	}
	if capture.afterHiding > maxSetupTokenAfterHiding {
		t.Fatalf("processed %d bytes after hiding", capture.afterHiding)
	}
	if len(capture.screen.rows) > maxScreenRows {
		t.Fatalf("kept %d rows", len(capture.screen.rows))
	}
	for _, row := range capture.screen.rows {
		if len(row) > maxScreenColumns {
			t.Fatalf("kept a row of %d cells", len(row))
		}
	}
}

func TestScreenFollowsCursorControls(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"a\x1b[5Gb":                  "a   b",
		"abc\rX":                     "Xbc",
		"one\r\ntwo\x1b[1A\x1b[2GN":  "oNe\ntwo",
		"abcdef\x1b[3G\x1b[K":        "ab",
		"abcdef\x1b[3G\x1b[1K":       "   def",
		"abc\x1b[2K":                 "",
		"a\r\nb\r\nc\x1b[2A\r\x1b[J": "",
		"a\r\nb\x1b[1;1HZ":           "Z\nb",
		"\x1b]8;id=x;https://x\x07link\x1b]8;;\x07": "link",
		"\x1b]0;title\x1b\\after":                   "after",
		"ab\x1b7\x1b[r\x1b8c":                       "abc",
		"\x1b(Bcharset":                             "charset",
		"tab\there":                                 "tab     here",
		"✓ ok":                                      "✓ ok",
		"ab\x1b[1Dc":                                "ac",
		"a\x1b[3Cb":                                 "a   b",
		"\x1b[?2026h\x1b[>4;2mx\x1b[?2026l":         "x",
		"cut\x1b[":                                  "cut",
		"\x1b[\x18abc":                              "abc",
		"\x1b]0;\x1aabc":                            "abc",
		"a\x1b[999B\x1b[999Ab":                      "ab",
	} {
		screen := &terminalScreen{}
		screen.write([]byte(in))
		if got := strings.Join(screen.lines(), "\n"); got != want {
			t.Fatalf("screen(%q) = %q, want %q", in, got, want)
		}
	}
}
