// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

// parseReverseDNSPrefix parses an IP address or a CIDR into a masked prefix. A single address
// becomes a /32 or a /128. No error quotes the input, because the input can be sensitive.
func parseReverseDNSPrefix(s string) (netip.Prefix, error) {
	// netip.ParseAddr accepts a zone suffix such as %eth0, and a reverse name has no place for it.
	if strings.Contains(s, "%") {
		return netip.Prefix{}, errors.New("must not have an IPv6 zone, such as %eth0")
	}
	var p netip.Prefix
	var err error
	if strings.Contains(s, "/") {
		p, err = netip.ParsePrefix(s)
	} else {
		var a netip.Addr
		a, err = netip.ParseAddr(s)
		p = netip.PrefixFrom(a, a.BitLen())
	}
	if err != nil {
		return netip.Prefix{}, errors.New("must be an IP address or a CIDR, such as 192.0.2.1 or 192.0.2.0/24")
	}

	// Reverse zones split on octets for IPv4 and on nibbles for IPv6.
	step := 8
	if !p.Addr().Is4() {
		step = 4
	}
	if bits := p.Bits(); bits%step != 0 {
		lower := bits - bits%step
		return netip.Prefix{}, fmt.Errorf("prefix length %d is not a multiple of %d. Use /%d or /%d", bits, step, lower, lower+step)
	}
	return p.Masked(), nil
}

// reverseDNSName returns the in-addr.arpa or ip6.arpa name of p, with no trailing dot.
func reverseDNSName(p netip.Prefix) string {
	var labels []string
	if p.Addr().Is4() {
		octets := p.Addr().As4()
		for _, o := range octets[:p.Bits()/8] {
			labels = append(labels, fmt.Sprint(o))
		}
		slices.Reverse(labels)
		labels = append(labels, "in-addr", "arpa")
	} else {
		bytes := p.Addr().As16()
		for i := range p.Bits() / 4 {
			labels = append(labels, fmt.Sprintf("%x", bytes[i/2]>>(4*(1-i%2))&0xf))
		}
		slices.Reverse(labels)
		labels = append(labels, "ip6", "arpa")
	}
	return strings.Join(labels, ".")
}

// reverseDNSRelative returns the labels of the name of p that come before the name of zone.
func reverseDNSRelative(p, zone netip.Prefix) (string, error) {
	if zone.Bits() > p.Bits() || !zone.Contains(p.Addr()) {
		return "", errors.New("is not inside the zone")
	}
	if zone.Bits() == p.Bits() {
		return "", errors.New("is the zone itself, and a record name must be inside the zone")
	}
	return strings.TrimSuffix(reverseDNSName(p), "."+reverseDNSName(zone)), nil
}
