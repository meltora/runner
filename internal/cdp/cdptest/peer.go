package cdptest

import (
	"bufio"
	"encoding/json"
	"io"
	"sync"
	"testing"
)

type Request struct {
	ID        int64           `json:"id"`
	SessionID string          `json:"sessionId,omitempty"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params,omitempty"`
}

type Peer struct {
	t        testing.TB
	toConn   *io.PipeWriter
	fromPeer *io.PipeReader
	toPeer   *io.PipeWriter
	fromConn *io.PipeReader

	writeMu   sync.Mutex
	mu        sync.Mutex
	raw       [][]byte
	requests  []Request
	handler   func(Request) []byte
	closeOnce sync.Once
}

func NewPeer(t testing.TB) *Peer {
	fromPeer, toConn := io.Pipe()
	fromConn, toPeer := io.Pipe()
	peer := &Peer{t: t, toConn: toConn, fromPeer: fromPeer, toPeer: toPeer, fromConn: fromConn}
	peer.Handle(func(Request) (any, int) { return struct{}{}, 0 })
	go peer.serve()
	t.Cleanup(peer.Close)
	return peer
}

func (p *Peer) Reader() io.ReadCloser { return p.fromPeer }

func (p *Peer) Writer() io.WriteCloser { return p.toPeer }

func (p *Peer) Handle(handler func(Request) (any, int)) {
	p.HandleRaw(func(request Request) []byte {
		result, code := handler(request)
		if code != 0 {
			raw, _ := json.Marshal(map[string]any{"id": request.ID, "error": map[string]any{"code": code, "message": "peer error"}})
			return raw
		}
		raw, err := json.Marshal(map[string]any{"id": request.ID, "result": result})
		if err != nil {
			p.t.Errorf("marshal result: %v", err)
			return nil
		}
		return raw
	})
}

func (p *Peer) HandleRaw(handler func(Request) []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.handler = handler
}

func (p *Peer) Emit(sessionID, method string, params any) {
	message := map[string]any{"method": method, "params": params}
	if sessionID != "" {
		message["sessionId"] = sessionID
	}
	raw, err := json.Marshal(message)
	if err != nil {
		p.t.Errorf("marshal event: %v", err)
		return
	}
	p.WriteRaw(append(raw, 0))
}

func (p *Peer) WriteRaw(raw []byte) {
	p.TryWriteRaw(raw)
}

func (p *Peer) TryWriteRaw(raw []byte) bool {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	_, err := p.toConn.Write(raw)
	return err == nil
}

func (p *Peer) RawRequests() [][]byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([][]byte(nil), p.raw...)
}

func (p *Peer) Requests() []Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Request(nil), p.requests...)
}

func (p *Peer) Close() {
	p.closeOnce.Do(func() {
		_ = p.toConn.Close()
		_ = p.fromConn.Close()
	})
}

func (p *Peer) serve() {
	reader := bufio.NewReaderSize(p.fromConn, 64*1024)
	for {
		raw, err := reader.ReadBytes(0)
		if err != nil {
			return
		}
		raw = raw[:len(raw)-1]
		var request Request
		if err := json.Unmarshal(raw, &request); err != nil {
			p.t.Errorf("peer received invalid JSON")
			return
		}
		p.mu.Lock()
		p.raw = append(p.raw, append([]byte(nil), raw...))
		p.requests = append(p.requests, request)
		handler := p.handler
		p.mu.Unlock()
		go func() {
			if response := handler(request); response != nil {
				p.WriteRaw(append(response, 0))
			}
		}()
	}
}
