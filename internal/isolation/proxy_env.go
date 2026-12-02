package isolation

import (
	"fmt"
	"net/netip"
	"net/url"
)

const proxyBypass = "localhost,127.0.0.1,our-preview"

func proxyEnvironment(proxyURL string) ([]string, error) {
	if proxyURL == "" {
		return nil, nil
	}
	parsed, err := url.Parse(proxyURL)
	if err != nil || parsed.Scheme != "http" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Port() == "" {
		return nil, fmt.Errorf("the provider proxy must be an http://ip:port address")
	}
	if _, err := netip.ParseAddrPort(parsed.Host); err != nil {
		return nil, fmt.Errorf("the provider proxy must be an http://ip:port address")
	}
	return []string{
		"-e", "HTTPS_PROXY=" + proxyURL,
		"-e", "https_proxy=" + proxyURL,
		"-e", "NO_PROXY=" + proxyBypass,
		"-e", "no_proxy=" + proxyBypass,
	}, nil
}
