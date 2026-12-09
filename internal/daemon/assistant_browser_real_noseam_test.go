//go:build linux && !meltora_realchromium

package daemon

import (
	"net/http/httptest"
	"testing"
)

func realSentinelSessions(t *testing.T, _ *Daemon, _ string, _ *httptest.Server) assistantBrowserSessions {
	t.Helper()
	t.Skip("the real-Chromium daemon sentinel needs a test build with -tags meltora_realchromium; release builds never carry that tag")
	return nil
}
