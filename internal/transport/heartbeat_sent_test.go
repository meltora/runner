package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func TestHeartbeatSentIsNotCalledWhenTheHeartbeatWriteFails(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		if _, _, err := conn.Read(r.Context()); err != nil {
			return
		}
		ack := `{"version":1,"type":"hello_ack","id":"srv-1","sent_at":"2030-01-01T00:00:00Z","payload":{"accepted":true,"heartbeat_interval_seconds":1}}`
		if err := conn.Write(r.Context(), websocket.MessageText, []byte(ack)); err != nil {
			return
		}
		_, _, _ = conn.Read(r.Context())
	}))
	defer server.Close()
	client := NewClient("ws"+strings.TrimPrefix(server.URL, "http"), "runner-1", "test", nil, &rejectionRecordingHandler{})
	built := make(chan struct{}, 1)
	client.HeartbeatPayload = func(context.Context) v1.HeartbeatPayload {
		client.mu.Lock()
		conn := client.conn
		client.mu.Unlock()
		_ = conn.CloseNow()
		built <- struct{}{}
		return v1.HeartbeatPayload{State: "idle", JobSlots: 3}
	}
	var sent []v1.HeartbeatPayload
	client.HeartbeatSent = func(payload v1.HeartbeatPayload) { sent = append(sent, payload) }
	done := make(chan error, 1)
	go func() { done <- client.connectOnce(ctx) }()
	select {
	case <-built:
	case <-ctx.Done():
		t.Fatal("heartbeat was never built")
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("connectOnce returned nil after the heartbeat write failed")
		}
	case <-ctx.Done():
		t.Fatal("connectOnce did not return after the heartbeat write failed")
	}
	if len(sent) != 0 {
		t.Fatalf("heartbeat sent was reported for a failed write: %+v", sent)
	}
}

func TestHeartbeatSentReportsThePayloadAfterItIsWritten(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	received := make(chan v1.HeartbeatPayload, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		if _, _, err := conn.Read(r.Context()); err != nil {
			return
		}
		ack := `{"version":1,"type":"hello_ack","id":"srv-1","sent_at":"2030-01-01T00:00:00Z","payload":{"accepted":true,"heartbeat_interval_seconds":1}}`
		if err := conn.Write(r.Context(), websocket.MessageText, []byte(ack)); err != nil {
			return
		}
		_, raw, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		var env struct {
			Type    string              `json:"type"`
			Payload v1.HeartbeatPayload `json:"payload"`
		}
		if json.Unmarshal(raw, &env) == nil && env.Type == string(v1.TypeHeartbeat) {
			received <- env.Payload
		}
		<-r.Context().Done()
	}))
	defer server.Close()
	sent := make(chan v1.HeartbeatPayload, 4)
	client := NewClient("ws"+strings.TrimPrefix(server.URL, "http"), "runner-1", "test", nil, &rejectionRecordingHandler{})
	client.HeartbeatPayload = func(context.Context) v1.HeartbeatPayload {
		return v1.HeartbeatPayload{State: "idle", JobSlots: 3}
	}
	client.HeartbeatSent = func(payload v1.HeartbeatPayload) { sent <- payload }
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	go func() { _ = client.connectOnce(runCtx) }()
	select {
	case payload := <-sent:
		if payload.JobSlots != 3 {
			t.Fatalf("heartbeat sent reported %+v", payload)
		}
	case <-ctx.Done():
		t.Fatal("heartbeat sent was not reported")
	}
	select {
	case payload := <-received:
		if payload.JobSlots != 3 {
			t.Fatalf("server received %+v", payload)
		}
	case <-ctx.Done():
		t.Fatal("server did not receive the heartbeat")
	}
}
