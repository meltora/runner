//go:build meltora_realchromium

package assistantbrowser

import (
	"context"
	"io"
	"net"
	"testing"
)

func TestWithRealChromiumTestRoutesRoutesAPublicAnswerToTheLocalTarget(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		_, _ = io.WriteString(conn, "routed")
		_ = conn.Close()
	}()

	base := Config{ChromiumPath: "/opt/chromium/chrome", MaxSessions: 1}
	cfg, err := WithRealChromiumTestRoutes(base, map[string]string{"edge.example.com:443": listener.Addr().String()}, "pin")
	if err != nil {
		t.Fatal(err)
	}
	if base.network.resolve != nil || base.testCertificatePin != "" {
		t.Fatal("the seam changed the config it was given")
	}
	if cfg.testCertificatePin != "pin" || cfg.ChromiumPath != base.ChromiumPath || cfg.launch != nil {
		t.Fatalf("unexpected config %+v", cfg)
	}
	targets, err := verifiedTargets(context.Background(), cfg.network.resolve, "edge.example.com", "443")
	if err != nil || len(targets) != 1 {
		t.Fatalf("targets %v err %v", targets, err)
	}
	conn, err := cfg.network.dial(context.Background(), "tcp", targets[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	body, _ := io.ReadAll(conn)
	if string(body) != "routed" {
		t.Fatalf("dialed the wrong target: %q", body)
	}
	if _, err := cfg.network.resolve(context.Background(), "other.example.com"); err == nil {
		t.Fatal("an unrouted host resolved")
	}
	if _, err := cfg.network.dial(context.Background(), "tcp", "93.184.216.200:443"); err == nil {
		t.Fatal("an unrouted address was dialed")
	}
}

func TestWithRealChromiumTestRoutesRefusesMalformedRoutes(t *testing.T) {
	for name, routes := range map[string]map[string]string{
		"no routes":  {},
		"no port":    {"edge.example.com": "127.0.0.1:1"},
		"bad target": {"edge.example.com:443": "127.0.0.1"},
		"empty host": {":443": "127.0.0.1:1"},
		"literal ip": {"93.184.216.1:443": "127.0.0.1:1"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := WithRealChromiumTestRoutes(Config{}, routes, "pin"); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
