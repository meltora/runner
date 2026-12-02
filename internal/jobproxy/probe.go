package jobproxy

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

const (
	probeDialRetry   = 100 * time.Millisecond
	probeStepTimeout = 15 * time.Second
	probeWait        = 20 * time.Second
)

func Probe(ctx context.Context, proxy, allowed, blocked string) error {
	ctx, cancel := context.WithTimeout(ctx, probeWait)
	defer cancel()
	status, err := connectStatus(ctx, proxy, allowed)
	if err != nil {
		return fmt.Errorf("CONNECT %s:443 through the proxy: %w", allowed, err)
	}
	if status != http.StatusOK {
		return fmt.Errorf("CONNECT %s:443 through the proxy returned %d", allowed, status)
	}
	status, err = connectStatus(ctx, proxy, blocked)
	if err != nil {
		return fmt.Errorf("CONNECT %s:443 through the proxy: %w", blocked, err)
	}
	if status == http.StatusOK {
		return fmt.Errorf("the proxy let CONNECT %s:443 through, but it must be blocked", blocked)
	}
	return nil
}

func connectStatus(ctx context.Context, proxy, host string) (int, error) {
	conn, err := dialWithRetry(ctx, proxy)
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close() }()
	deadline := time.Now().Add(probeStepTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	authority := net.JoinHostPort(host, "443")
	if _, err := io.WriteString(conn, "CONNECT "+authority+" HTTP/1.1\r\nHost: "+authority+"\r\n\r\n"); err != nil {
		return 0, err
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodConnect})
	if err != nil {
		return 0, err
	}
	_ = response.Body.Close()
	return response.StatusCode, nil
}

func dialWithRetry(ctx context.Context, address string) (net.Conn, error) {
	var dialer net.Dialer
	for {
		conn, err := dialer.DialContext(ctx, "tcp", address)
		if err == nil {
			return conn, nil
		}
		timer := time.NewTimer(probeDialRetry)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, fmt.Errorf("the proxy at %s did not answer: %w", address, err)
		case <-timer.C:
		}
	}
}
