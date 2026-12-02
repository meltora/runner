package jobproxy

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func fakeProxy(t *testing.T, allowed map[string]bool) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				request, err := http.ReadRequest(bufio.NewReader(conn))
				if err != nil {
					return
				}
				if request.Method == http.MethodConnect && allowed[request.Host] {
					_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
					return
				}
				_, _ = io.WriteString(conn, "HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n")
			}()
		}
	}()
	return listener.Addr().String()
}

func TestProbePassesWhenOnlyTheProviderHostIsReachable(t *testing.T) {
	proxy := fakeProxy(t, map[string]bool{"api.anthropic.com:443": true})
	if err := Probe(context.Background(), proxy, "api.anthropic.com", "registry.npmjs.org"); err != nil {
		t.Fatal(err)
	}
}

func TestProbeFailsWhenTheProviderHostIsRefused(t *testing.T) {
	proxy := fakeProxy(t, map[string]bool{})
	err := Probe(context.Background(), proxy, "api.anthropic.com", "registry.npmjs.org")
	if err == nil || !strings.Contains(err.Error(), "api.anthropic.com") || !strings.Contains(err.Error(), "403") {
		t.Fatalf("err = %v", err)
	}
}

func TestProbeFailsWhenABlockedHostIsReachable(t *testing.T) {
	proxy := fakeProxy(t, map[string]bool{"api.anthropic.com:443": true, "registry.npmjs.org:443": true})
	err := Probe(context.Background(), proxy, "api.anthropic.com", "registry.npmjs.org")
	if err == nil || !strings.Contains(err.Error(), "registry.npmjs.org") {
		t.Fatalf("err = %v", err)
	}
}

func TestProbeGivesUpWhenTheProxyNeverAnswers(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if err := Probe(ctx, address, "api.anthropic.com", "registry.npmjs.org"); err == nil {
		t.Fatal("probe passed without a proxy")
	}
}
