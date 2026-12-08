package assistantbrowser

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"sync"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const (
	proxyHeaderTimeout = 10 * time.Second
	proxyDialTimeout   = 10 * time.Second
	networkCodeBlocked = "blocked_by_policy"
)

var (
	reportableMethod = regexp.MustCompile(`^[A-Z]{1,16}$`)
	reportableHost   = regexp.MustCompile(`^[\x21-\x7e]{1,253}$`)
)

type dialFunc func(ctx context.Context, network, address string) (net.Conn, error)

type Proxy struct {
	listener net.Listener
	policy   Policy
	network  proxyNetwork
	record   func(v1.AssistantBrowserNetworkError)

	mu     sync.Mutex
	conns  map[net.Conn]struct{}
	closed bool
	wg     sync.WaitGroup
}

func startProxy(policy Policy, network proxyNetwork, record func(v1.AssistantBrowserNetworkError)) (*Proxy, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	proxy := &Proxy{listener: listener, policy: policy, network: network.withDefaults(), record: record, conns: map[net.Conn]struct{}{}}
	proxy.wg.Add(1)
	go proxy.serve()
	return proxy, nil
}

func (p *Proxy) Addr() string { return p.listener.Addr().String() }

func (p *Proxy) Close() error {
	p.mu.Lock()
	p.closed = true
	conns := make([]net.Conn, 0, len(p.conns))
	for conn := range p.conns {
		conns = append(conns, conn)
	}
	p.mu.Unlock()
	err := p.listener.Close()
	for _, conn := range conns {
		_ = conn.Close()
	}
	p.wg.Wait()
	return err
}

func (p *Proxy) track(conn net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		_ = conn.Close()
		return false
	}
	p.conns[conn] = struct{}{}
	return true
}

func (p *Proxy) untrack(conn net.Conn) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.conns, conn)
	_ = conn.Close()
}

func (p *Proxy) serve() {
	defer p.wg.Done()
	for {
		conn, err := p.listener.Accept()
		if err != nil {
			return
		}
		if !p.track(conn) {
			continue
		}
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			defer p.untrack(conn)
			p.handle(conn)
		}()
	}
}

func (p *Proxy) handle(client net.Conn) {
	_ = client.SetReadDeadline(time.Now().Add(proxyHeaderTimeout))
	reader := bufio.NewReader(client)
	request, err := http.ReadRequest(reader)
	if err != nil {
		_, _ = io.WriteString(client, "HTTP/1.1 400 Bad Request\r\nConnection: close\r\nContent-Length: 0\r\n\r\n")
		return
	}
	if request.Method != http.MethodConnect || !p.policy.ConnectAllowed(request.RequestURI) {
		p.refuse(client, request)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), proxyDialTimeout)
	upstream, err := p.connect(ctx, request.RequestURI)
	cancel()
	if errors.Is(err, errNonPublicAddress) {
		p.refuse(client, request)
		return
	}
	if err != nil {
		_, _ = io.WriteString(client, "HTTP/1.1 502 Bad Gateway\r\nConnection: close\r\nContent-Length: 0\r\n\r\n")
		return
	}
	if !p.track(upstream) {
		return
	}
	defer p.untrack(upstream)
	_ = client.SetReadDeadline(time.Time{})
	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(upstream, reader)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(client, upstream)
		done <- struct{}{}
	}()
	<-done
	_ = client.Close()
	_ = upstream.Close()
	<-done
}

func (p *Proxy) refuse(client net.Conn, request *http.Request) {
	p.recordRefusal(request)
	_, _ = io.WriteString(client, "HTTP/1.1 403 Forbidden\r\nConnection: close\r\nContent-Length: 0\r\n\r\n")
}

func (p *Proxy) recordRefusal(request *http.Request) {
	if p.record == nil || !reportableMethod.MatchString(request.Method) {
		return
	}
	entry := v1.AssistantBrowserNetworkError{Method: request.Method, ErrorCode: networkCodeBlocked}
	if request.Method == http.MethodConnect {
		host, _, err := net.SplitHostPort(request.RequestURI)
		if err != nil {
			host = request.RequestURI
		}
		entry.Host = host
	} else if request.URL != nil {
		entry.Host = request.URL.Hostname()
		entry.Path = boundedPath(request.URL.EscapedPath())
	}
	if !reportableHost.MatchString(entry.Host) {
		return
	}
	p.record(entry)
}

func boundedPath(path string) string {
	if len(path) > v1.AssistantBrowserMaxPathBytes {
		return path[:v1.AssistantBrowserMaxPathBytes]
	}
	return path
}
