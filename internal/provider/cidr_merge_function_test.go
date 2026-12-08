// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"net/netip"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
)

func TestMergePrefixes(t *testing.T) {
	cases := []struct{ input, want []string }{
		{nil, nil},
		{[]string{"10.0.0.5"}, []string{"10.0.0.5/32"}},
		{[]string{"10.0.0.0/25", "10.0.0.128/25"}, []string{"10.0.0.0/24"}},
		{[]string{"10.0.0.0/24", "10.0.2.0/24"}, []string{"10.0.0.0/24", "10.0.2.0/24"}},
		{[]string{"10.0.1.0/24", "10.0.2.0/24"}, []string{"10.0.1.0/24", "10.0.2.0/24"}},
		{[]string{"10.0.0.0/8", "10.1.0.0/16"}, []string{"10.0.0.0/8"}},
		{[]string{"10.1.0.0/16", "10.0.0.0/8"}, []string{"10.0.0.0/8"}},
		{[]string{"10.0.0.0/24", "10.0.0.0/24"}, []string{"10.0.0.0/24"}},
		{[]string{"10.0.0.192/26", "10.0.0.128/26", "10.0.0.64/26", "10.0.0.0/26"}, []string{"10.0.0.0/24"}},
		{[]string{"10.0.0.128/25", "192.168.0.0/24", "10.0.0.0/25"}, []string{"10.0.0.0/24", "192.168.0.0/24"}},
		{[]string{"10.0.0.0/25", "10.0.1.0/24", "10.0.0.128/25"}, []string{"10.0.0.0/23"}},
		{[]string{"0.0.0.0/0", "10.0.0.0/8", "::/0", "2001:db8::/32"}, []string{"0.0.0.0/0", "::/0"}},
		{[]string{"0.0.0.0/1", "128.0.0.0/1"}, []string{"0.0.0.0/0"}},
		{[]string{"2001:db8::/33", "10.0.0.5", "2001:db8:8000::/33"}, []string{"10.0.0.5/32", "2001:db8::/32"}},
		{[]string{"2001:DB8:0:0::/32"}, []string{"2001:db8::/32"}},
		{[]string{"::ffff:10.0.0.0/120", "10.0.0.0/24"}, []string{"10.0.0.0/24", "::ffff:10.0.0.0/120"}},
		{[]string{"2001:db8::1", "2001:db8::"}, []string{"2001:db8::/127"}},
	}

	// All 4,096 addresses of 10.0.0.0/20, in reverse order.
	var all []string
	for a := netip.MustParseAddr("10.0.15.255"); len(all) < 4096; a = a.Prev() {
		all = append(all, a.String())
	}
	cases = append(cases, struct{ input, want []string }{all, []string{"10.0.0.0/20"}})

	for _, tc := range cases {
		var ps []netip.Prefix
		for _, s := range tc.input {
			p, err := parseAddrOrPrefix(s)
			if err != nil {
				t.Fatalf("parseAddrOrPrefix(%q) failed: %v", s, err)
			}
			ps = append(ps, p)
		}
		var got []string
		for _, p := range mergePrefixes(ps) {
			got = append(got, p.String())
		}
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("mergePrefixes(%d inputs starting %v) = %v, want %v", len(tc.input), tc.input[:min(len(tc.input), 4)], got, tc.want)
		}
	}
}

func TestParseAddrOrPrefix(t *testing.T) {
	valid := []struct{ input, want string }{
		{"10.0.0.5", "10.0.0.5/32"},
		{"10.0.0.5/24", "10.0.0.5/24"},
		{"2001:db8::1", "2001:db8::1/128"},
	}
	for _, tc := range valid {
		p, err := parseAddrOrPrefix(tc.input)
		if err != nil {
			t.Errorf("parseAddrOrPrefix(%q) failed: %v", tc.input, err)
			continue
		}
		if p.String() != tc.want {
			t.Errorf("parseAddrOrPrefix(%q) = %q, want %q", tc.input, p, tc.want)
		}
	}

	invalid := []struct{ input, want string }{
		{"10.0.0.0/33", "must be an IP address or a CIDR"},
		{"not-an-ip", "must be an IP address or a CIDR"},
		{"010.0.0.0/8", "must be an IP address or a CIDR"},
		{" 10.0.0.0/8", "must be an IP address or a CIDR"},
		{"", "must be an IP address or a CIDR"},
		{"fe80::1%eth0", "must not have an IPv6 zone"},
		{"fe80::1%eth0/64", "must not have an IPv6 zone"},
	}
	for _, tc := range invalid {
		_, err := parseAddrOrPrefix(tc.input)
		if err == nil {
			t.Errorf("parseAddrOrPrefix(%q) did not fail", tc.input)
			continue
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("parseAddrOrPrefix(%q) error = %q, want it to contain %q", tc.input, err, tc.want)
		}
		// The error must not quote the input, because the input can be sensitive.
		if tc.input != "" && strings.Contains(err.Error(), strings.TrimSpace(tc.input)) {
			t.Errorf("parseAddrOrPrefix(%q) error %q contains the input", tc.input, err)
		}
	}
}

func cidrMergeExpr(args string) string {
	return outputConfig(`provider::swiss-knife::cidr_merge(` + args + `)`)
}

func stringList(items ...string) knownvalue.Check {
	checks := make([]knownvalue.Check, len(items))
	for i, s := range items {
		checks[i] = knownvalue.StringExact(s)
	}
	return knownvalue.ListExact(checks)
}

func TestCIDRMergeFunction_Siblings(t *testing.T) {
	outputTest(t, cidrMergeExpr(`["10.0.0.0/25", "10.0.0.128/25"]`), stringList("10.0.0.0/24"))
}

func TestCIDRMergeFunction_GapStays(t *testing.T) {
	outputTest(t, cidrMergeExpr(`["10.0.0.0/24", "10.0.2.0/24"]`), stringList("10.0.0.0/24", "10.0.2.0/24"))
}

func TestCIDRMergeFunction_Nested(t *testing.T) {
	outputTest(t, cidrMergeExpr(`["10.0.0.0/8", "10.1.0.0/16"]`), stringList("10.0.0.0/8"))
}

func TestCIDRMergeFunction_Mixed(t *testing.T) {
	outputTest(t, cidrMergeExpr(`["10.0.0.5", "2001:db8::/33", "2001:db8:8000::/33"]`), stringList("10.0.0.5/32", "2001:db8::/32"))
}

func TestCIDRMergeFunction_Empty(t *testing.T) {
	outputTest(t, cidrMergeExpr(`[]`), stringList())
}

func TestCIDRMergeFunction_Set(t *testing.T) {
	outputTest(t, cidrMergeExpr(`toset(["10.0.0.128/25", "10.0.0.0/25"])`), stringList("10.0.0.0/24"))
}

func TestCIDRMergeFunction_IPv4Mapped(t *testing.T) {
	outputTest(t, cidrMergeExpr(`["::ffff:10.0.0.0/120", "10.0.0.0/24"]`), stringList("10.0.0.0/24", "::ffff:10.0.0.0/120"))
}

func TestCIDRMergeFunction_LeadingZero(t *testing.T) {
	errorTest(t, cidrMergeExpr(`["010.0.0.0/8"]`), `cidrs\[0\]\s+must\s+be\s+an\s+IP\s+address\s+or\s+a\s+CIDR`)
}

func TestCIDRMergeFunction_HostBits(t *testing.T) {
	errorTest(t, cidrMergeExpr(`["10.0.0.0/8", "10.0.0.5/24"]`), `cidrs\[1\]\s+has\s+host\s+bits\s+set`)
}

func TestCIDRMergeFunction_Invalid(t *testing.T) {
	errorTest(t, cidrMergeExpr(`["10.0.0.0/8", "not-an-ip"]`), `cidrs\[1\]\s+must\s+be\s+an\s+IP\s+address\s+or\s+a\s+CIDR`)
}

func TestCIDRMergeFunction_EmptyString(t *testing.T) {
	errorTest(t, cidrMergeExpr(`["10.0.0.0/8", ""]`), `cidrs\[1\]\s+must\s+be\s+an\s+IP\s+address\s+or\s+a\s+CIDR`)
}

func TestCIDRMergeFunction_IPv6Zone(t *testing.T) {
	errorTest(t, cidrMergeExpr(`["fe80::1%eth0"]`), `cidrs\[0\]\s+must\s+not\s+have\s+an\s+IPv6\s+zone`)
}

func TestCIDRMergeFunction_NullElement(t *testing.T) {
	errorTest(t, cidrMergeExpr(`["10.0.0.0/8", null]`), `cidrs\[1\]\s+must\s+not\s+be\s+null`)
}

func TestCIDRMergeFunction_Sensitive(t *testing.T) {
	errorTest(t, cidrMergeExpr(`[sensitive("10.0.0.0/8")]`), `Output\s+refers\s+to\s+sensitive\s+values`)
}

func TestCIDRMergeFunction_UnknownElement(t *testing.T) {
	config := `
resource "terraform_data" "test" {
  input = "10.0.0.0/25"
}
` + cidrMergeExpr(`["10.0.0.128/25", terraform_data.test.output]`)
	unknownAtPlanOutputTest(t, config, stringList("10.0.0.0/24"))
}

func TestCIDRMergeFunction_UnknownList(t *testing.T) {
	config := `
resource "terraform_data" "test" {
  input = ["10.0.0.0/25", "10.0.0.128/25"]
}
` + cidrMergeExpr(`terraform_data.test.output`)
	unknownAtPlanOutputTest(t, config, stringList("10.0.0.0/24"))
}

func runCIDRMerge(t *testing.T, items ...attr.Value) *function.RunResponse {
	t.Helper()
	req := function.RunRequest{Arguments: function.NewArgumentsData([]attr.Value{
		types.ListValueMust(types.StringType, items),
	})}
	resp := &function.RunResponse{Result: function.NewResultData(types.ListNull(types.StringType))}
	CIDRMergeFunction{}.Run(context.Background(), req, resp)
	return resp
}

// Terraform 1.8+ and OpenTofu 1.7+ skip the call when an element is unknown, so only a direct Run reaches this guard.
func TestCIDRMergeRun_UnknownElement(t *testing.T) {
	resp := runCIDRMerge(t, types.StringValue("10.0.0.0/8"), types.StringUnknown())
	if resp.Error != nil {
		t.Fatalf("Run failed: %v", resp.Error)
	}
	if !resp.Result.Value().IsUnknown() {
		t.Errorf("Run result = %v, want unknown", resp.Result.Value())
	}
}

// The engine removes the sensitive mark before the call, so the error must not show the value or its masked form.
func TestCIDRMergeRun_HostBitsHidesValue(t *testing.T) {
	resp := runCIDRMerge(t, types.StringValue("10.0.0.0/8"), types.StringValue("10.0.0.5/24"))
	if resp.Error == nil {
		t.Fatal("Run did not fail")
	}
	for _, leak := range []string{"10.0.0.5", "10.0.0.0/24"} {
		if strings.Contains(resp.Error.Error(), leak) {
			t.Errorf("Run error %q contains %q", resp.Error, leak)
		}
	}
}
