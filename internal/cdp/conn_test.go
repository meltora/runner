package cdp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/example/app-runner/internal/cdp"
	"github.com/example/app-runner/internal/cdp/cdptest"
)

func TestCallRoundTripsOverTheNULDelimitedPipe(t *testing.T) {
	peer := cdptest.NewPeer(t)
	peer.Handle(func(request cdptest.Request) (any, int) {
		if request.Method != "Browser.getVersion" || request.SessionID != "" {
			t.Errorf("unexpected request %+v", request)
		}
		return map[string]string{"product": "HeadlessChrome/131.0.6778.85"}, 0
	})
	conn := cdp.NewConn(peer.Reader(), peer.Writer(), nil)
	defer conn.Close()
	var result struct {
		Product string `json:"product"`
	}
	if err := conn.Call(context.Background(), "", "Browser.getVersion", nil, &result); err != nil {
		t.Fatal(err)
	}
	if result.Product != "HeadlessChrome/131.0.6778.85" {
		t.Fatalf("result %+v", result)
	}
	raw := peer.RawRequests()
	if len(raw) != 1 || !json.Valid(raw[0]) || bytes.Contains(raw[0], []byte("sessionId")) || bytes.Contains(raw[0], []byte("params")) {
		t.Fatalf("raw requests %q", raw)
	}
}

func TestCallCarriesTheSessionAndParams(t *testing.T) {
	peer := cdptest.NewPeer(t)
	peer.Handle(func(request cdptest.Request) (any, int) { return struct{}{}, 0 })
	conn := cdp.NewConn(peer.Reader(), peer.Writer(), nil)
	defer conn.Close()
	if err := conn.Call(context.Background(), "S1", "Page.navigate", map[string]string{"url": "https://edge.example.com/"}, nil); err != nil {
		t.Fatal(err)
	}
	requests := peer.Requests()
	if len(requests) != 1 || requests[0].SessionID != "S1" || !strings.Contains(string(requests[0].Params), "edge.example.com") {
		t.Fatalf("requests %+v", requests)
	}
}

func TestCallRefusesMethodsOutsideTheAllowList(t *testing.T) {
	peer := cdptest.NewPeer(t)
	conn := cdp.NewConn(peer.Reader(), peer.Writer(), nil)
	defer conn.Close()
	for _, method := range []string{"Runtime.evaluate", "Network.getCookies", "Storage.getCookies", "Page.addScriptToEvaluateOnNewDocument", "Runtime.runIfWaitingForDebugger", "Target.exposeDevToolsProtocol", "Browser.grantPermissions", "Fetch.fulfillRequest", ""} {
		if err := conn.Call(context.Background(), "", method, nil, nil); !errors.Is(err, cdp.ErrMethodNotAllowed) {
			t.Fatalf("%q: err %v", method, err)
		}
	}
	if len(peer.RawRequests()) != 0 {
		t.Fatalf("a refused method reached the peer")
	}
}

func TestAllowedMethodsAreExactlyTheContractList(t *testing.T) {
	want := []string{
		"Accessibility.getFullAXTree",
		"Browser.close", "Browser.getVersion", "Browser.resetPermissions", "Browser.setDownloadBehavior",
		"DOM.describeNode", "DOM.focus", "DOM.getBoxModel", "DOM.resolveNode", "DOM.scrollIntoViewIfNeeded",
		"Emulation.setDeviceMetricsOverride",
		"Fetch.continueRequest", "Fetch.enable", "Fetch.failRequest",
		"Input.dispatchKeyEvent", "Input.dispatchMouseEvent", "Input.insertText",
		"Log.enable", "Network.enable",
		"Page.captureScreenshot", "Page.enable", "Page.getLayoutMetrics", "Page.handleJavaScriptDialog", "Page.navigate", "Page.setDownloadBehavior", "Page.setLifecycleEventsEnabled",
		"Runtime.callFunctionOn", "Runtime.enable",
		"Target.attachToTarget", "Target.closeTarget", "Target.createTarget", "Target.setAutoAttach", "Target.setDiscoverTargets",
	}
	got := cdp.AllowedMethods()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("allowed methods\n got %v\nwant %v", got, want)
	}
}

func TestErrorResponsesCarryOnlyTheCode(t *testing.T) {
	peer := cdptest.NewPeer(t)
	peer.HandleRaw(func(request cdptest.Request) []byte {
		return []byte(`{"id":` + jsonNumber(request.ID) + `,"error":{"code":-32000,"message":"secret-token-sentinel"}}`)
	})
	conn := cdp.NewConn(peer.Reader(), peer.Writer(), nil)
	defer conn.Close()
	err := conn.Call(context.Background(), "", "Page.enable", nil, nil)
	var protocolErr *cdp.Error
	if !errors.As(err, &protocolErr) || protocolErr.Code != -32000 {
		t.Fatalf("err %v", err)
	}
	if strings.Contains(err.Error(), "sentinel") {
		t.Fatalf("error text echoes the peer message: %v", err)
	}
}

func TestEventsAreDeliveredInOrderOffTheReadLoop(t *testing.T) {
	peer := cdptest.NewPeer(t)
	peer.Handle(func(request cdptest.Request) (any, int) { return struct{}{}, 0 })
	received := make(chan cdp.Event, 8)
	var conn *cdp.Conn
	conn = cdp.NewConn(peer.Reader(), peer.Writer(), func(event cdp.Event) {
		if event.Method == "Page.frameNavigated" {
			if err := conn.Call(context.Background(), event.SessionID, "Page.enable", nil, nil); err != nil {
				t.Errorf("call from an event handler: %v", err)
			}
		}
		received <- event
	})
	defer conn.Close()
	peer.Emit("S1", "Page.frameNavigated", map[string]any{"frame": map[string]string{"id": "F"}})
	peer.Emit("", "Target.targetCreated", map[string]any{"targetInfo": map[string]string{"targetId": "T"}})
	first := receive(t, received)
	second := receive(t, received)
	if first.Method != "Page.frameNavigated" || first.SessionID != "S1" || second.Method != "Target.targetCreated" || second.SessionID != "" {
		t.Fatalf("events %+v %+v", first, second)
	}
	if !strings.Contains(string(second.Params), `"targetId":"T"`) {
		t.Fatalf("params %s", second.Params)
	}
}

func TestAnIncomingMessageOverTheLimitClosesTheConnection(t *testing.T) {
	peer := cdptest.NewPeer(t)
	conn := cdp.NewConn(peer.Reader(), peer.Writer(), nil)
	defer conn.Close()
	go peer.WriteRaw(bytes.Repeat([]byte("a"), cdp.MaxMessageBytes+1))
	select {
	case <-conn.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("connection still open after an oversized message")
	}
	if !errors.Is(conn.Err(), cdp.ErrMessageTooLarge) {
		t.Fatalf("err %v", conn.Err())
	}
	if err := conn.Call(context.Background(), "", "Page.enable", nil, nil); !errors.Is(err, cdp.ErrMessageTooLarge) {
		t.Fatalf("call after failure: %v", err)
	}
}

func TestAMessageAtTheLimitIsAccepted(t *testing.T) {
	peer := cdptest.NewPeer(t)
	received := make(chan cdp.Event, 1)
	conn := cdp.NewConn(peer.Reader(), peer.Writer(), func(event cdp.Event) { received <- event })
	defer conn.Close()
	head := []byte(`{"method":"Log.entryAdded","params":{"text":"`)
	tail := []byte(`"}}`)
	body := append(append(head, bytes.Repeat([]byte("a"), cdp.MaxMessageBytes-len(head)-len(tail))...), tail...)
	go peer.WriteRaw(append(body, 0))
	event := receive(t, received)
	if event.Method != "Log.entryAdded" || len(event.Params) < cdp.MaxMessageBytes-len(head) {
		t.Fatalf("event %s with %d bytes", event.Method, len(event.Params))
	}
}

func TestAnOutgoingMessageOverTheLimitIsRefused(t *testing.T) {
	peer := cdptest.NewPeer(t)
	conn := cdp.NewConn(peer.Reader(), peer.Writer(), nil)
	defer conn.Close()
	err := conn.Call(context.Background(), "", "Input.insertText", map[string]string{"text": strings.Repeat("a", cdp.MaxMessageBytes)}, nil)
	if !errors.Is(err, cdp.ErrMessageTooLarge) {
		t.Fatalf("err %v", err)
	}
}

func TestMalformedMessagesCloseTheConnection(t *testing.T) {
	peer := cdptest.NewPeer(t)
	conn := cdp.NewConn(peer.Reader(), peer.Writer(), nil)
	defer conn.Close()
	go peer.WriteRaw([]byte("{not json\x00"))
	select {
	case <-conn.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("connection still open")
	}
	if !errors.Is(conn.Err(), cdp.ErrProtocol) {
		t.Fatalf("err %v", conn.Err())
	}
}

func TestPeerCloseFailsPendingCalls(t *testing.T) {
	peer := cdptest.NewPeer(t)
	started := make(chan struct{})
	peer.HandleRaw(func(cdptest.Request) []byte {
		close(started)
		return nil
	})
	conn := cdp.NewConn(peer.Reader(), peer.Writer(), nil)
	defer conn.Close()
	result := make(chan error, 1)
	go func() { result <- conn.Call(context.Background(), "", "Page.enable", nil, nil) }()
	<-started
	peer.Close()
	select {
	case err := <-result:
		if !errors.Is(err, cdp.ErrClosed) {
			t.Fatalf("err %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("pending call not failed")
	}
}

func TestCallHonoursTheContext(t *testing.T) {
	peer := cdptest.NewPeer(t)
	peer.HandleRaw(func(cdptest.Request) []byte { return nil })
	conn := cdp.NewConn(peer.Reader(), peer.Writer(), nil)
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := conn.Call(ctx, "", "Page.enable", nil, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err %v", err)
	}
}

func TestEventFloodClosesTheConnection(t *testing.T) {
	peer := cdptest.NewPeer(t)
	block := make(chan struct{})
	conn := cdp.NewConn(peer.Reader(), peer.Writer(), func(cdp.Event) { <-block })
	defer close(block)
	defer conn.Close()
	go func() {
		for range cdp.MaxQueuedEvents + 2 {
			if !peer.TryWriteRaw([]byte(`{"method":"Log.entryAdded","params":{}}` + "\x00")) {
				return
			}
		}
	}()
	select {
	case <-conn.Done():
	case <-time.After(20 * time.Second):
		t.Fatal("connection still open after an event flood")
	}
	if !errors.Is(conn.Err(), cdp.ErrEventOverflow) {
		t.Fatalf("err %v", conn.Err())
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	peer := cdptest.NewPeer(t)
	conn := cdp.NewConn(peer.Reader(), peer.Writer(), nil)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	if !errors.Is(conn.Err(), cdp.ErrClosed) {
		t.Fatalf("err %v", conn.Err())
	}
	var _ io.Closer = conn
}

func receive(t *testing.T, events <-chan cdp.Event) cdp.Event {
	t.Helper()
	select {
	case event := <-events:
		return event
	case <-time.After(10 * time.Second):
		t.Fatal("no event")
	}
	return cdp.Event{}
}

func jsonNumber(id int64) string {
	raw, _ := json.Marshal(id)
	return string(raw)
}
