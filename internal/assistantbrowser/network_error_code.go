package assistantbrowser

import "strings"

const (
	networkCodeDNS         = "dns"
	networkCodeConnection  = "connection"
	networkCodeTLS         = "tls"
	networkCodeTimeout     = "timeout"
	networkCodeAborted     = "aborted"
	blockedByClientError   = "net::ERR_BLOCKED_BY_CLIENT"
	inspectorBlockedReason = "inspector"
)

var networkErrorCodes = map[string]string{
	"net::ERR_BLOCKED_BY_ADMINISTRATOR":             networkCodeBlocked,
	"net::ERR_TUNNEL_CONNECTION_FAILED":             networkCodeBlocked,
	"net::ERR_PROXY_CONNECTION_FAILED":              networkCodeBlocked,
	"net::ERR_PROXY_AUTH_UNSUPPORTED":               networkCodeBlocked,
	"net::ERR_PROXY_AUTH_REQUESTED":                 networkCodeBlocked,
	"net::ERR_UNEXPECTED_PROXY_AUTH":                networkCodeBlocked,
	"net::ERR_PROXY_CERTIFICATE_INVALID":            networkCodeBlocked,
	"net::ERR_MANDATORY_PROXY_CONFIGURATION_FAILED": networkCodeBlocked,
	"net::ERR_NAME_NOT_RESOLVED":                    networkCodeDNS,
	"net::ERR_NAME_RESOLUTION_FAILED":               networkCodeDNS,
	"net::ERR_DNS_TIMED_OUT":                        networkCodeDNS,
	"net::ERR_TIMED_OUT":                            networkCodeTimeout,
	"net::ERR_CONNECTION_TIMED_OUT":                 networkCodeTimeout,
	"net::ERR_ABORTED":                              networkCodeAborted,
}

func networkErrorCode(errorText string) string {
	if errorText == blockedByClientError {
		return ""
	}
	if code, ok := networkErrorCodes[errorText]; ok {
		return code
	}
	if strings.HasPrefix(errorText, "net::ERR_CERT_") || strings.HasPrefix(errorText, "net::ERR_SSL_") || strings.Contains(errorText, "_TLS_") || errorText == "net::ERR_BAD_SSL_CLIENT_AUTH_CERT" {
		return networkCodeTLS
	}
	return networkCodeConnection
}
