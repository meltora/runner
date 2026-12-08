package assistantbrowser

import (
	"net/netip"

	"github.com/example/app-runner/internal/netclass"
)

func publicAddress(addr netip.Addr) bool {
	return netclass.PublicUnwrappingIPv4(addr)
}
