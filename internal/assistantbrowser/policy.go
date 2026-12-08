package assistantbrowser

import (
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"
)

var (
	errPolicyOrigin = errors.New("assistant browser: navigation origin is not an https origin")
	errPolicyHost   = errors.New("assistant browser: subresource host is invalid")
	policyHostRule  = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)
)

type Policy struct {
	navigationHost string
	exactHosts     map[string]struct{}
	wildcardBases  []string
}

func NewPolicy(origin string, subresourceHosts []string) (Policy, error) {
	host, ok := strings.CutPrefix(origin, "https://")
	if !ok || !policyHostRule.MatchString(host) {
		return Policy{}, errPolicyOrigin
	}
	policy := Policy{navigationHost: host, exactHosts: map[string]struct{}{host: {}}}
	for _, raw := range subresourceHosts {
		if base, wildcard := strings.CutPrefix(raw, "*."); wildcard {
			if !policyHostRule.MatchString(base) {
				return Policy{}, errPolicyHost
			}
			policy.wildcardBases = append(policy.wildcardBases, "."+base)
			continue
		}
		if !policyHostRule.MatchString(raw) {
			return Policy{}, errPolicyHost
		}
		policy.exactHosts[raw] = struct{}{}
	}
	return policy, nil
}

func (p Policy) NavigationHost() string { return p.navigationHost }

func (p Policy) DocumentAllowed(raw string) bool {
	host, scheme, ok := splitNetworkURL(raw)
	return ok && scheme == "https" && host == p.navigationHost
}

func (p Policy) SubresourceAllowed(raw string) bool {
	if strings.HasPrefix(raw, "data:") || strings.HasPrefix(raw, "blob:") {
		return true
	}
	host, scheme, ok := splitNetworkURL(raw)
	return ok && (scheme == "https" || scheme == "wss") && p.hostAllowed(host)
}

func (p Policy) ConnectAllowed(target string) bool {
	host, port, err := net.SplitHostPort(target)
	return err == nil && port == "443" && p.hostAllowed(host)
}

func (p Policy) hostAllowed(host string) bool {
	if !policyHostRule.MatchString(host) {
		return false
	}
	if _, ok := p.exactHosts[host]; ok {
		return true
	}
	for _, base := range p.wildcardBases {
		if strings.HasSuffix(host, base) && len(host) > len(base) {
			return true
		}
	}
	return false
}

func splitNetworkURL(raw string) (string, string, bool) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User != nil || parsed.Opaque != "" {
		return "", "", false
	}
	port := parsed.Port()
	if port != "" && port != "443" {
		return "", "", false
	}
	host := parsed.Hostname()
	if !policyHostRule.MatchString(host) {
		return "", "", false
	}
	return host, parsed.Scheme, true
}
