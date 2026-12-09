package netclass

import (
	"math/rand/v2"
	"net/netip"
	"testing"
)

func TestPublicForPreviewRefusesNAT64And6to4AndTheUnwrappedForms(t *testing.T) {
	for _, address := range []string{
		"64:ff9b::808:808", "2002:808:808::1", "64:ff9b::a00:1", "2002:a9fe:a9fe::1",
		"::127.0.0.1", "::10.0.0.1", "::ffff:0:127.0.0.1", "fec0::1",
		"::ffff:93.184.216.34%eth0", "::ffff:10.0.0.1%eth0",
	} {
		if PublicForPreview(netip.MustParseAddr(address)) {
			t.Errorf("PublicForPreview(%s) accepted", address)
		}
	}
	if PublicForPreview(netip.Addr{}) {
		t.Fatal("invalid address accepted")
	}
}

func TestPublicForPreviewAcceptsPublicAddresses(t *testing.T) {
	for _, address := range []string{"93.184.216.34", "::ffff:93.184.216.34", "2606:4700::1111"} {
		if !PublicForPreview(netip.MustParseAddr(address)) {
			t.Errorf("PublicForPreview(%s) refused", address)
		}
	}
}

func TestPublicForPreviewAcceptsOnlyWhatBothPoliciesAccept(t *testing.T) {
	random := rand.New(rand.NewPCG(16, 5))
	for _, address := range parityAddresses(random) {
		for _, candidate := range []netip.Addr{address, address.WithZone("eth0")} {
			want := Public(candidate) && PublicUnwrappingIPv4(candidate)
			if got := PublicForPreview(candidate); got != want {
				t.Errorf("PublicForPreview(%s) = %v, Public %v, PublicUnwrappingIPv4 %v",
					candidate, got, Public(candidate), PublicUnwrappingIPv4(candidate))
			}
		}
	}
}
