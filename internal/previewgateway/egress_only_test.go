package previewgateway

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"testing"
	"time"
)

func startEgressOnlyGateway(t *testing.T, target string, answers [][]netip.Addr) *gatewayHarness {
	t.Helper()
	loopback := netip.MustParseAddr("127.0.0.1")
	h := &gatewayHarness{
		t: t, resolver: &recordingResolver{answers: answers}, dialer: &redirectDialer{target: target}, logs: &lockedBuffer{},
	}
	g, err := newGateway(Config{
		EgressListen: "127.0.0.1:0", Allow: []string{"api.example.com"}, EgressSources: loopbackSources, ConnectOnly: true,
		AllowAddress: func(address netip.Addr) bool { return address == loopback },
	}, h.resolver, h.dialer, slog.New(slog.NewTextHandler(h.logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	egress := listen(t)
	h.egress = egress.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- g.serve(ctx, nil, egress) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("serve: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("gateway did not stop")
		}
	})
	return h
}

func TestEgressOnlyGatewayTunnelsWithoutAnIngressListener(t *testing.T) {
	loopback := netip.MustParseAddr("127.0.0.1")
	h := startEgressOnlyGateway(t, echoServer(t), [][]netip.Addr{{loopback}})
	conn, reader, status := h.connect("api.example.com:443")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	assertEcho(t, conn, reader, "client hello")
	if _, _, status := h.connect("registry.npmjs.org:443"); status != http.StatusForbidden {
		t.Fatalf("unlisted host status = %d", status)
	}
}

func TestConnectOnlyGatewayRefusesPlainHTTP(t *testing.T) {
	loopback := netip.MustParseAddr("127.0.0.1")
	h := startEgressOnlyGateway(t, echoServer(t), [][]netip.Addr{{loopback}})
	response := proxyRequest(t, h.egress, "GET http://api.example.com/ HTTP/1.1\r\nHost: api.example.com\r\n\r\n")
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", response.StatusCode)
	}
	if calls := h.resolver.Calls(); len(calls) != 0 {
		t.Fatalf("lookups = %v", calls)
	}
}

func TestNewGatewayValidatesEgressOnlyConfig(t *testing.T) {
	resolver := resolverFunc(func(context.Context, string, string) ([]netip.Addr, error) { return nil, nil })
	dialer := &redirectDialer{}
	if _, err := newGateway(Config{EgressListen: ":3128", Allow: []string{"a.example.com"}, EgressSources: loopbackSources, ConnectOnly: true}, resolver, dialer, nil); err != nil {
		t.Fatalf("egress-only config rejected: %v", err)
	}
	for name, cfg := range map[string]Config{
		"nothing":                   {},
		"connect only, no egress":   {IngressListen: ":8080", IngressTarget: "app:1", ConnectOnly: true},
		"ingress target, no listen": {IngressTarget: "app:1", EgressListen: ":3128", EgressSources: loopbackSources},
		"ingress listen, no target": {IngressListen: ":8080", EgressListen: ":3128", EgressSources: loopbackSources},
	} {
		if _, err := newGateway(cfg, resolver, dialer, nil); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}
