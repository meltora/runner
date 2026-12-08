package jobnetwork

import (
	"slices"
	"strings"
)

const (
	ModeNone          = "none"
	ModeRestricted    = "restricted"
	ModeProviderProxy = "provider_proxy"
)

type providerAllowlist struct {
	displayName string
	apiHost     string
	hosts       []string
}

var providerAllowlists = map[string]providerAllowlist{
	"claude": {
		displayName: "Claude Code",
		apiHost:     "api.anthropic.com",
		hosts:       []string{"api.anthropic.com", "platform.claude.com", "console.anthropic.com", "claude.ai"},
	},
	"codex": {
		displayName: "Codex",
		apiHost:     "api.openai.com",
		hosts:       []string{"api.openai.com", "chatgpt.com", "ab.chatgpt.com", "auth.openai.com"},
	},
}

func SupportedModes() []string {
	return []string{ModeNone, ModeProviderProxy, ModeRestricted}
}

func ProxySupported(provider string) bool {
	_, ok := providerAllowlists[provider]
	return ok
}

func DefaultMode(provider string) string {
	if ProxySupported(provider) {
		return ModeProviderProxy
	}
	return ModeNone
}

func DefaultModeFor(provider, isolation string) string {
	if isolation == "direct" {
		return ModeNone
	}
	return DefaultMode(provider)
}

func ProviderHosts(provider string) []string {
	allowlist, ok := providerAllowlists[provider]
	if !ok {
		return nil
	}
	return slices.Clone(allowlist.hosts)
}

func ProviderAPIHost(provider string) string {
	return providerAllowlists[provider].apiHost
}

func ReachabilitySummary(provider string) string {
	allowlist, ok := providerAllowlists[provider]
	if !ok {
		return "the provider proxy has no allowed hosts for provider " + provider + "; jobs can reach nothing"
	}
	return "jobs can reach only " + allowlist.displayName + "'s hosts (" + strings.Join(allowlist.hosts, ", ") +
		") through the runner's proxy; everything else, including package registries such as npm and PyPI, is blocked"
}
