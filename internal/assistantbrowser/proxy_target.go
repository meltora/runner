package assistantbrowser

import (
	"context"
	"errors"
	"net"
	"net/netip"
)

var (
	errNonPublicAddress = errors.New("assistant browser: host resolves to a non-public address")
	errNoAddress        = errors.New("assistant browser: host has no address")
)

type resolveFunc func(ctx context.Context, host string) ([]netip.Addr, error)

type proxyNetwork struct {
	resolve resolveFunc
	dial    dialFunc
}

func (n proxyNetwork) withDefaults() proxyNetwork {
	if n.resolve == nil {
		n.resolve = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		}
	}
	if n.dial == nil {
		n.dial = (&net.Dialer{Timeout: proxyDialTimeout}).DialContext
	}
	return n
}

func verifiedTargets(ctx context.Context, resolve resolveFunc, host, port string) ([]string, error) {
	addrs, err := resolve(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(addrs) == 0 {
		return nil, errNoAddress
	}
	targets := make([]string, 0, len(addrs))
	for _, addr := range addrs {
		if !publicAddress(addr) {
			return nil, errNonPublicAddress
		}
		targets = append(targets, net.JoinHostPort(addr.WithZone("").Unmap().String(), port))
	}
	return targets, nil
}

func (p *Proxy) connect(ctx context.Context, target string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return nil, err
	}
	targets, err := verifiedTargets(ctx, p.network.resolve, host, port)
	if err != nil {
		return nil, err
	}
	var last error
	for _, address := range targets {
		conn, err := p.network.dial(ctx, "tcp", address)
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}
