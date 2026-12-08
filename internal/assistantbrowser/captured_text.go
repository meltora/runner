package assistantbrowser

import (
	"fmt"
	"strings"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/browsermask"
)

const captureMargin = 16 * 1024

type capturedText struct {
	text string
	cut  bool
}

func cleanText(text string) string {
	return strings.ReplaceAll(text, "\x00", " ")
}

func captureText(text string, limit int) capturedText {
	bound := limit + captureMargin
	if len(text) <= bound {
		return capturedText{text: text}
	}
	return capturedText{text: truncateUTF8(text, bound), cut: true}
}

func (c capturedText) report(result *browsermask.Result, limit int) (string, bool, bool) {
	mask := result.Section
	if c.cut {
		mask = result.PrefixSection
	}
	masked, ok := mask(c.text)
	if !ok {
		return "", true, false
	}
	if len(masked) > limit {
		return truncateUTF8(masked, limit), true, true
	}
	return masked, c.cut, true
}

func reportPath(result *browsermask.Result, path capturedText) string {
	text, _, _ := path.report(result, v1.AssistantBrowserMaxPathBytes)
	return protocolPath(text)
}

func protocolPath(path string) string {
	if !strings.HasPrefix(path, "/") {
		return "/"
	}
	var builder strings.Builder
	builder.WriteByte('/')
	for _, r := range strings.TrimLeft(path, "/") {
		switch {
		case r == '\\' || r == '#' || r <= 0x1f || r == 0x7f:
			fmt.Fprintf(&builder, "%%%02X", r)
		default:
			builder.WriteRune(r)
		}
	}
	return truncateUTF8(builder.String(), v1.AssistantBrowserMaxPathBytes)
}
