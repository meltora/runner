package netclass

import (
	"math/rand/v2"
	"net/netip"
	"slices"
	"testing"
)

func TestDeniedSpecialRangesKeepTheirExactSet(t *testing.T) {
	want := []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24",
		"203.0.113.0/24", "240.0.0.0/4", "64:ff9b:1::/48", "64:ff9b::/96", "100::/64", "2001::/32",
		"2001:db8::/32", "2002::/16",
	}
	got := make([]string, 0, len(DeniedSpecialRanges))
	for _, prefix := range DeniedSpecialRanges {
		got = append(got, prefix.String())
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("DeniedSpecialRanges %v, want %v", got, want)
	}
}

func TestPublicKeepsItsBehaviourOnTheFormsThePoliciesTreatDifferently(t *testing.T) {
	for address, want := range map[string]bool{
		"::127.0.0.1":               true,
		"::10.0.0.1":                true,
		"::8.8.8.8":                 true,
		"::ffff:0:127.0.0.1":        true,
		"::ffff:0:8.8.8.8":          true,
		"fec0::1":                   true,
		"feff:ffff::1":              true,
		"64:ff9b::808:808":          false,
		"64:ff9b::a9fe:a9fe":        false,
		"2002:808:808::1":           false,
		"2002:a9fe:a9fe::1":         false,
		"::ffff:93.184.216.34%eth0": true,
		"::ffff:10.0.0.1%eth0":      false,
		"2606:4700::1111%eth0":      false,
		"2001:0:4136:e378::1":       false,
	} {
		if got := Public(netip.MustParseAddr(address)); got != want {
			t.Errorf("Public(%s) = %v, want %v", address, got, want)
		}
	}
}

func TestPublicUnwrappingIPv4RefusesTheBrowserProxyClasses(t *testing.T) {
	for _, address := range []string{
		"10.1.2.3", "172.16.0.1", "192.168.1.1", "127.0.0.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "0.1.2.3",
		"192.0.0.8", "192.0.2.1", "198.18.0.1", "198.19.255.255", "198.51.100.1", "203.0.113.1", "240.0.0.1",
		"255.255.255.255", "224.0.0.1",
		"::", "::1", "fe80::1", "fe80::1%eth0", "fd00::1", "fd00:ec2::254", "ff02::1", "ff01::1", "fec0::1", "feff:ffff::1",
		"64:ff9b:1::1", "64:ff9b:1::8.8.8.8", "100::1", "2001::1", "2001:0:4136:e378:8000:63bf:3fff:fdd2", "2001:db8::1",
		"::ffff:10.0.0.1", "::ffff:169.254.169.254", "::ffff:100.64.0.1", "::ffff:127.0.0.1", "::ffff:192.0.2.1",
		"::127.0.0.1", "::10.0.0.1", "::169.254.169.254",
		"::ffff:0:127.0.0.1", "::ffff:0:10.0.0.1", "::ffff:0:192.0.2.1",
		"64:ff9b::a9fe:a9fe", "64:ff9b::7f00:1", "64:ff9b::c000:201",
		"2002:a9fe:a9fe::1", "2002:7f00:1::1", "2002:c612:1::1",
		"2606:4700::1111%eth0", "::ffff:93.184.216.34%eth0", "::ffff:10.0.0.1%eth0", "::ffff:0:8.8.8.8%eth0", "::8.8.8.8%eth0",
	} {
		if PublicUnwrappingIPv4(netip.MustParseAddr(address)) {
			t.Errorf("PublicUnwrappingIPv4(%s) accepted", address)
		}
	}
	if PublicUnwrappingIPv4(netip.Addr{}) {
		t.Fatal("invalid address accepted")
	}
}

func TestPublicUnwrappingIPv4AcceptsPublicAddressesAndTheirEmbeddedForms(t *testing.T) {
	for _, address := range []string{
		"93.184.216.34", "8.8.8.8", "1.1.1.1", "100.63.255.255", "100.128.0.1", "172.15.255.255", "172.32.0.1",
		"192.0.1.255", "192.0.3.0", "198.17.255.255", "198.20.0.0",
		"2001:4860:4860::8888", "2606:4700::1111", "2001:200::1", "2001:db9::1", "100:0:0:1::1",
		"::ffff:8.8.8.8", "::8.8.8.8", "::ffff:0:8.8.8.8", "64:ff9b::808:808", "2002:808:808::1",
	} {
		if !PublicUnwrappingIPv4(netip.MustParseAddr(address)) {
			t.Errorf("PublicUnwrappingIPv4(%s) refused", address)
		}
	}
}

var embeddedForms = []struct {
	prefix netip.Prefix
	offset int
}{
	{netip.MustParsePrefix("::/96"), 12},
	{netip.MustParsePrefix("::ffff:0:0:0/96"), 12},
	{netip.MustParsePrefix("64:ff9b::/96"), 12},
	{netip.MustParsePrefix("2002::/16"), 2},
}

var siteLocal = netip.MustParsePrefix("fec0::/10")

func parityAddresses(random *rand.Rand) []netip.Addr {
	var addresses []netip.Addr
	seeds := slices.Concat(DeniedSpecialRanges, []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("169.254.0.0/16"),
		netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("224.0.0.0/4"),
		netip.MustParsePrefix("::/96"), netip.MustParsePrefix("::ffff:0:0/96"), netip.MustParsePrefix("::ffff:0:0:0/96"),
		netip.MustParsePrefix("fc00::/7"), netip.MustParsePrefix("fe80::/10"), siteLocal, netip.MustParsePrefix("ff00::/8"),
		netip.MustParsePrefix("2000::/3"), netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("::/0"),
	})
	for _, prefix := range seeds {
		for range 200 {
			addresses = append(addresses, randomIn(random, prefix))
		}
	}
	for _, form := range embeddedForms {
		for _, inner := range []string{"8.8.8.8", "93.184.216.34", "127.0.0.1", "10.0.0.1", "169.254.169.254", "100.64.0.1", "192.0.2.1", "198.18.0.1", "240.0.0.1", "0.0.0.1"} {
			bytes := form.prefix.Addr().As16()
			copy(bytes[form.offset:form.offset+4], netip.MustParseAddr(inner).AsSlice())
			addresses = append(addresses, netip.AddrFrom16(bytes))
		}
	}
	return addresses
}

func randomIn(random *rand.Rand, prefix netip.Prefix) netip.Addr {
	raw := prefix.Addr().AsSlice()
	for i := range raw {
		raw[i] = byte(random.UintN(256))
	}
	bits := prefix.Bits()
	base := prefix.Addr().AsSlice()
	for i := range raw {
		switch {
		case bits >= 8:
			raw[i] = base[i]
			bits -= 8
		case bits > 0:
			mask := byte(0xff << (8 - bits))
			raw[i] = base[i]&mask | raw[i]&^mask
			bits = 0
		}
	}
	address, _ := netip.AddrFromSlice(raw)
	return address
}

func TestThePoliciesAgreeOutsideTheEmbeddedFormsAndSiteLocal(t *testing.T) {
	random := rand.New(rand.NewPCG(16, 4))
	for _, address := range parityAddresses(random) {
		unwrapped := PublicUnwrappingIPv4(address)
		unmapped := address.Unmap()
		if siteLocal.Contains(unmapped) {
			if unwrapped {
				t.Errorf("%s: site-local accepted", address)
			}
			continue
		}
		embedded := false
		for _, form := range embeddedForms {
			if !unmapped.Is6() || !form.prefix.Contains(unmapped) || unmapped.IsLoopback() || unmapped.IsUnspecified() {
				continue
			}
			embedded = true
			bytes := unmapped.As16()
			inner := netip.AddrFrom4([4]byte(bytes[form.offset : form.offset+4]))
			if unwrapped != Public(inner) {
				t.Errorf("%s: unwrapped %v, inner %s public %v", address, unwrapped, inner, Public(inner))
			}
		}
		if !embedded && unwrapped != Public(address) {
			t.Errorf("%s: unwrapped %v, Public %v", address, unwrapped, Public(address))
		}
	}
}
