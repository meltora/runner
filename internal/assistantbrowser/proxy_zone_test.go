package assistantbrowser

import (
	"net/http"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const zonedMappedPublic = "::ffff:93.184.216.34%eth0"

func TestProxyRefusesAConnectToAZonedIPv4MappedLiteralBeforeAnyDial(t *testing.T) {
	cases := []struct {
		target    string
		status    int
		refusals  int
		zoneInURI string
	}{
		{"[::ffff:93.184.216.34%25eth0]:443", http.StatusForbidden, 1, "%25eth0"},
		{"[::ffff:93.184.216.34%eth0]:443", http.StatusBadRequest, 0, "%eth0"},
	}
	for _, tc := range cases {
		network := newScriptedNetwork()
		network.answer("::ffff:93.184.216.34%eth0", zonedMappedPublic)
		network.answer("::ffff:93.184.216.34%25eth0", zonedMappedPublic)
		network.route("93.184.216.34:443", echoServer(t))
		network.route("[::ffff:93.184.216.34%eth0]:443", echoServer(t))
		proxy, log := startScriptedProxy(t, network)
		_, _, response := sendProxyRequest(t, proxy, "CONNECT "+tc.target+" HTTP/1.1\r\nHost: "+tc.target+"\r\n\r\n")
		if response.StatusCode != tc.status {
			t.Fatalf("%s: status %d", tc.zoneInURI, response.StatusCode)
		}
		if network.dialCount.Load() != 0 {
			t.Fatalf("%s: dialed %v", tc.zoneInURI, network.dialedAddresses())
		}
		entries := log.all()
		if len(entries) != tc.refusals {
			t.Fatalf("%s: refusals %+v", tc.zoneInURI, entries)
		}
		for _, entry := range entries {
			if entry.Method != "CONNECT" || entry.ErrorCode != "blocked_by_policy" {
				t.Fatalf("%s: refusal %+v", tc.zoneInURI, entry)
			}
		}
	}
}

func TestProxyRefusesAnAllowedHostThatResolvesToAZonedIPv4MappedAddressBeforeAnyDial(t *testing.T) {
	network := newScriptedNetwork()
	network.answer("cdn.assets.test", zonedMappedPublic)
	network.route("93.184.216.34:443", echoServer(t))
	proxy, log := startScriptedProxy(t, network)
	_, _, response := sendProxyRequest(t, proxy, connectRequest("cdn.assets.test"))
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d", response.StatusCode)
	}
	if network.dialCount.Load() != 0 {
		t.Fatalf("dialed %v", network.dialedAddresses())
	}
	want := v1.AssistantBrowserNetworkError{Method: "CONNECT", Host: "cdn.assets.test", Path: "", ErrorCode: "blocked_by_policy"}
	if entries := log.all(); len(entries) != 1 || entries[0] != want {
		t.Fatalf("refusals %+v", entries)
	}
}
