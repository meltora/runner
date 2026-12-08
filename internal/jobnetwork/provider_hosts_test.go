package jobnetwork

import (
	"slices"
	"strings"
	"testing"
)

func TestProviderHostsAreFixedExactHosts(t *testing.T) {
	for provider, want := range map[string][]string{
		"claude": {"api.anthropic.com", "platform.claude.com", "console.anthropic.com", "claude.ai"},
		"codex":  {"api.openai.com", "chatgpt.com", "ab.chatgpt.com", "auth.openai.com"},
	} {
		got := ProviderHosts(provider)
		if !slices.Equal(got, want) {
			t.Fatalf("%s hosts = %v, want %v", provider, got, want)
		}
		for _, host := range got {
			if strings.ContainsAny(host, "*/: ") || host != strings.ToLower(host) {
				t.Fatalf("%s host %q is not an exact lowercase host", provider, host)
			}
		}
		got[0] = "changed"
		if ProviderHosts(provider)[0] == "changed" {
			t.Fatal("ProviderHosts returned the shared slice")
		}
	}
	if ProviderHosts("opencode") != nil || ProxySupported("opencode") || !ProxySupported("claude") || !ProxySupported("codex") {
		t.Fatal("opencode must have no provider proxy allowlist")
	}
}

func TestProviderAPIHost(t *testing.T) {
	if ProviderAPIHost("claude") != "api.anthropic.com" || ProviderAPIHost("codex") != "api.openai.com" || ProviderAPIHost("opencode") != "" {
		t.Fatal("unexpected provider API hosts")
	}
}

func TestReachabilitySummary(t *testing.T) {
	want := "jobs can reach only Claude Code's hosts (api.anthropic.com, platform.claude.com, console.anthropic.com, claude.ai) through the runner's proxy; everything else, including package registries such as npm and PyPI, is blocked"
	if got := ReachabilitySummary("claude"); got != want {
		t.Fatalf("summary = %q", got)
	}
	if got := ReachabilitySummary("codex"); !strings.HasPrefix(got, "jobs can reach only Codex's hosts (api.openai.com, chatgpt.com, ab.chatgpt.com, auth.openai.com)") {
		t.Fatalf("summary = %q", got)
	}
}

func TestDefaultMode(t *testing.T) {
	if DefaultMode("claude") != ModeProviderProxy || DefaultMode("codex") != ModeProviderProxy || DefaultMode("opencode") != ModeNone {
		t.Fatal("unexpected default modes")
	}
	if DefaultModeFor("claude", "direct") != ModeNone || DefaultModeFor("opencode", "direct") != ModeNone {
		t.Fatal("direct isolation must default to none")
	}
	if DefaultModeFor("claude", "docker") != ModeProviderProxy || DefaultModeFor("opencode", "docker") != ModeNone {
		t.Fatal("docker isolation must use the provider default")
	}
}

func TestSupportedModes(t *testing.T) {
	if !slices.Equal(SupportedModes(), []string{"none", "provider_proxy", "restricted"}) {
		t.Fatalf("modes = %v", SupportedModes())
	}
}
