package assistantbrowser

import "testing"

func testPolicy(t *testing.T) Policy {
	t.Helper()
	policy, err := NewPolicy("https://edge.preview.test", []string{"cdn.assets.test", "*.fonts.test"})
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

func TestNewPolicyRefusesANonHTTPSOrigin(t *testing.T) {
	for _, origin := range []string{"http://edge.preview.test", "https://edge.preview.test:8443", "https://edge.preview.test/x", "https://", "edge.preview.test", "https://user@edge.preview.test"} {
		if _, err := NewPolicy(origin, nil); err == nil {
			t.Fatalf("%q accepted", origin)
		}
	}
	for _, host := range []string{"*", "*.", "a.*.test", "", "Cdn.assets.test", "cdn.assets.test.", "10.0.0.1", "cdn.assets.test:443"} {
		if _, err := NewPolicy("https://edge.preview.test", []string{host}); err == nil {
			t.Fatalf("subresource host %q accepted", host)
		}
	}
}

func TestHostMatching(t *testing.T) {
	policy := testPolicy(t)
	cases := []struct {
		host string
		want bool
	}{
		{"edge.preview.test", true},
		{"cdn.assets.test", true},
		{"a.fonts.test", true},
		{"a.b.fonts.test", true},
		{"fonts.test", false},
		{"evilfonts.test", false},
		{"x.cdn.assets.test", false},
		{"assets.test", false},
		{"EDGE.preview.test", false},
		{"Edge.Preview.Test", false},
		{"edge.preview.test.", false},
		{"a.fonts.test.", false},
		{"127.0.0.1", false},
		{"[::1]", false},
		{"::1", false},
		{"10.0.0.1", false},
		{"édge.preview.test", false},
		{"xn--dge-9ma.preview.test", false},
		{"edge.preview.test:443", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := policy.hostAllowed(tc.host); got != tc.want {
			t.Errorf("host %q: got %v want %v", tc.host, got, tc.want)
		}
	}
}

func TestDocumentRequestsOnlyToTheNavigationOrigin(t *testing.T) {
	policy := testPolicy(t)
	cases := []struct {
		url  string
		want bool
	}{
		{"https://edge.preview.test/", true},
		{"https://edge.preview.test:443/app?q=1", true},
		{"https://edge.preview.test/__meltora/auth?t=x&r=/", true},
		{"http://edge.preview.test/", false},
		{"https://edge.preview.test:8443/", false},
		{"https://cdn.assets.test/", false},
		{"https://a.fonts.test/", false},
		{"wss://edge.preview.test/", false},
		{"data:text/html,hi", false},
		{"blob:https://edge.preview.test/uuid", false},
		{"about:blank", false},
		{"file:///etc/passwd", false},
		{"chrome://settings", false},
		{"javascript:alert(1)", false},
		{"https://EDGE.preview.test/", false},
		{"https://user:pass@edge.preview.test/", false},
		{"not a url", false},
	}
	for _, tc := range cases {
		if got := policy.DocumentAllowed(tc.url); got != tc.want {
			t.Errorf("document %q: got %v want %v", tc.url, got, tc.want)
		}
	}
}

func TestSubresourceRequests(t *testing.T) {
	policy := testPolicy(t)
	cases := []struct {
		url  string
		want bool
	}{
		{"https://edge.preview.test/app.js", true},
		{"https://cdn.assets.test/x.css", true},
		{"https://cdn.assets.test:443/x.css", true},
		{"https://b.fonts.test/f.woff2", true},
		{"wss://edge.preview.test/socket", true},
		{"wss://cdn.assets.test/socket", true},
		{"data:image/png;base64,AAAA", true},
		{"blob:https://edge.preview.test/0f0e", true},
		{"http://edge.preview.test/app.js", false},
		{"ws://edge.preview.test/socket", false},
		{"https://cdn.assets.test:8443/x.css", false},
		{"https://blocked.example/x.js", false},
		{"https://fonts.test/f.woff2", false},
		{"https://127.0.0.1/x", false},
		{"https://[::1]/x", false},
		{"ftp://cdn.assets.test/x", false},
		{"file:///etc/passwd", false},
		{"chrome-extension://abc/x.js", false},
		{"https://user@cdn.assets.test/x", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := policy.SubresourceAllowed(tc.url); got != tc.want {
			t.Errorf("subresource %q: got %v want %v", tc.url, got, tc.want)
		}
	}
}

func TestConnectTargets(t *testing.T) {
	policy := testPolicy(t)
	cases := []struct {
		target string
		want   bool
	}{
		{"edge.preview.test:443", true},
		{"cdn.assets.test:443", true},
		{"z.fonts.test:443", true},
		{"edge.preview.test:80", false},
		{"edge.preview.test", false},
		{"edge.preview.test:0443", false},
		{"blocked.example:443", false},
		{"127.0.0.1:443", false},
		{"[::1]:443", false},
		{"EDGE.preview.test:443", false},
		{"edge.preview.test.:443", false},
		{":443", false},
	}
	for _, tc := range cases {
		if got := policy.ConnectAllowed(tc.target); got != tc.want {
			t.Errorf("connect %q: got %v want %v", tc.target, got, tc.want)
		}
	}
}

func TestPolicyIsFixedAtConstruction(t *testing.T) {
	hosts := []string{"cdn.assets.test"}
	policy, err := NewPolicy("https://edge.preview.test", hosts)
	if err != nil {
		t.Fatal(err)
	}
	hosts[0] = "blocked.example"
	if !policy.ConnectAllowed("cdn.assets.test:443") || policy.ConnectAllowed("blocked.example:443") {
		t.Fatal("policy follows the caller's slice")
	}
}
