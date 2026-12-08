package assistantbrowser

import (
	"bufio"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestBlockedWebSocketsAreReported(t *testing.T) {
	h := newHarness(t, nil)
	browser := h.openAndLand(testSessionID)
	browser.emit("S1", "Network.webSocketCreated", map[string]any{"requestId": "w1", "url": "wss://edge.preview.test/live"})
	browser.emit("S1", "Network.webSocketCreated", map[string]any{"requestId": "w2", "url": "wss://socket.elsewhere.test/live?k=v"})
	session := h.manager.session(testSessionID)
	waitFor(t, "websocket report", func() bool { return len(session.observations.networkErrors()) == 1 })
	reported := session.observations.networkErrors()[0]
	if reported.Method != "GET" || reported.Host != "socket.elsewhere.test" || reported.Path != "/live?k=v" || reported.ErrorCode != "blocked_by_policy" {
		t.Fatalf("reported %+v", reported)
	}
	time.Sleep(50 * time.Millisecond)
	if count := len(session.observations.networkErrors()); count != 1 {
		t.Fatalf("allowed websocket reported: %d", count)
	}
}

func TestProxyRefusalsAreNotPageNetworkErrors(t *testing.T) {
	h := newHarness(t, nil)
	h.openAndLand(testSessionID)
	spec := h.engine.spec(0)
	conn, err := net.Dial("tcp", spec.ProxyAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("CONNECT update.browser-vendor.test:443 HTTP/1.1\r\nHost: update.browser-vendor.test:443\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d", response.StatusCode)
	}
	if errors := h.manager.session(testSessionID).observations.networkErrors(); len(errors) != 0 {
		t.Fatalf("browser background refusal reported as a page error: %+v", errors)
	}
}
