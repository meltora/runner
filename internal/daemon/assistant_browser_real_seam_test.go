//go:build linux && meltora_realchromium

package daemon

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"net/http/httptest"
	"testing"

	"github.com/example/app-runner/internal/assistantbrowser"
)

func realSentinelSessions(t *testing.T, d *Daemon, tempRoot string, server *httptest.Server) assistantBrowserSessions {
	t.Helper()
	certificate, err := x509.ParseCertificate(server.TLS.Certificates[0].Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(certificate.RawSubjectPublicKeyInfo)
	mc := assistantBrowserManagerConfig(d.cfg, tempRoot, d.logger, d.emitAssistantBrowserEvent)
	if _, err := assistantbrowser.SweepProfiles(mc.ProfileRoot, tempRoot); err != nil {
		t.Fatal(err)
	}
	routed, err := assistantbrowser.WithRealChromiumTestRoutes(mc, map[string]string{"edge.example.com:443": server.Listener.Addr().String()}, base64.StdEncoding.EncodeToString(digest[:]))
	if err != nil {
		t.Fatal(err)
	}
	return assistantbrowser.NewManager(routed)
}
