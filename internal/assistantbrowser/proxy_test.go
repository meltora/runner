package assistantbrowser

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

type refusalLog struct {
	mu      sync.Mutex
	entries []v1.AssistantBrowserNetworkError
}

func (r *refusalLog) record(entry v1.AssistantBrowserNetworkError) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = append(r.entries, entry)
}

func (r *refusalLog) all() []v1.AssistantBrowserNetworkError {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]v1.AssistantBrowserNetworkError(nil), r.entries...)
}

func echoServer(t *testing.T) string {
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
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}()
		}
	}()
	return listener.Addr().String()
}

func startTestProxy(t *testing.T, routes map[string]string) (*Proxy, *refusalLog, *atomic.Int32) {
	t.Helper()
	network := publicTestNetwork(routes)
	log := &refusalLog{}
	proxy, err := startProxy(testPolicy(t), network.seam(), log.record)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proxy.Close() })
	return proxy, log, &network.dialCount
}

func publicTestNetwork(routes map[string]string) *scriptedNetwork {
	network := newScriptedNetwork()
	index := 0
	for address, target := range routes {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			continue
		}
		index++
		public := netip.AddrFrom4([4]byte{93, 184, 216, byte(index)})
		network.answer(host, public.String())
		network.route(net.JoinHostPort(public.String(), port), target)
	}
	return network
}

func sendProxyRequest(t *testing.T, proxy *Proxy, request string) (net.Conn, *bufio.Reader, *http.Response) {
	t.Helper()
	conn, err := net.Dial("tcp", proxy.Addr())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(conn, request); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatal(err)
	}
	return conn, reader, response
}

func TestProxyListensOnLoopbackOnly(t *testing.T) {
	proxy, _, _ := startTestProxy(t, nil)
	host, _, err := net.SplitHostPort(proxy.Addr())
	if err != nil || host != "127.0.0.1" {
		t.Fatalf("addr %q", proxy.Addr())
	}
}

func TestProxyTunnelsAnAllowedConnect(t *testing.T) {
	target := echoServer(t)
	proxy, log, _ := startTestProxy(t, map[string]string{"cdn.assets.test:443": target})
	conn, reader, response := sendProxyRequest(t, proxy, "CONNECT cdn.assets.test:443 HTTP/1.1\r\nHost: cdn.assets.test:443\r\n\r\n")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status %d", response.StatusCode)
	}
	if _, err := io.WriteString(conn, "ping"); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 4)
	if _, err := io.ReadFull(reader, buffer); err != nil || string(buffer) != "ping" {
		t.Fatalf("echo %q %v", buffer, err)
	}
	if len(log.all()) != 0 {
		t.Fatalf("refusals %+v", log.all())
	}
}

func TestProxyRefusesDisallowedTargetsWithoutDialing(t *testing.T) {
	cases := []struct {
		request string
		want    v1.AssistantBrowserNetworkError
	}{
		{"CONNECT blocked.example:443 HTTP/1.1\r\nHost: blocked.example:443\r\n\r\n", v1.AssistantBrowserNetworkError{Method: "CONNECT", Host: "blocked.example", Path: "", ErrorCode: "blocked_by_policy"}},
		{"CONNECT edge.preview.test:80 HTTP/1.1\r\nHost: edge.preview.test:80\r\n\r\n", v1.AssistantBrowserNetworkError{Method: "CONNECT", Host: "edge.preview.test", Path: "", ErrorCode: "blocked_by_policy"}},
		{"CONNECT 127.0.0.1:443 HTTP/1.1\r\nHost: 127.0.0.1:443\r\n\r\n", v1.AssistantBrowserNetworkError{Method: "CONNECT", Host: "127.0.0.1", Path: "", ErrorCode: "blocked_by_policy"}},
		{"GET http://edge.preview.test/img.png?secret=1 HTTP/1.1\r\nHost: edge.preview.test\r\n\r\n", v1.AssistantBrowserNetworkError{Method: "GET", Host: "edge.preview.test", Path: "/img.png", ErrorCode: "blocked_by_policy"}},
		{"POST http://blocked.example/ HTTP/1.1\r\nHost: blocked.example\r\nContent-Length: 0\r\n\r\n", v1.AssistantBrowserNetworkError{Method: "POST", Host: "blocked.example", Path: "/", ErrorCode: "blocked_by_policy"}},
	}
	for _, tc := range cases {
		proxy, log, dials := startTestProxy(t, map[string]string{"blocked.example:443": echoServer(t)})
		_, _, response := sendProxyRequest(t, proxy, tc.request)
		if response.StatusCode != http.StatusForbidden {
			t.Fatalf("%q: status %d", tc.request, response.StatusCode)
		}
		if dials.Load() != 0 {
			t.Fatalf("%q dialed", tc.request)
		}
		entries := log.all()
		if len(entries) != 1 || entries[0] != tc.want {
			t.Fatalf("%q: refusals %+v", tc.request, entries)
		}
	}
}

func TestProxyRecordsAnUnreadableRequestWithoutEchoingIt(t *testing.T) {
	proxy, log, dials := startTestProxy(t, nil)
	conn, err := net.Dial("tcp", proxy.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	_, _ = io.WriteString(conn, "garbage\r\n\r\n")
	body, _ := io.ReadAll(conn)
	if strings.Contains(string(body), "garbage") || dials.Load() != 0 {
		t.Fatalf("response %q dials %d", body, dials.Load())
	}
	if len(log.all()) != 0 {
		t.Fatalf("refusals %+v", log.all())
	}
}

func TestProxyCloseEndsActiveTunnels(t *testing.T) {
	target := echoServer(t)
	proxy, _, _ := startTestProxy(t, map[string]string{"edge.preview.test:443": target})
	conn, reader, response := sendProxyRequest(t, proxy, "CONNECT edge.preview.test:443 HTTP/1.1\r\nHost: edge.preview.test:443\r\n\r\n")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status %d", response.StatusCode)
	}
	if err := proxy.Close(); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := reader.ReadByte(); err == nil {
		t.Fatal("tunnel still open")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("tunnel not closed by proxy close")
	}
	if _, err := net.Dial("tcp", proxy.Addr()); err == nil {
		t.Fatal("listener still accepting")
	}
}
