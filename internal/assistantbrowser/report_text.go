package assistantbrowser

import (
	"net/url"
	"strings"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const unknownEngineVersion = "unknown"

func engineVersion(product string) string {
	_, version, found := strings.Cut(product, "/")
	if !found {
		version = product
	}
	var builder strings.Builder
	for _, r := range version {
		if builder.Len() == v1.AssistantBrowserMaxEngineVersionLength {
			break
		}
		if r < 0x80 && (r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r == '.' || r == '+' || r == '-') {
			builder.WriteRune(r)
		}
	}
	if builder.Len() == 0 {
		return unknownEngineVersion
	}
	return builder.String()
}

func reportedPath(raw, authPath string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "/"
	}
	path := parsed.EscapedPath()
	if path == "" {
		path = "/"
	}
	if path == authPath || parsed.RawQuery == "" {
		return truncateUTF8(path, v1.AssistantBrowserMaxPathBytes)
	}
	return truncateUTF8(path+"?"+parsed.RawQuery, v1.AssistantBrowserMaxPathBytes)
}

var unreachableNavigationErrors = map[string]struct{}{
	"net::ERR_ADDRESS_UNREACHABLE":                  {},
	"net::ERR_CONNECTION_CLOSED":                    {},
	"net::ERR_CONNECTION_FAILED":                    {},
	"net::ERR_CONNECTION_REFUSED":                   {},
	"net::ERR_CONNECTION_RESET":                     {},
	"net::ERR_CONNECTION_TIMED_OUT":                 {},
	"net::ERR_EMPTY_RESPONSE":                       {},
	"net::ERR_HTTP_RESPONSE_CODE_FAILURE":           {},
	"net::ERR_INTERNET_DISCONNECTED":                {},
	"net::ERR_NAME_NOT_RESOLVED":                    {},
	"net::ERR_PROXY_CONNECTION_FAILED":              {},
	"net::ERR_TIMED_OUT":                            {},
	"net::ERR_TUNNEL_CONNECTION_FAILED":             {},
	"net::ERR_NETWORK_CHANGED":                      {},
	"net::ERR_SOCKET_NOT_CONNECTED":                 {},
	"net::ERR_NAME_RESOLUTION_FAILED":               {},
	"net::ERR_CONNECTION_ABORTED":                   {},
	"net::ERR_INVALID_HTTP_RESPONSE":                {},
	"net::ERR_UNEXPECTED_PROXY_AUTH":                {},
	"net::ERR_PROXY_CERTIFICATE_INVALID":            {},
	"net::ERR_MANDATORY_PROXY_CONFIGURATION_FAILED": {},
}

func navigationErrorCode(errorText string) string {
	if _, ok := unreachableNavigationErrors[errorText]; ok {
		return failurePreviewUnreachable
	}
	return failureNavigationFailed
}
