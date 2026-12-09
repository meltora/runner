package netclass

import "net/netip"

func PublicForPreview(address netip.Addr) bool {
	return Public(address) && PublicUnwrappingIPv4(address)
}
