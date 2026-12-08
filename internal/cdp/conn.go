package cdp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

const (
	MaxMessageBytes = 8 << 20
	MaxQueuedEvents = 16384
	readBufferBytes = 64 << 10
)

type Event struct {
	SessionID string
	Method    string
	Params    json.RawMessage
}

type request struct {
	ID        int64  `json:"id"`
	Method    string `json:"method"`
	Params    any    `json:"params,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
}

type message struct {
	ID        *int64          `json:"id"`
	Method    string          `json:"method"`
	SessionID string          `json:"sessionId"`
	Params    json.RawMessage `json:"params"`
	Result    json.RawMessage `json:"result"`
	Error     *struct {
		Code int `json:"code"`
	} `json:"error"`
}

type response struct {
	result json.RawMessage
	err    error
}

type Conn struct {
	reader  io.ReadCloser
	writer  io.WriteCloser
	onEvent func(Event)
	nextID  atomic.Int64
	writeMu sync.Mutex

	mu      sync.Mutex
	pending map[int64]chan response
	err     error
	done    chan struct{}

	queueMu     sync.Mutex
	queue       []Event
	queueSignal chan struct{}
}

func NewConn(reader io.ReadCloser, writer io.WriteCloser, onEvent func(Event)) *Conn {
	conn := &Conn{
		reader:      reader,
		writer:      writer,
		onEvent:     onEvent,
		pending:     map[int64]chan response{},
		done:        make(chan struct{}),
		queueSignal: make(chan struct{}, 1),
	}
	go conn.readLoop()
	if onEvent != nil {
		go conn.dispatchLoop()
	}
	return conn
}

func (c *Conn) Done() <-chan struct{} { return c.done }

func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *Conn) Close() error {
	c.fail(ErrClosed)
	return nil
}

func (c *Conn) Call(ctx context.Context, sessionID, method string, params, result any) error {
	if !methodAllowed(method) {
		return fmt.Errorf("%w: %q", ErrMethodNotAllowed, method)
	}
	id := c.nextID.Add(1)
	raw, err := json.Marshal(request{ID: id, Method: method, Params: params, SessionID: sessionID})
	if err != nil {
		return fmt.Errorf("cdp: encode %s: %w", method, err)
	}
	if len(raw) > MaxMessageBytes {
		return ErrMessageTooLarge
	}
	replies, err := c.register(id)
	if err != nil {
		return err
	}
	defer c.unregister(id)
	if err := c.write(raw); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
		return c.Err()
	case reply := <-replies:
		if reply.err != nil {
			return reply.err
		}
		if result == nil || len(reply.result) == 0 {
			return nil
		}
		if err := json.Unmarshal(reply.result, result); err != nil {
			return fmt.Errorf("%w: %s result", ErrProtocol, method)
		}
		return nil
	}
}

func (c *Conn) register(id int64) (chan response, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return nil, c.err
	}
	replies := make(chan response, 1)
	c.pending[id] = replies
	return replies, nil
}

func (c *Conn) unregister(id int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.pending, id)
}

func (c *Conn) write(raw []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if _, err := c.writer.Write(append(raw, 0)); err != nil {
		c.fail(ErrClosed)
		return c.Err()
	}
	return nil
}

func (c *Conn) fail(err error) {
	c.mu.Lock()
	if c.err != nil {
		c.mu.Unlock()
		return
	}
	c.err = err
	close(c.done)
	c.mu.Unlock()
	_ = c.reader.Close()
	_ = c.writer.Close()
}

func (c *Conn) readLoop() {
	frames := newFrameReader(c.reader)
	for {
		raw, err := frames.next()
		if err != nil {
			c.fail(err)
			return
		}
		if err := c.handle(raw); err != nil {
			c.fail(err)
			return
		}
	}
}

func (c *Conn) handle(raw []byte) error {
	var incoming message
	if err := json.Unmarshal(raw, &incoming); err != nil {
		return ErrProtocol
	}
	if incoming.ID != nil {
		c.deliver(*incoming.ID, incoming)
		return nil
	}
	if incoming.Method == "" {
		return ErrProtocol
	}
	if c.onEvent == nil {
		return nil
	}
	return c.enqueue(Event{SessionID: incoming.SessionID, Method: incoming.Method, Params: incoming.Params})
}

func (c *Conn) deliver(id int64, incoming message) {
	c.mu.Lock()
	replies, ok := c.pending[id]
	c.mu.Unlock()
	if !ok {
		return
	}
	if incoming.Error != nil {
		replies <- response{err: &Error{Code: incoming.Error.Code}}
		return
	}
	replies <- response{result: incoming.Result}
}

func (c *Conn) enqueue(event Event) error {
	c.queueMu.Lock()
	if len(c.queue) >= MaxQueuedEvents {
		c.queueMu.Unlock()
		return ErrEventOverflow
	}
	c.queue = append(c.queue, event)
	c.queueMu.Unlock()
	select {
	case c.queueSignal <- struct{}{}:
	default:
	}
	return nil
}

func (c *Conn) dequeue() (Event, bool) {
	c.queueMu.Lock()
	defer c.queueMu.Unlock()
	if len(c.queue) == 0 {
		return Event{}, false
	}
	event := c.queue[0]
	c.queue[0] = Event{}
	c.queue = c.queue[1:]
	if len(c.queue) == 0 {
		c.queue = nil
	}
	return event, true
}

func (c *Conn) dispatchLoop() {
	for {
		if event, ok := c.dequeue(); ok {
			c.onEvent(event)
			continue
		}
		select {
		case <-c.queueSignal:
		case <-c.done:
			if _, ok := c.peek(); !ok {
				return
			}
		}
	}
}

func (c *Conn) peek() (Event, bool) {
	c.queueMu.Lock()
	defer c.queueMu.Unlock()
	if len(c.queue) == 0 {
		return Event{}, false
	}
	return c.queue[0], true
}
