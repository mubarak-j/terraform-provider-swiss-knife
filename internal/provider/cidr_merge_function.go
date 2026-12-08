// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
)

// parseAddrOrPrefix parses an IP address or a CIDR into a prefix, without masking it. A single
// address becomes a /32 or a /128. No error quotes the input, because the input can be sensitive.
func parseAddrOrPrefix(s string) (netip.Prefix, error) {
	// netip.ParseAddr accepts a zone suffix such as %eth0, and a prefix has no place for it.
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
	return p, nil
}

// mergePrefixes returns the smallest list of prefixes that covers exactly the masked prefixes in ps.
// IPv4 comes first, then IPv6, each in address order.
func mergePrefixes(ps []netip.Prefix) []netip.Prefix {
	sorted := slices.Clone(ps)
	// Addr.Compare puts IPv4 before IPv6, and an IPv4-mapped address counts as IPv6.
	slices.SortFunc(sorted, func(a, b netip.Prefix) int {
		if c := a.Addr().Compare(b.Addr()); c != 0 {
			return c
		}
		return a.Bits() - b.Bits()
	})

	var out []netip.Prefix
	for _, p := range sorted {
		// The input is sorted, so if the last kept prefix overlaps p, it contains p.
		if n := len(out); n > 0 && out[n-1].Overlaps(p) {
			continue
		}
		out = append(out, p)
		for n := len(out); n >= 2 && prefixSiblings(out[n-2], out[n-1]); n = len(out) {
			out = append(out[:n-2], prefixParent(out[n-1]))
		}
	}
	return out
}

func prefixParent(p netip.Prefix) netip.Prefix {
	return netip.PrefixFrom(p.Addr(), p.Bits()-1).Masked()
}

// prefixSiblings reports whether a and b are the two halves of one larger prefix.
func prefixSiblings(a, b netip.Prefix) bool {
	return a.Bits() == b.Bits() && a.Bits() > 0 && a.Addr().Is4() == b.Addr().Is4() && prefixParent(a) == prefixParent(b)
}
