// Copyright the docker-net-dhcp contributors.
// SPDX-License-Identifier: GPL-3.0-only

package dhcp

import (
	"net/netip"
	"testing"

	"github.com/claymore666/dhcp-golib/proto"
)

func tokenOpts6(t *testing.T, tok [8]byte) *DHCPClientOptions {
	t.Helper()
	o := testOpts6(t)
	o.Mode6 = proto.Mode6SLAAC
	o.MAC = append([]byte(nil), iidTestMAC...)
	o.IPv6IID = proto.IIDModeToken
	o.IPv6IIDToken = tok
	return o
}

func TestBuildParams6_TokenFormsThePrefixPlusTheTokenOverTwoPrefixes(t *testing.T) {
	for _, tc := range []struct{ token, prefix string }{
		{"::53", "2001:db8:1::"},
		{"::53", "2001:db8:2::"},
		{"::200:1234:5678:9abc", "2001:db8:1::"},
		{"::1:2:3:4", "fd00:1::"},
	} {
		b := netip.MustParseAddr(tc.token).As16()
		p, err := buildParams6(tokenOpts6(t, [8]byte(b[8:])), false)
		if err != nil {
			t.Fatalf("buildParams6: %v", err)
		}
		if p.IID != proto.IIDModeToken || p.IIDToken != [8]byte(b[8:]) {
			t.Fatalf("Params6 carries mode %v token %x, want token %x (#1456)", p.IID, p.IIDToken, b[8:])
		}
		want := netip.MustParseAddr(tc.prefix).As16()
		copy(want[8:], b[8:])
		if got := formedAddress(t, p, tc.prefix); got != netip.AddrFrom16(want) {
			t.Errorf("token %s on %s/64 formed %s, want %s", tc.token, tc.prefix, got, netip.AddrFrom16(want))
		}
	}
}

func TestBuildParams6_TokenIsIgnoredUnderTheOtherModes(t *testing.T) {
	for _, m := range []proto.IIDMode{proto.IIDModeEUI64, proto.IIDModeStablePrivacy} {
		o := stableOpts6(t)
		o.IPv6IID = m
		o.IPv6IIDToken = [8]byte{0, 0, 0, 0, 0, 0, 0, 0x53}
		p, err := buildParams6(o, false)
		if err != nil {
			t.Fatalf("buildParams6: %v", err)
		}
		if p.IID != m || p.IIDToken != ([8]byte{}) {
			t.Errorf("mode %v carried token %x into Params6; only the token mode reads the field (#1456)", m, p.IIDToken)
		}
	}
}

func TestBuildParams6_ZeroTokenIsRefusedByTheLibrary(t *testing.T) {
	p, err := buildParams6(tokenOpts6(t, [8]byte{}), false)
	if err != nil {
		t.Fatalf("buildParams6: %v", err)
	}
	if _, err := proto.New6(p); err == nil {
		t.Error("New6 accepted the token mode with a zero token, the subnet-router anycast identifier (RFC 5453 section 3)")
	}
}
