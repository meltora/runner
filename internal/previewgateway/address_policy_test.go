package previewgateway

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"testing"
)

func TestConnectRefusesEmbeddedSiteLocalAndZonedFormsUnderTheDefaultPolicy(t *testing.T) {
	for _, address := range []string{
		"::127.0.0.1",
		"::10.0.0.1",
		"::ffff:0:127.0.0.1",
		"fec0::1",
		"::ffff:93.184.216.34%eth0",
		"::ffff:10.0.0.1%eth0",
		"64:ff9b::808:808",
		"2002:808:808::1",
	} {
		t.Run(address, func(t *testing.T) {
			h := startGateway(t, Config{Allow: []string{"api.example.com"}}, echoServer(t), [][]netip.Addr{public(address)}, 0)
			if _, _, status := h.connect("api.example.com:443"); status != http.StatusForbidden {
				t.Fatalf("status = %d", status)
			}
			if len(h.dialer.Dialed()) != 0 {
				t.Fatalf("dialled %v", h.dialer.Dialed())
			}
			if !strings.Contains(h.logs.String(), "no public address") {
				t.Fatalf("logs = %s", h.logs.String())
			}
		})
	}
}

func TestConnectTunnelsToPublicIPv4AndIPv6UnderTheDefaultPolicy(t *testing.T) {
	for address, dialed := range map[string]string{
		"93.184.216.34":        "93.184.216.34:443",
		"::ffff:93.184.216.34": "93.184.216.34:443",
		"2606:4700::1111":      "[2606:4700::1111]:443",
	} {
		t.Run(address, func(t *testing.T) {
			h := startGateway(t, Config{Allow: []string{"api.example.com"}}, echoServer(t), [][]netip.Addr{public(address)}, 0)
			conn, reader, status := h.connect("api.example.com:443")
			if status != http.StatusOK {
				t.Fatalf("status = %d", status)
			}
			assertEcho(t, conn, reader, "client hello")
			if got := h.dialer.Dialed(); !slices.Equal(got, []string{dialed}) {
				t.Fatalf("dialed = %v", got)
			}
		})
	}
}
