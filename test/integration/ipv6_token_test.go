// Copyright the docker-net-dhcp contributors.
// SPDX-License-Identifier: GPL-3.0-only

//go:build integration

package integration

import (
	"context"
	"net/netip"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	docker "github.com/moby/moby/client"

	"github.com/claymore666/docker-net-dhcp/v2/test/integration/harness"
)

// With the per-endpoint ipv6_token the SLAAC address is the advertised prefix plus the token, on a network whose
// ipv6_iid says otherwise, across docker restart and a plugin restart, and a second container with the token is
// refused while the first keeps answering (#1456). ::53 is the fixture's DNS address, so the tokens avoid it.

// createWithV6Token creates a container on netName with the per-endpoint ipv6_token driver option (#1456).
func createWithV6Token(t *testing.T, ctx context.Context, cli *docker.Client, netName, ctrName, token string) string {
	t.Helper()
	create, err := cli.ContainerCreate(ctx, docker.ContainerCreateOptions{
		Config:     &container.Config{Image: harness.TestImage, Cmd: []string{"sleep", "infinity"}, Hostname: ctrName},
		HostConfig: harness.HostConfig(),
		NetworkingConfig: &network.NetworkingConfig{EndpointsConfig: map[string]*network.EndpointSettings{
			netName: {DriverOpts: map[string]string{"ipv6_token": token}},
		}},
		Name: ctrName,
	})
	if err != nil {
		t.Fatalf("ContainerCreate %s: %v", ctrName, err)
	}
	t.Cleanup(func() {
		_, _ = cli.ContainerRemove(context.Background(), create.ID, docker.ContainerRemoveOptions{Force: true})
	})
	return create.ID
}

// tokenAddr is prefix plus token, the address RFC 4862 section 5.5.3 forms from a token identifier.
func tokenAddr(t *testing.T, prefix netip.Prefix, token string) string {
	t.Helper()
	tok, err := netip.ParseAddr(token)
	if err != nil {
		t.Fatalf("parse token %q: %v", token, err)
	}
	b, low := prefix.Masked().Addr().As16(), tok.As16()
	copy(b[8:], low[8:])
	return netip.AddrFrom16(b).String()
}

// assertSegmentReaches pings addr from the fixture's bridge, the segment side of the link: evidence outside the
// container and the plugin that the address answers there (#1456).
func assertSegmentReaches(t *testing.T, addr, why string) {
	t.Helper()
	var out []byte
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		var err error
		if out, err = exec.Command("ping", "-6", "-c1", "-W1", "-I", harness.V6BridgeName, addr).CombinedOutput(); err == nil {
			return
		}
	}
	t.Errorf("%s: the segment gets no answer from %s:\n%s", why, addr, out)
}

// assertNoEUI64 fails when the container holds the modified EUI-64 address of mac, which the token replaces (#1268, #1456).
func assertNoEUI64(t *testing.T, ctx context.Context, id string, prefix netip.Prefix, mac, when string) {
	t.Helper()
	out := harness.ExecOutput(t, ctx, id, "ip", "-6", "-o", "addr", "show", "scope", "global")
	if eui := eui64(t, prefix, mac); strings.Contains(out, eui+"/") {
		t.Errorf("%s the container holds %s, the modified EUI-64 of its MAC, beside its token address (#1456):\n%s", when, eui, out)
	}
}

// assertOnlyAddressInPrefix fails when the container holds an address in prefix other than want (#1456).
func assertOnlyAddressInPrefix(t *testing.T, ctx context.Context, id string, prefix netip.Prefix, want, when string) {
	t.Helper()
	out := harness.ExecOutput(t, ctx, id, "ip", "-6", "-o", "addr", "show", "scope", "global")
	found := false
	for _, line := range strings.Split(out, "\n") {
		addr, ok := v6InPrefix(line, prefix)
		if !ok {
			continue
		}
		found = true
		if addr != want {
			t.Errorf("%s the container holds %s in %s beside the token address %s; a lost token forms the network's "+
				"stable-privacy address (#1456):\n%s", when, addr, prefix, want, out)
		}
	}
	if !found {
		t.Errorf("%s the container holds no address in %s, want %s:\n%s", when, prefix, want, out)
	}
}

// TestSLAAC_TokenFormsPrefixPlusTokenAndKeepsItAndRefusesADuplicate checks ipv6_token end to end (#1456).
func TestSLAAC_TokenFormsPrefixPlusTokenAndKeepsItAndRefusesADuplicate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	cli, err := harness.NewDockerClient()
	if err != nil {
		t.Fatalf("docker client: %v", err)
	}
	defer cli.Close()

	f := harness.NewV6Fixture(t, harness.V6SLAAC)
	dumpOnFailure(t, f)
	prefix := v6SegmentPrefix(t)

	const netName, token = "dh-itest-tok1", "::1456"
	want := tokenAddr(t, prefix, token)
	onV6Bridge.createNet(t, ctx, netName,
		v6SegmentOpts(f, onV6Bridge, map[string]string{"ipv6": "", "ipv6_mode": "slaac", "ipv6_iid": "stable-privacy"}))

	w := harness.BeginCounterWindow(t, ctx, cli, "ipv6_slaac_addresses")
	id := createWithV6Token(t, ctx, cli, netName, netName+"-a", token)
	if _, err := cli.ContainerStart(ctx, id, docker.ContainerStartOptions{}); err != nil {
		t.Fatalf("the container did not start with ipv6_token=%s on a slaac segment: %v", token, err)
	}
	assertAttachedAs(t, ctx, f, id, onV6Bridge)
	_, mac := ipamNetworkAddress(t, ctx, cli, id, netName)

	got, flags := awaitPluginAppliedV6(t, ctx, w, id, prefix, slaacAddrBudget(), v6InstalledSinceBaseline)
	assertHealthyFormedAddress(t, got, flags)
	if got != want {
		t.Fatalf("the container holds %s, want %s, the prefix plus ipv6_token %s; the token wins over the network's "+
			"ipv6_iid=stable-privacy (#1456)", got, want, token)
	}
	w.End()
	assertSegmentReaches(t, want, "after the start")
	assertNoEUI64(t, ctx, id, prefix, mac, "after the start")

	w2 := harness.BeginCounterWindow(t, ctx, cli, "ipv6_slaac_addresses")
	if _, err := cli.ContainerRestart(ctx, id, docker.ContainerRestartOptions{}); err != nil {
		t.Fatalf("ContainerRestart: %v", err)
	}
	after, flags := awaitPluginAppliedV6(t, ctx, w2, id, prefix, slaacAddrBudget(), v6InstalledSinceBaseline)
	assertHealthyFormedAddress(t, after, flags)
	w2.End()
	if after != want {
		t.Errorf("after docker restart the container holds %s, want %s: Docker re-sends the driver options at every "+
			"start, so the token has to come back (#1456)", after, want)
	}
	_, mac = ipamNetworkAddress(t, ctx, cli, id, netName)
	assertNoEUI64(t, ctx, id, prefix, mac, "after docker restart")

	// The re-enable is registered before the disable, so a failed assertion cannot leave the plugin off.
	t.Cleanup(func() {
		if _, err := cli.PluginEnable(context.Background(), harness.PluginRef, docker.PluginEnableOptions{Timeout: 30}); err != nil &&
			!strings.Contains(err.Error(), "already enabled") {
			t.Logf("WARN: cleanup PluginEnable: %v", err)
		}
	})
	if _, err := cli.PluginDisable(ctx, harness.PluginRef, docker.PluginDisableOptions{Force: true}); err != nil {
		t.Fatalf("PluginDisable: %v", err)
	}
	if err := harness.WaitPluginEnabled(ctx, cli, false, 30*time.Second); err != nil {
		t.Fatalf("plugin did not reach disabled state: %v", err)
	}
	if _, err := cli.PluginEnable(ctx, harness.PluginRef, docker.PluginEnableOptions{Timeout: 30}); err != nil {
		t.Fatalf("PluginEnable: %v", err)
	}
	if err := harness.WaitPluginEnabled(ctx, cli, true, 30*time.Second); err != nil {
		t.Fatalf("plugin did not re-enable: %v", err)
	}
	w3 := harness.BeginCounterWindow(t, ctx, cli, "ipv6_slaac_addresses")
	recovered, flags := awaitPluginAppliedV6(t, ctx, w3, id, prefix, slaacAddrBudget(), v6InstalledByThisProcess)
	assertHealthyFormedAddress(t, recovered, flags)
	w3.End()
	// A recovery that lost the token forms the network's stable-privacy address beside the token one the kernel still
	// holds, so the container's whole set in the prefix is read, not the first match (#1456).
	assertOnlyAddressInPrefix(t, ctx, id, prefix, want, "after a plugin restart")
	assertNoEUI64(t, ctx, id, prefix, mac, "after a plugin restart")
	assertSegmentReaches(t, want, "after a plugin restart")

	dup := createWithV6Token(t, ctx, cli, netName, netName+"-b", "::0:0:0:1456")
	_, err = cli.ContainerStart(ctx, dup, docker.ContainerStartOptions{})
	if err == nil || !strings.Contains(err.Error(), "already in use") || !strings.Contains(err.Error(), netName+"-a") {
		t.Errorf("a second container with ipv6_token %s was not refused naming the holder: %v", token, err)
	}
	assertSegmentReaches(t, want, "after the refused duplicate")
	f.AssertExchange(30 * time.Second)
}
