package assistantbrowser

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type scriptedNetwork struct {
	mu        sync.Mutex
	answers   map[string][][]netip.Addr
	lookups   map[string]int
	routes    map[string]string
	dialed    []string
	dialCount atomic.Int32
}

func newScriptedNetwork() *scriptedNetwork {
	return &scriptedNetwork{answers: map[string][][]netip.Addr{}, lookups: map[string]int{}, routes: map[string]string{}}
}

func (n *scriptedNetwork) answer(host string, addrs ...string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	parsed := make([]netip.Addr, 0, len(addrs))
	for _, addr := range addrs {
		parsed = append(parsed, netip.MustParseAddr(addr))
	}
	n.answers[host] = append(n.answers[host], parsed)
}

func (n *scriptedNetwork) route(address, target string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.routes[address] = target
}

func (n *scriptedNetwork) resolve(_ context.Context, host string) ([]netip.Addr, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	answers := n.answers[host]
	if len(answers) == 0 {
		return nil, errors.New("no such host")
	}
	index := min(n.lookups[host], len(answers)-1)
	n.lookups[host]++
	return answers[index], nil
}

func (n *scriptedNetwork) dial(ctx context.Context, network, address string) (net.Conn, error) {
	n.dialCount.Add(1)
	n.mu.Lock()
	n.dialed = append(n.dialed, address)
	target, ok := n.routes[address]
	n.mu.Unlock()
	if !ok {
		return nil, errors.New("no route")
	}
	var dialer net.Dialer
	return dialer.DialContext(ctx, network, target)
}

func (n *scriptedNetwork) dialedAddresses() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.dialed...)
}

func (n *scriptedNetwork) seam() proxyNetwork {
	return proxyNetwork{resolve: n.resolve, dial: n.dial}
}

func startScriptedProxy(t *testing.T, network *scriptedNetwork) (*Proxy, *refusalLog) {
	t.Helper()
	log := &refusalLog{}
	proxy, err := startProxy(testPolicy(t), network.seam(), log.record)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proxy.Close() })
	return proxy, log
}

func connectRequest(host string) string {
	return "CONNECT " + host + ":443 HTTP/1.1\r\nHost: " + host + ":443\r\n\r\n"
}

func TestProxyRefusesAllowedHostsThatResolveToNonPublicAddresses(t *testing.T) {
	refused := []string{
		"127.0.0.1", "127.8.9.10", "::1",
		"10.0.0.1", "172.16.0.1", "172.31.255.254", "192.168.1.1", "fc00::1", "fd00::1", "fd12:3456::1", "fec0::1",
		"169.254.169.254", "169.254.0.1", "fe80::1",
		"100.64.0.1", "100.127.255.254",
		"0.0.0.0", "0.1.2.3", "::",
		"224.0.0.1", "239.255.255.250", "ff02::1", "ff05::2",
		"255.255.255.255", "240.0.0.1",
		"::ffff:127.0.0.1", "::ffff:10.1.2.3", "::ffff:169.254.169.254", "::ffff:100.64.0.1", "::ffff:0.0.0.0", "::ffff:255.255.255.255",
		"::7f00:1", "64:ff9b::a00:1", "64:ff9b::7f00:1", "64:ff9b:1::1", "2002:7f00:1::1", "2002:a9fe:a9fe::1", "::ffff:0:7f00:1",
	}
	for _, addr := range refused {
		network := newScriptedNetwork()
		network.answer("cdn.assets.test", addr)
		network.route(net.JoinHostPort(addr, "443"), echoServer(t))
		proxy, log := startScriptedProxy(t, network)
		_, _, response := sendProxyRequest(t, proxy, connectRequest("cdn.assets.test"))
		if response.StatusCode != http.StatusForbidden {
			t.Fatalf("%s: status %d", addr, response.StatusCode)
		}
		if network.dialCount.Load() != 0 {
			t.Fatalf("%s: dialed %v", addr, network.dialedAddresses())
		}
		if len(log.all()) != 1 {
			t.Fatalf("%s: refusals %+v", addr, log.all())
		}
	}
}

func TestProxyRefusesTheWholeRequestWhenAnyResolvedAddressIsNotPublic(t *testing.T) {
	network := newScriptedNetwork()
	network.answer("cdn.assets.test", "93.184.216.10", "10.0.0.5")
	network.route("93.184.216.10:443", echoServer(t))
	proxy, _ := startScriptedProxy(t, network)
	_, _, response := sendProxyRequest(t, proxy, connectRequest("cdn.assets.test"))
	if response.StatusCode != http.StatusForbidden || network.dialCount.Load() != 0 {
		t.Fatalf("status %d dials %v", response.StatusCode, network.dialedAddresses())
	}
}

func TestProxyDialsTheVerifiedPublicAddressNotTheHostname(t *testing.T) {
	for _, addr := range []string{"93.184.216.10", "2606:4700::10", "::ffff:93.184.216.10"} {
		network := newScriptedNetwork()
		network.answer("cdn.assets.test", addr)
		want := net.JoinHostPort(netip.MustParseAddr(addr).Unmap().String(), "443")
		network.route(want, echoServer(t))
		proxy, log := startScriptedProxy(t, network)
		conn, reader, response := sendProxyRequest(t, proxy, connectRequest("cdn.assets.test"))
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s: status %d", addr, response.StatusCode)
		}
		if _, err := conn.Write([]byte("ping")); err != nil {
			t.Fatal(err)
		}
		buffer := make([]byte, 4)
		if _, err := reader.Read(buffer); err != nil || string(buffer) != "ping" {
			t.Fatalf("%s: echo %q %v", addr, buffer, err)
		}
		dialed := network.dialedAddresses()
		if len(dialed) != 1 || dialed[0] != want {
			t.Fatalf("%s: dialed %v, want %s", addr, dialed, want)
		}
		for _, address := range dialed {
			if strings.Contains(address, "assets") {
				t.Fatalf("dialed a hostname %q", address)
			}
		}
		if len(log.all()) != 0 {
			t.Fatalf("refusals %+v", log.all())
		}
	}
}

func TestProxyTriesEachVerifiedAddressInOrder(t *testing.T) {
	network := newScriptedNetwork()
	network.answer("cdn.assets.test", "93.184.216.10", "93.184.216.11")
	network.route("93.184.216.11:443", echoServer(t))
	proxy, _ := startScriptedProxy(t, network)
	_, _, response := sendProxyRequest(t, proxy, connectRequest("cdn.assets.test"))
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status %d", response.StatusCode)
	}
	dialed := network.dialedAddresses()
	if len(dialed) != 2 || dialed[0] != "93.184.216.10:443" || dialed[1] != "93.184.216.11:443" {
		t.Fatalf("dialed %v", dialed)
	}
}

func TestProxyCannotBeRedirectedByARebindingResolver(t *testing.T) {
	network := newScriptedNetwork()
	network.answer("cdn.assets.test", "93.184.216.10")
	network.answer("cdn.assets.test", "127.0.0.1")
	network.route("93.184.216.10:443", echoServer(t))
	network.route("127.0.0.1:443", echoServer(t))
	network.route("cdn.assets.test:443", echoServer(t))
	proxy, _ := startScriptedProxy(t, network)
	_, _, first := sendProxyRequest(t, proxy, connectRequest("cdn.assets.test"))
	if first.StatusCode != http.StatusOK {
		t.Fatalf("first status %d", first.StatusCode)
	}
	_, _, second := sendProxyRequest(t, proxy, connectRequest("cdn.assets.test"))
	if second.StatusCode != http.StatusForbidden {
		t.Fatalf("second status %d", second.StatusCode)
	}
	dialed := network.dialedAddresses()
	if len(dialed) != 1 || dialed[0] != "93.184.216.10:443" {
		t.Fatalf("dialed %v", dialed)
	}
	network.mu.Lock()
	lookups := network.lookups["cdn.assets.test"]
	network.mu.Unlock()
	if lookups != 2 {
		t.Fatalf("lookups %d, want one per request", lookups)
	}
}

func TestProxyAnswersBadGatewayWhenTheHostDoesNotResolve(t *testing.T) {
	network := newScriptedNetwork()
	proxy, log := startScriptedProxy(t, network)
	_, _, response := sendProxyRequest(t, proxy, connectRequest("cdn.assets.test"))
	if response.StatusCode != http.StatusBadGateway || network.dialCount.Load() != 0 || len(log.all()) != 0 {
		t.Fatalf("status %d dials %d refusals %+v", response.StatusCode, network.dialCount.Load(), log.all())
	}
}

func TestProductionProxyNetworkHasNoTestSeams(t *testing.T) {
	network := proxyNetwork{}.withDefaults()
	if network.resolve == nil || network.dial == nil {
		t.Fatal("defaults missing")
	}
	addrs, err := network.resolve(context.Background(), "127.0.0.1")
	if err != nil || len(addrs) != 1 || publicAddress(addrs[0]) {
		t.Fatalf("default resolver %v %v", addrs, err)
	}
}

func TestPublicAddressAcceptsOrdinaryPublicAddresses(t *testing.T) {
	for _, addr := range []string{"93.184.216.10", "8.8.8.8", "1.1.1.1", "100.63.255.255", "100.128.0.1", "172.15.255.255", "172.32.0.1", "2001:4860:4860::8888", "2606:4700::1111", "::ffff:8.8.8.8", "64:ff9b::808:808", "2002:808:808::1"} {
		if !publicAddress(netip.MustParseAddr(addr)) {
			t.Fatalf("%s refused", addr)
		}
	}
	if publicAddress(netip.Addr{}) {
		t.Fatal("invalid address accepted")
	}
}

func TestPublicAddressRefusesSpecialUseRanges(t *testing.T) {
	cases := []struct {
		name  string
		addrs []string
	}{
		{"IETF protocol assignments 192.0.0.0/24", []string{"192.0.0.0", "192.0.0.8", "192.0.0.255", "::ffff:192.0.0.170"}},
		{"benchmarking 198.18.0.0/15", []string{"198.18.0.0", "198.18.255.1", "198.19.255.255", "::ffff:198.19.0.1"}},
		{"TEST-NET-1 192.0.2.0/24", []string{"192.0.2.0", "192.0.2.10", "192.0.2.255"}},
		{"TEST-NET-2 198.51.100.0/24", []string{"198.51.100.0", "198.51.100.10", "198.51.100.255"}},
		{"TEST-NET-3 203.0.113.0/24", []string{"203.0.113.0", "203.0.113.10", "203.0.113.255", "::ffff:203.0.113.10"}},
		{"IPv6 documentation 2001:db8::/32", []string{"2001:db8::", "2001:db8::10", "2001:db8:ffff:ffff:ffff:ffff:ffff:ffff"}},
		{"IPv6 discard-only 100::/64", []string{"100::", "100::1", "100::ffff:ffff:ffff:ffff"}},
		{"Teredo 2001::/32", []string{"2001::", "2001:0:4136:e378:8000:63bf:3fff:fdd2", "2001:0:ffff:ffff:ffff:ffff:ffff:ffff"}},
		{"reserved 240.0.0.0/4", []string{"240.0.0.0", "250.1.2.3", "255.255.255.254"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, addr := range tc.addrs {
				if publicAddress(netip.MustParseAddr(addr)) {
					t.Fatalf("%s accepted", addr)
				}
			}
		})
	}
}

func TestPublicAddressAcceptsTheNeighboursOfTheSpecialUseRanges(t *testing.T) {
	for _, addr := range []string{"192.0.1.255", "192.0.3.0", "198.17.255.255", "198.20.0.0", "198.51.99.255", "198.51.101.0", "203.0.112.255", "203.0.114.0", "2001:db7:ffff::1", "2001:db9::1", "2001:200::1"} {
		if !publicAddress(netip.MustParseAddr(addr)) {
			t.Fatalf("%s refused", addr)
		}
	}
}
