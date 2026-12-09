package netclass

import "net/netip"

type embeddedIPv4 struct {
	prefix netip.Prefix
	offset int
}

type policy struct {
	denied   func(netip.Addr) bool
	embedded []embeddedIPv4
}

var unwrappingDeniedRanges = append([]netip.Prefix{netip.MustParsePrefix("fec0::/10")}, specialUseRanges...)

var unwrappingPolicy = policy{
	denied: func(address netip.Addr) bool { return inAny(unwrappingDeniedRanges, address) },
	embedded: []embeddedIPv4{
		{netip.MustParsePrefix("::/96"), 12},
		{netip.MustParsePrefix("::ffff:0:0:0/96"), 12},
		{netip.MustParsePrefix("64:ff9b::/96"), 12},
		{netip.MustParsePrefix("2002::/16"), 2},
	},
}

func PublicUnwrappingIPv4(address netip.Addr) bool {
	return address.Zone() == "" && unwrappingPolicy.public(address)
}

func (p policy) public(address netip.Addr) bool {
	address = address.Unmap()
	if !address.IsValid() || address.Zone() != "" || address.IsUnspecified() || address.IsLoopback() ||
		address.IsLinkLocalUnicast() || address.IsLinkLocalMulticast() || address.IsMulticast() ||
		address.IsPrivate() || !address.IsGlobalUnicast() || p.denied(address) {
		return false
	}
	if !address.Is6() {
		return true
	}
	bytes := address.As16()
	for _, form := range p.embedded {
		if form.prefix.Contains(address) {
			return p.public(netip.AddrFrom4([4]byte(bytes[form.offset : form.offset+4])))
		}
	}
	return true
}
