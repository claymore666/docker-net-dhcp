// Copyright the docker-net-dhcp contributors.
// SPDX-License-Identifier: GPL-3.0-only

package plugin

import (
	"context"
	"fmt"
	"net/netip"
	"sort"
	"strings"

	dContainer "github.com/moby/moby/api/types/container"

	"github.com/claymore666/dhcp-golib/proto"
	log "github.com/sirupsen/logrus"

	"github.com/claymore666/docker-net-dhcp/v2/pkg/dhcp"
	"github.com/claymore666/docker-net-dhcp/v2/pkg/util"
)

const ipv6TokenOption = "ipv6_token"

type ipv6TokenClaim struct {
	networkID string
	token     [8]byte
}

// parseIPv6TokenOption reads the per-endpoint ipv6_token under the `ip` key rule: any case, an empty value is unset, two
// spellings with different tokens are refused (#1245, #1456).
func parseIPv6TokenOption(options map[string]interface{}) ([8]byte, error) {
	var keys []string
	for k := range options {
		if strings.EqualFold(k, ipv6TokenOption) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var tok [8]byte
	firstKey := ""
	for _, k := range keys {
		if s, ok := options[k].(string); ok && s == "" {
			continue
		}
		v, err := parseIPv6TokenValue(options[k])
		if err != nil {
			return [8]byte{}, err
		}
		if firstKey == "" {
			tok, firstKey = v, k
		} else if v != tok {
			return [8]byte{}, fmt.Errorf("%w: conflicting driver-opt %s spellings %q=%s vs %q=%s", util.ErrIPAM,
				ipv6TokenOption, firstKey, ipv6TokenString(tok), k, ipv6TokenString(v))
		}
	}
	return tok, nil
}

func parseIPv6TokenValue(raw interface{}) ([8]byte, error) {
	s, ok := raw.(string)
	if !ok {
		return [8]byte{}, fmt.Errorf("%w: invalid %s %v: expected a string such as ::53", util.ErrIPAM, ipv6TokenOption, raw)
	}
	a, err := netip.ParseAddr(s)
	if err != nil || !a.Is6() || a.Zone() != "" {
		return [8]byte{}, fmt.Errorf("%w: %s %q is not an IPv6 address such as ::53; the token is the low 64 bits of "+
			"every SLAAC address of this container", util.ErrIPAM, ipv6TokenOption, s)
	}
	b := a.As16()
	if [8]byte(b[:8]) != ([8]byte{}) {
		return [8]byte{}, fmt.Errorf("%w: %s %q sets bits above the low 64; the router's prefix supplies those, so write "+
			"only the identifier, such as ::53", util.ErrIPAM, ipv6TokenOption, s)
	}
	tok := [8]byte(b[8:])
	if err := proto.ValidateIIDToken(tok); err != nil {
		return [8]byte{}, fmt.Errorf("%w: %s %q: %v", util.ErrIPAM, ipv6TokenOption, s, err)
	}
	return tok, nil
}

func ipv6TokenString(t [8]byte) string {
	var b [16]byte
	copy(b[8:], t[:])
	return netip.AddrFrom16(b).String()
}

// applyEndpointIPv6Token puts the endpoint's token in opts and claims it on the network before any packet: two
// containers with one token form one address, and DAD then fails the second (RFC 4862 section 5.4.5, #1456).
func (p *Plugin) applyEndpointIPv6Token(ctx context.Context, r CreateEndpointRequest, opts *DHCPNetworkOptions, ipam bool) error {
	tok, err := parseIPv6TokenOption(r.Options)
	if err != nil || tok == ([8]byte{}) {
		return err
	}
	if ipam {
		return fmt.Errorf("%w: the %s driver option needs a network created with --ipam-driver null; in IPAM mode "+
			"the address is leased before the endpoint exists", util.ErrIPAM, ipv6TokenOption)
	}
	mode, err := opts.ipv6Mode()
	if err != nil {
		return err
	}
	if !dhcp.IPv6ModeFormsAddresses(mode) {
		return fmt.Errorf("%w: the %s driver option sets the identifier of SLAAC addresses, and this network's "+
			"ipv6_mode=%s forms none; create the network with ipv6_mode=slaac or ipv6_mode=auto", util.ErrIPAM,
			ipv6TokenOption, mode)
	}
	if holder := p.claimIPv6Token(r.EndpointID, ipv6TokenClaim{networkID: r.NetworkID, token: tok}); holder != "" {
		name := p.endpointContainerName(ctx, r.NetworkID, holder)
		if name == "" {
			name = "endpoint " + shortID(holder)
		} else {
			name = fmt.Sprintf("container %s (endpoint %s)", name, shortID(holder))
		}
		return fmt.Errorf("%w: %s %s is already in use on this network by %s; two containers with one token form "+
			"one address. Give each container its own token", util.ErrIPAM, ipv6TokenOption, ipv6TokenString(tok), name)
	}
	opts.ipv6Token = tok
	p.updateJoinHint(r.EndpointID, func(h *joinHint) { h.IPv6Token = tok })
	return nil
}

// claimIPv6Token inserts the claim unless another endpoint holds the token on the network, in one step under p.mu so
// two concurrent creates cannot both pass; holder is that other endpoint (#1456).
func (p *Plugin) claimIPv6Token(endpointID string, c ipv6TokenClaim) (holder string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for other, oc := range p.ipv6TokenClaims {
		if other != endpointID && oc == c {
			return other
		}
	}
	if p.ipv6TokenClaims == nil {
		p.ipv6TokenClaims = map[string]ipv6TokenClaim{}
	}
	p.ipv6TokenClaims[endpointID] = c
	return ""
}

func (p *Plugin) releaseIPv6TokenClaim(endpointID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.ipv6TokenClaims, endpointID)
}

// storedIPv6TokenOptions are the ipv6_token keys of the driver options Docker keeps for the endpoint, which a restart
// re-sends and the plugin's records do not hold (#1456).
func storedIPv6TokenOptions(ctr dContainer.InspectResponse, endpointID string) map[string]interface{} {
	if ctr.NetworkSettings == nil {
		return nil
	}
	for _, es := range ctr.NetworkSettings.Networks {
		if es == nil || es.EndpointID != endpointID {
			continue
		}
		var out map[string]interface{}
		for k, v := range es.DriverOpts {
			if strings.EqualFold(k, ipv6TokenOption) {
				if out == nil {
					out = map[string]interface{}{}
				}
				out[k] = v
			}
		}
		return out
	}
	return nil
}

// recoveredIPv6Token puts a recovered endpoint's token in opts and restores its claim, both held in memory only. A
// value refused now, or one another recovered endpoint holds, is logged and the endpoint recovers without it (#1456).
func (p *Plugin) recoveredIPv6Token(ctr dContainer.InspectResponse, networkID, endpointID string, opts *DHCPNetworkOptions) {
	stored := storedIPv6TokenOptions(ctr, endpointID)
	if stored == nil {
		return
	}
	tok, err := parseIPv6TokenOption(stored)
	if err == nil && tok != ([8]byte{}) {
		mode, mErr := opts.ipv6Mode()
		switch {
		case mErr != nil || !dhcp.IPv6ModeFormsAddresses(mode) || ipamBindingOf(networkID) != nil:
			err = fmt.Errorf("this network forms no SLAAC address for it")
		default:
			if holder := p.claimIPv6Token(endpointID, ipv6TokenClaim{networkID: networkID, token: tok}); holder != "" {
				err = fmt.Errorf("endpoint %s on this network holds the same token", shortID(holder))
			}
		}
	}
	if err != nil {
		log.WithError(err).WithFields(log.Fields{"network": shortID(networkID), "endpoint": shortID(endpointID)}).
			Warn("recovery: the endpoint's ipv6_token is not applied; its SLAAC address follows the network's " +
				"ipv6_iid until the container restarts")
		return
	}
	opts.ipv6Token = tok
}
