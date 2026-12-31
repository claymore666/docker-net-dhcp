// Copyright the docker-net-dhcp contributors.
// SPDX-License-Identifier: GPL-3.0-only

package plugin

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	dContainer "github.com/moby/moby/api/types/container"
	dNetwork "github.com/moby/moby/api/types/network"

	"github.com/claymore666/dhcp-golib/proto"

	"github.com/claymore666/docker-net-dhcp/v2/pkg/dhcp"
)

var tok53 = [8]byte{0, 0, 0, 0, 0, 0, 0, 0x53}

func tokBridge(mode string) DHCPNetworkOptions {
	return DHCPNetworkOptions{Mode: ModeBridge, Bridge: "br-cid-none", IPv6Mode: mode}
}

func tokOpt(v string) map[string]interface{} { return map[string]interface{}{"ipv6_token": v} }

func TestParseIPv6TokenOption(t *testing.T) {
	for _, tc := range []struct {
		name    string
		in      map[string]interface{}
		want    [8]byte
		errWant []string
	}{
		{name: "absent", in: map[string]interface{}{"ip": "192.0.2.5"}},
		{name: "the ::53 form", in: tokOpt("::53"), want: tok53},
		{name: "upper case key", in: map[string]interface{}{"IPV6_TOKEN": "::53"}, want: tok53},
		{name: "mixed case key", in: map[string]interface{}{"Ipv6_Token": "::53"}, want: tok53},
		{name: "empty is unset, as Compose sends an unset variable", in: tokOpt("")},
		{name: "an empty spelling beside a set one", in: map[string]interface{}{"ipv6_token": "", "IPV6_TOKEN": "::53"}, want: tok53},
		{name: "two spellings of one token", in: map[string]interface{}{"ipv6_token": "::53", "IPV6_TOKEN": "::0:0:0:53"}, want: tok53},
		{name: "all 64 bits", in: tokOpt("::200:1234:5678:9abc"), want: [8]byte{0x02, 0, 0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc}},
		{name: "two spellings that differ", in: map[string]interface{}{"ipv6_token": "::53", "IPV6_TOKEN": "::54"},
			errWant: []string{"conflicting", "IPV6_TOKEN", "::53", "::54"}},
		{name: "a prefix in the upper 64 bits", in: tokOpt("2001:db8::53"), errWant: []string{`"2001:db8::53"`, "above the low 64"}},
		{name: "zero", in: tokOpt("::"), errWant: []string{`"::"`, "RFC 5453"}},
		{name: "reserved anycast range start", in: tokOpt("::fdff:ffff:ffff:ff80"), errWant: []string{`"::fdff:ffff:ffff:ff80"`, "RFC 5453"}},
		{name: "reserved anycast range end", in: tokOpt("::fdff:ffff:ffff:ffff"), errWant: []string{`"::fdff:ffff:ffff:ffff"`, "RFC 5453"}},
		{name: "reserved IANA Ethernet block", in: tokOpt("::200:5eff:fe00:53"), errWant: []string{`"::200:5eff:fe00:53"`, "RFC 5453"}},
		{name: "a zone", in: tokOpt("::53%eth0"), errWant: []string{`"::53%eth0"`}},
		{name: "IPv4", in: tokOpt("192.0.2.53"), errWant: []string{`"192.0.2.53"`, "not an IPv6 address"}},
		{name: "not an address", in: tokOpt("53"), errWant: []string{`"53"`, "not an IPv6 address"}},
		{name: "not a string", in: map[string]interface{}{"ipv6_token": 53}, errWant: []string{"expected a string"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseIPv6TokenOption(tc.in)
			if tc.errWant == nil {
				if err != nil || got != tc.want {
					t.Fatalf("= %x, %v, want %x", got, err, tc.want)
				}
				return
			}
			if err == nil {
				t.Fatalf("= %x, want a refusal", got)
			}
			for _, w := range append(tc.errWant, "ipv6_token") {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("the refusal %q does not name %q", err, w)
				}
			}
		})
	}
}

// tokApply runs the create path's token step alone; a create that fails later drops the hint and the claim (#1183).
func tokApply(t *testing.T, p *Plugin, ep string, options map[string]interface{}) (DHCPNetworkOptions, error) {
	t.Helper()
	opts, err := p.netOptions(context.Background(), cidNetwork)
	if err != nil {
		t.Fatalf("netOptions: %v", err)
	}
	err = p.applyEndpointIPv6Token(context.Background(), CreateEndpointRequest{NetworkID: cidNetwork, EndpointID: ep, Options: options}, &opts, false)
	return opts, err
}

func TestApplyEndpointIPv6Token_EachEndpointCarriesItsOwnToken(t *testing.T) {
	p := cidPlugin(t, tokBridge("slaac"))
	for _, tc := range []struct {
		ep, v string
		want  [8]byte
	}{{"ep-a", "::53", tok53}, {"ep-b", "::54", [8]byte{7: 0x54}}, {"ep-c", "", [8]byte{}}} {
		opts, err := tokApply(t, p, tc.ep, tokOpt(tc.v))
		if err != nil {
			t.Fatalf("%s with ipv6_token=%q: %v", tc.ep, tc.v, err)
		}
		if opts.ipv6Token != tc.want || p.joinHints[tc.ep].IPv6Token != tc.want {
			t.Errorf("%s runs token %x and carries %x to Join, want %x: one container's token must not reach another (#1456)",
				tc.ep, opts.ipv6Token, p.joinHints[tc.ep].IPv6Token, tc.want)
		}
	}
}

func TestNewJoinManager_TakesTheTokenFromTheHint(t *testing.T) {
	p := cidPlugin(t, tokBridge("slaac"))
	r := JoinRequest{NetworkID: cidNetwork, EndpointID: "ep-a"}
	m := p.newJoinManager(r, tokBridge("slaac"), joinHint{IPv6Token: tok53}, JoinResponse{})
	if iid, err := m.opts.effectiveIID(); err != nil || iid != proto.IIDModeToken || m.opts.ipv6Token != tok53 {
		t.Errorf("the persistent client runs %v with token %x (%v), want token mode with %x", iid, m.opts.ipv6Token, err, tok53)
	}
	m = p.newJoinManager(r, tokBridge("slaac"), joinHint{}, JoinResponse{})
	if iid, _ := m.opts.effectiveIID(); iid != proto.IIDModeEUI64 {
		t.Errorf("with no token the persistent client runs %v, want the network's eui64", iid)
	}
}

func TestV6Wiring_TheTokenWinsOverTheNetworkIIDAndReadsNoSecret(t *testing.T) {
	id6 := dhcp.Identity6{DUID: []byte{0, 4, 1, 2, 3, 4}, IAID: 1}
	for _, iid := range []string{"", "eui64", "stable-privacy"} {
		withStateDir(t, filepath.Join(t.TempDir(), "gone"))
		opts := DHCPNetworkOptions{Bridge: "br0", IPv6Mode: "slaac", IPv6IID: iid, ipv6Token: tok53}
		var base dhcp.DHCPClientOptions
		if err := (&Plugin{}).v6Wiring(&base, opts, id6, "rec-1", "", "e", "n"); err != nil {
			t.Fatalf("ipv6_iid=%q: v6Wiring: %v (the token needs no secret file)", iid, err)
		}
		if base.IPv6IID != proto.IIDModeToken || base.IPv6IIDToken != tok53 || base.IPv6IIDSecret != nil {
			t.Errorf("ipv6_iid=%q plus a token: the client runs %v with token %x and secret %x, want the token and no secret",
				iid, base.IPv6IID, base.IPv6IIDToken, base.IPv6IIDSecret)
		}
	}
	// The other direction: without a token the network's stable-privacy runs with its secret.
	withStateDir(t, t.TempDir())
	var base dhcp.DHCPClientOptions
	opts := DHCPNetworkOptions{Bridge: "br0", IPv6Mode: "slaac", IPv6IID: "stable-privacy"}
	if err := (&Plugin{}).v6Wiring(&base, opts, id6, "rec-1", "", "e", "n"); err != nil {
		t.Fatalf("v6Wiring: %v", err)
	}
	if base.IPv6IID != proto.IIDModeStablePrivacy || len(base.IPv6IIDSecret) == 0 || base.IPv6IIDToken != ([8]byte{}) {
		t.Errorf("a stable-privacy endpoint with no token runs %v, secret %d bytes, token %x", base.IPv6IID, len(base.IPv6IIDSecret), base.IPv6IIDToken)
	}
}

func TestCreateEndpoint_TokenRefusedWhereTheNetworkFormsNoSLAACAddress(t *testing.T) {
	for _, mode := range []string{"off", "dhcp"} {
		p := cidPlugin(t, tokBridge(mode))
		err := cidCreate(p, "ep-a", tokOpt("::53"))
		if err == nil || reachedBridge(err) {
			t.Fatalf("ipv6_mode=%s: a token was accepted on a network that forms no SLAAC address: %v", mode, err)
		}
		for _, want := range []string{"ipv6_token", "ipv6_mode=" + mode} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("the refusal %q does not name %q", err, want)
			}
		}
		if len(p.ipv6TokenClaims) != 0 {
			t.Errorf("ipv6_mode=%s: the refused endpoint left a claim", mode)
		}
	}
	for _, mode := range []string{"slaac", "auto"} {
		if err := cidCreate(cidPlugin(t, tokBridge(mode)), "ep-a", tokOpt("::53")); !reachedBridge(err) {
			t.Errorf("ipv6_mode=%s: a token was refused: %v", mode, err)
		}
	}
}

func TestCreateEndpoint_RefusesATokenAnotherEndpointHolds(t *testing.T) {
	p := cidPlugin(t, tokBridge("slaac"))
	if _, err := tokApply(t, p, cidHolderEP, tokOpt("::53")); err != nil {
		t.Fatalf("holder: %v", err)
	}
	err := cidCreate(p, "ep-second", map[string]interface{}{"IPV6_TOKEN": "::0:53"})
	if err == nil || reachedBridge(err) {
		t.Fatalf("a second endpoint with the same token was not refused before the link: %v", err)
	}
	for _, want := range []string{"::53", cidHolderCt, shortID(cidHolderEP), "ipv6_token"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal %q does not name %q", err, want)
		}
	}
	if _, held := p.ipv6TokenClaims["ep-second"]; held {
		t.Error("the refused endpoint left a claim behind")
	}
	if _, held := p.joinHints["ep-second"]; held {
		t.Error("the refused endpoint left a join hint behind")
	}
	if !reachedBridge(cidCreate(p, "ep-third", tokOpt("::54"))) {
		t.Error("a distinct token did not pass")
	}
	if !reachedBridge(cidCreate(p, "ep-fourth", nil)) {
		t.Error("an endpoint with no token did not pass")
	}
}

func TestCreateEndpoint_SameTokenOnAnotherNetworkPasses(t *testing.T) {
	p := cidPlugin(t, tokBridge("slaac"))
	p.claimIPv6Token(cidHolderEP, ipv6TokenClaim{networkID: "net-other", token: tok53})
	if err := cidCreate(p, "ep-second", tokOpt("::53")); !reachedBridge(err) {
		t.Errorf("a token held on another network was refused: %v", err)
	}
}

func TestCreateEndpoint_FailedCreateReleasesItsTokenClaim(t *testing.T) {
	p := cidPlugin(t, tokBridge("slaac"))
	if err := cidCreate(p, "ep-first", tokOpt("::53")); !reachedBridge(err) {
		t.Fatalf("first create: %v", err)
	}
	if err := cidCreate(p, "ep-second", tokOpt("::53")); !reachedBridge(err) {
		t.Errorf("a failed create's claim refused the next endpoint: %v", err)
	}
}

func TestDeleteEndpoint_ReleasesTheTokenClaim(t *testing.T) {
	p := cidPlugin(t, tokBridge("slaac"))
	p.claimIPv6Token(cidHolderEP, ipv6TokenClaim{networkID: cidNetwork, token: tok53})
	_ = p.DeleteEndpoint(context.Background(), DeleteEndpointRequest{NetworkID: cidNetwork, EndpointID: cidHolderEP})
	if err := cidCreate(p, "ep-second", tokOpt("::53")); !reachedBridge(err) {
		t.Errorf("a removed endpoint's claim still refuses: %v", err)
	}
}

func TestCreateEndpoint_TokenRefusedInIPAMMode(t *testing.T) {
	p, b := ipamFixture(t)
	if err := saveNetwork(ipamTestNetwork, DHCPNetworkOptions{Mode: ModeBridge, Bridge: "br-test", IPv6Mode: "slaac"}, b); err != nil {
		t.Fatalf("saveNetwork: %v", err)
	}
	seedReservation(t, p, b, ipamTestMAC, false)

	_, err := p.CreateEndpoint(context.Background(), CreateEndpointRequest{
		NetworkID: ipamTestNetwork, EndpointID: "ep-ipam-tok",
		Interface: &EndpointInterface{MacAddress: ipamTestMAC, Address: "192.168.99.10/24"},
		Options:   tokOpt("::53"),
	})
	if err == nil || !strings.Contains(err.Error(), "--ipam-driver null") || !strings.Contains(err.Error(), "ipv6_token") {
		t.Fatalf("the option was not refused in IPAM mode: %v", err)
	}
	hw, _ := net.ParseMAC(ipamTestMAC)
	if _, ok := p.ipamReserves.take(ipamReserveKey(b.PoolID, hw)); ok {
		t.Error("the refused endpoint's reservation is still held")
	}
}

func TestNetworkOptions_RefuseANetworkLevelIPv6Token(t *testing.T) {
	for _, key := range []string{"ipv6_token", "ipv6token", "IPv6Token"} {
		if _, err := decodeOpts(map[string]interface{}{"bridge": "br0", "ipv6_mode": "slaac", key: "::53"}); err == nil {
			t.Errorf("-o %s=::53 was accepted at network create; the token is one container's (#1456)", key)
		}
	}
	err := validateIPv6Options(DHCPNetworkOptions{Bridge: "br0", IPv6Mode: "slaac", IPv6IID: "token"}, nil)
	if err == nil || !strings.Contains(err.Error(), "ipv6_token driver option") {
		t.Errorf("-o ipv6_iid=token = %v, want a refusal naming the per-container driver option (#1456)", err)
	}
}

// tokenInspect is a container whose endpoint Docker stored with the given driver options.
func tokenInspect(endpointID string, driverOpts map[string]string) dContainer.InspectResponse {
	return dContainer.InspectResponse{
		State:  &dContainer.State{Running: true, Status: "running", Pid: 4242},
		Config: &dContainer.Config{Hostname: "web"},
		NetworkSettings: &dContainer.NetworkSettings{Networks: map[string]*dNetwork.EndpointSettings{
			"other": {EndpointID: "ep-elsewhere", DriverOpts: map[string]string{"ipv6_token": "::99"}},
			"lan":   {EndpointID: endpointID, DriverOpts: driverOpts},
		}},
	}
}

func TestRecoverOneEndpoint_ReadsTheTokenDockerStoredAndRestoresTheClaim(t *testing.T) {
	p := cidPlugin(t, tokBridge("slaac"))
	p.awaitTimeout = time.Minute
	p.docker = &blockingInspectDocker{fakeDocker: fakeDocker{
		containerResult: map[string]dContainer.InspectResponse{
			"ctr-holder": tokenInspect(cidHolderEP, map[string]string{"IPV6_TOKEN": "::53"}),
		},
	}}
	if _, err := p.recoverOneEndpoint(context.Background(), "ctr-holder", cidNetwork, cidHolderEP, cidMAC,
		"192.168.99.113/24", "", tokBridge("slaac")); err != nil {
		t.Fatalf("recoverOneEndpoint: %v", err)
	}
	p.mu.Lock()
	m := p.persistentDHCP[cidHolderEP]
	claim := p.ipv6TokenClaims[cidHolderEP]
	p.mu.Unlock()
	if m == nil {
		t.Fatal("recovery registered no manager")
	}
	if m.opts.ipv6Token != tok53 {
		t.Errorf("the recovered client runs token %x, want %x from Docker's stored driver options (#1456)", m.opts.ipv6Token, tok53)
	}
	if claim != (ipv6TokenClaim{networkID: cidNetwork, token: tok53}) {
		t.Errorf("recovered claim = %+v", claim)
	}
	if err := cidCreate(p, "ep-second", tokOpt("::53")); err == nil || reachedBridge(err) {
		t.Errorf("a duplicate of a recovered endpoint's token passed: %v", err)
	}
	if p.recoveryFingerprintsSkipped.Load() != 0 {
		t.Errorf("the shared inspect lost the hostname: %d fingerprints skipped", p.recoveryFingerprintsSkipped.Load())
	}
}

func TestRecoverOneEndpoint_WithoutAnInspectRecoversWithoutTheToken(t *testing.T) {
	p := cidPlugin(t, tokBridge("slaac"))
	p.awaitTimeout = time.Minute
	p.docker = &lockedDocker{inspectErr: errors.New("daemon busy")}
	if _, err := p.recoverOneEndpoint(context.Background(), "ctr-holder", cidNetwork, cidHolderEP, cidMAC,
		"192.168.99.113/24", "", tokBridge("slaac")); err != nil {
		t.Fatalf("recoverOneEndpoint: %v", err)
	}
	if got := p.recoveryFingerprintsSkipped.Load(); got != 1 {
		t.Errorf("recovery_fingerprints_skipped = %d, want 1: the one inspect that carries the token failed", got)
	}
	if len(p.ipv6TokenClaims) != 0 {
		t.Errorf("a claim appeared with no inspect answer: %+v", p.ipv6TokenClaims)
	}
}

func TestRecoveredIPv6Token_NotAppliedWhereTheNetworkFormsNoAddressOrAnotherHoldsIt(t *testing.T) {
	ctr := tokenInspect("ep-a", map[string]string{"ipv6_token": "::53"})
	p := cidPlugin(t, tokBridge("dhcp"))
	opts := tokBridge("dhcp")
	p.recoveredIPv6Token(ctr, cidNetwork, "ep-a", &opts)
	if opts.ipv6Token != ([8]byte{}) || len(p.ipv6TokenClaims) != 0 {
		t.Errorf("a dhcp network's recovered endpoint took token %x and claims %+v", opts.ipv6Token, p.ipv6TokenClaims)
	}

	p = cidPlugin(t, tokBridge("slaac"))
	p.claimIPv6Token(cidHolderEP, ipv6TokenClaim{networkID: cidNetwork, token: tok53})
	opts = tokBridge("slaac")
	p.recoveredIPv6Token(ctr, cidNetwork, "ep-a", &opts)
	if opts.ipv6Token != ([8]byte{}) {
		t.Errorf("a second recovered endpoint took the token %x another endpoint holds", opts.ipv6Token)
	}

	opts = tokBridge("slaac")
	p.recoveredIPv6Token(tokenInspect("ep-a", map[string]string{"ipv6_token": ""}), cidNetwork, "ep-a", &opts)
	if opts.ipv6Token != ([8]byte{}) {
		t.Errorf("an empty stored value set token %x", opts.ipv6Token)
	}
}

func TestIPv6Token_RemovesTheKernelFormedEUI64Address(t *testing.T) {
	const tokenAddr = "fd00:98::53/64"
	k := newV6RenameKernel(t, map[string]int{renameTestLocated: renameTestIndex})
	tb := newEUI64AddrTable(t, k, renameTestLocated, eui64TestKernelAddr, eui64TestLinkLocal, tokenAddr)
	p := &Plugin{}

	m := eui64TestManager(t, p, "eui64", eui64TestMAC)
	m.opts.ipv6Token = tok53
	m.ensureIPv6Enabled()

	assertHeld(t, tb, eui64TestLinkLocal, tokenAddr)
	assertV6Counters(t, p, 0, 0)
}
