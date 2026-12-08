// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"strings"
	"testing"
)

func TestReverseDNSName(t *testing.T) {
	z := func(n int) string { return strings.Repeat("0.", n) }
	cases := []struct{ input, want string }{
		{"10.1.2.3", "3.2.1.10.in-addr.arpa"},
		{"10.1.0.0/16", "1.10.in-addr.arpa"},
		{"10.1.2.3/16", "1.10.in-addr.arpa"},
		{"10.0.0.0/8", "10.in-addr.arpa"},
		{"0.0.0.0/0", "in-addr.arpa"},
		{"10.1.2.3/32", "3.2.1.10.in-addr.arpa"},
		{"2001:db8::/32", "8.b.d.0.1.0.0.2.ip6.arpa"},
		{"2001:DB8::/32", "8.b.d.0.1.0.0.2.ip6.arpa"},
		{"2001:db8:1:2::/64", "2.0.0.0.1.0.0.0.8.b.d.0.1.0.0.2.ip6.arpa"},
		{"2001:db8::1", "1." + z(23) + "8.b.d.0.1.0.0.2.ip6.arpa"},
		{"::/0", "ip6.arpa"},
		{"::ffff:10.1.2.3", "3.0.2.0.1.0.a.0.f.f.f.f." + z(20) + "ip6.arpa"},
	}
	for _, tc := range cases {
		p, err := parseReverseDNSPrefix(tc.input)
		if err != nil {
			t.Errorf("parseReverseDNSPrefix(%q) failed: %v", tc.input, err)
			continue
		}
		if got := reverseDNSName(p); got != tc.want {
			t.Errorf("reverseDNSName(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestParseReverseDNSPrefixErrors(t *testing.T) {
	cases := []struct{ input, want string }{
		{"10.1.0.0/20", "prefix length 20 is not a multiple of 8. Use /16 or /24"},
		{"10.0.0.0/4", "prefix length 4 is not a multiple of 8. Use /0 or /8"},
		{"2001:db8::/50", "prefix length 50 is not a multiple of 4. Use /48 or /52"},
		{"10.1.2.3/33", "must be an IP address or a CIDR"},
		{"not-an-ip", "must be an IP address or a CIDR"},
		{"010.1.2.3", "must be an IP address or a CIDR"},
		{" 10.1.2.3", "must be an IP address or a CIDR"},
		{"", "must be an IP address or a CIDR"},
		{"fe80::1%eth0", "must not have an IPv6 zone"},
		{"fe80::1%eth0/64", "must not have an IPv6 zone"},
	}
	for _, tc := range cases {
		_, err := parseReverseDNSPrefix(tc.input)
		if err == nil {
			t.Errorf("parseReverseDNSPrefix(%q) did not fail", tc.input)
			continue
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("parseReverseDNSPrefix(%q) error = %q, want it to contain %q", tc.input, err, tc.want)
		}
		// The error must not quote the input, because the input can be sensitive.
		if tc.input != "" && strings.Contains(err.Error(), strings.TrimSpace(tc.input)) {
			t.Errorf("parseReverseDNSPrefix(%q) error %q contains the input", tc.input, err)
		}
	}
}

func TestReverseDNSRelative(t *testing.T) {
	cases := []struct{ address, zone, want, wantErr string }{
		{"10.1.2.3", "10.1.0.0/16", "3.2", ""},
		{"10.1.2.0/24", "10.1.0.0/16", "2", ""},
		{"10.1.2.3", "10.1.2.3/16", "3.2", ""},
		{"10.1.2.3", "0.0.0.0/0", "3.2.1.10", ""},
		{"2001:db8::1", "2001:db8::/32", "1" + strings.Repeat(".0", 23), ""},
		{"10.2.0.1", "10.1.0.0/16", "", "is not inside the zone"},
		{"10.0.0.0/8", "10.1.0.0/16", "", "is not inside the zone"},
		{"10.1.2.3", "2001:db8::/32", "", "is not inside the zone"},
		{"::ffff:10.1.2.3", "10.0.0.0/8", "", "is not inside the zone"},
		{"10.1.0.0/16", "10.1.0.0/16", "", "is the zone itself"},
		{"10.1.2.3/16", "10.1.0.0/16", "", "is the zone itself"},
	}
	for _, tc := range cases {
		p, err := parseReverseDNSPrefix(tc.address)
		if err != nil {
			t.Fatalf("parseReverseDNSPrefix(%q) failed: %v", tc.address, err)
		}
		zone, err := parseReverseDNSPrefix(tc.zone)
		if err != nil {
			t.Fatalf("parseReverseDNSPrefix(%q) failed: %v", tc.zone, err)
		}
		got, err := reverseDNSRelative(p, zone)
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("reverseDNSRelative(%q, %q) error = %v, want %q", tc.address, tc.zone, err, tc.wantErr)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("reverseDNSRelative(%q, %q) = %q, %v, want %q", tc.address, tc.zone, got, err, tc.want)
		}
	}
}
