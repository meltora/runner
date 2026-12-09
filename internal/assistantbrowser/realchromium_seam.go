//go:build meltora_realchromium

package assistantbrowser

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"slices"
)

func WithRealChromiumTestRoutes(cfg Config, routes map[string]string, certificatePin string) (Config, error) {
	if len(routes) == 0 || len(routes) > 250 {
		return Config{}, errors.New("assistant browser: real chromium test routes must name 1 to 250 hosts")
	}
	answers := map[string][]netip.Addr{}
	dials := map[string]string{}
	for index, address := range slices.Sorted(maps.Keys(routes)) {
		host, port, err := net.SplitHostPort(address)
		if err != nil || host == "" || port == "" {
			return Config{}, fmt.Errorf("assistant browser: real chromium test route %q is not host:port", address)
		}
		if _, err := netip.ParseAddr(host); err == nil {
			return Config{}, fmt.Errorf("assistant browser: real chromium test route %q must name a host", address)
		}
		if _, _, err := net.SplitHostPort(routes[address]); err != nil {
			return Config{}, fmt.Errorf("assistant browser: real chromium test target for %q is not host:port", address)
		}
		public := netip.AddrFrom4([4]byte{93, 184, 216, byte(index + 1)})
		answers[host] = []netip.Addr{public}
		dials[net.JoinHostPort(public.String(), port)] = routes[address]
	}
	cfg.network = proxyNetwork{
		resolve: func(_ context.Context, host string) ([]netip.Addr, error) {
			addrs, ok := answers[host]
			if !ok {
				return nil, errors.New("assistant browser: no real chromium test route for host")
			}
			return slices.Clone(addrs), nil
		},
		dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			target, ok := dials[address]
			if !ok {
				return nil, errors.New("assistant browser: no real chromium test route for address")
			}
			var dialer net.Dialer
			return dialer.DialContext(ctx, network, target)
		},
	}
	cfg.testCertificatePin = certificatePin
	return cfg, nil
}
