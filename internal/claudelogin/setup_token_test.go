package claudelogin

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

const fakeOAuthURL = "https://claude.ai/oauth/authorize?code=true&client_id=fake-client&response_type=code&scope=user%3Ainference&state=fake-state"

func wrapped(token string, width int, colourEachLine bool) string {
	var lines []string
	for len(token) > width {
		lines = append(lines, token[:width])
		token = token[width:]
	}
	lines = append(lines, token)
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

func inkStream(token string, width int, colourEachLine bool) (stream []byte, beforeMarker int) {
	screen := inkSignInScreen()
	frame := inkTokenFrame(token, width, colourEachLine)
	all := screen + frame + frame + "\x1b[?25h"
	return []byte(all), strings.Index(all, "Long-lived authentication token created")
}

func feed(t *testing.T, capture *SetupTokenCapture, stream []byte, size int) {
	t.Helper()
	for start := 0; start < len(stream); start += size {
		end := min(start+size, len(stream))
		if n, err := capture.Write(stream[start:end]); err != nil || n != end-start {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
	capture.Flush()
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
			stream, beforeMarker := inkStream(fakeLongLivedToken, layout.width, layout.colour)
			if layout.width == 80 && !strings.Contains(string(stream), fakeLongLivedToken[:80]+"\x1b[39m\r\n") && !strings.Contains(string(stream), fakeLongLivedToken[:80]+"\r\n") {
				t.Fatal("the width 80 stream does not split the token")
			}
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
				if !bytes.Equal(forwarded.Bytes(), stream[:beforeMarker]) {
					t.Fatalf("size %d: forwarded %q, want everything before the marker", size, forwarded.Bytes())
				}
				assertNoTokenMaterial(t, forwarded.Bytes(), fakeLongLivedToken)
			}
		})
	}
}

func TestSetupTokenCaptureForwardsScreenOutputAtOnce(t *testing.T) {
	t.Parallel()
	var forwarded bytes.Buffer
	capture := NewSetupTokenCapture(&forwarded)
	screen := inkSignInScreen()
	if _, err := capture.Write([]byte(screen)); err != nil {
		t.Fatal(err)
	}
	if forwarded.String() != screen {
		t.Fatalf("forwarded %q, want the whole screen without waiting", forwarded.String())
	}
	if _, err := capture.Write([]byte("abc Long-li")); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(forwarded.String(), "abc ") {
		t.Fatalf("forwarded %q", forwarded.String())
	}
	if _, err := capture.Write([]byte("ne")); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(forwarded.String(), "abc Long-line") {
		t.Fatalf("a held prefix was not released: %q", forwarded.String())
	}
}

func TestSetupTokenCaptureHidesAnSkAntRunBeforeTheMarker(t *testing.T) {
	t.Parallel()
	stream := []byte(inkSignInScreen() + "\r\nyour token: \x1b[33m" + wrapped(fakeLongLivedToken, 40, true) + "\r\nmore text after it\r\n")
	for _, size := range chunkSizes() {
		var forwarded bytes.Buffer
		capture := NewSetupTokenCapture(&forwarded)
		feed(t, capture, stream, size)
		assertNoTokenMaterial(t, forwarded.Bytes(), fakeLongLivedToken)
		if !bytes.HasSuffix(forwarded.Bytes(), []byte("[hidden]")) || !bytes.Contains(forwarded.Bytes(), []byte("Paste code here")) {
			t.Fatalf("size %d: forwarded %q", size, forwarded.Bytes())
		}
		if _, err := capture.Token(); !errors.Is(err, ErrSetupTokenNotShown) {
			t.Fatalf("size %d: Token err = %v", size, err)
		}
	}
}

func TestSetupTokenCaptureFailures(t *testing.T) {
	t.Parallel()
	frameWith := func(token string) string {
		return inkSignInScreen() + inkTokenFrame(token, 80, false)
	}
	for name, test := range map[string]struct {
		stream string
		want   error
	}{
		"no marker":              {inkSignInScreen() + "\r\nOAuth error: request failed\r\n", ErrSetupTokenNotShown},
		"marker without a token": {inkSignInScreen() + "\x1b[32m✓ Long-lived authentication token created\x1b[39m\r\n", ErrSetupTokenNotShown},
		"no store line":          {inkSignInScreen() + "✓ Long-lived authentication token created\r\nYour OAuth token (valid for 1 year):\r\n" + fakeLongLivedToken + "\r\n", ErrSetupTokenNotShown},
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

func TestSetupTokenCaptureBoundsWhatItCollects(t *testing.T) {
	t.Parallel()
	capture := NewSetupTokenCapture(&bytes.Buffer{})
	if _, err := capture.Write([]byte("✓ Long-lived authentication token created\r\n")); err != nil {
		t.Fatal(err)
	}
	noise := bytes.Repeat([]byte("\x1b[2K"), 1<<16)
	for range 8 {
		if _, err := capture.Write(noise); err != nil {
			t.Fatal(err)
		}
	}
	if len(capture.collected) > maxSetupTokenCollected {
		t.Fatalf("collected %d bytes", len(capture.collected))
	}
}

func TestStripTerminalControls(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"\x1b[33mabc\x1b[39m":                   "abc",
		"a\r\nb":                                "a\n\nb",
		"\x1b]8;;https://x\x07link\x1b]8;;\x07": "link",
		"\x1b]0;title\x1b\\after":               "after",
		"\x1b7saved\x1b8":                       "saved",
		"\x1b(Bcharset":                         "charset",
		"tab\there\x00\x7f":                     "tab here",
		"✓ ok":                                  "✓ ok",
		"cut\x1b[":                              "cut",
	} {
		if got := string(StripTerminalControls([]byte(in))); got != want {
			t.Fatalf("StripTerminalControls(%q) = %q, want %q", in, got, want)
		}
	}
}
