// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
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

func TestReverseDNSFunction_IPv4Address(t *testing.T) {
	outputTest(t, outputConfig(`provider::swiss-knife::reverse_dns("10.1.2.3")`), knownvalue.StringExact("3.2.1.10.in-addr.arpa"))
}

func TestReverseDNSFunction_IPv4Zone(t *testing.T) {
	outputTest(t, outputConfig(`provider::swiss-knife::reverse_dns("10.1.0.0/16")`), knownvalue.StringExact("1.10.in-addr.arpa"))
}

func TestReverseDNSFunction_IPv6Prefix(t *testing.T) {
	outputTest(t, outputConfig(`provider::swiss-knife::reverse_dns("2001:db8::/32")`), knownvalue.StringExact("8.b.d.0.1.0.0.2.ip6.arpa"))
}

func TestReverseDNSFunction_Relative(t *testing.T) {
	outputTest(t, outputConfig(`provider::swiss-knife::reverse_dns("10.1.2.3", { zone = "10.1.0.0/16" })`), knownvalue.StringExact("3.2"))
}

func TestReverseDNSFunction_RelativeMap(t *testing.T) {
	outputTest(t, outputConfig(`provider::swiss-knife::reverse_dns("10.1.2.3", tomap({ zone = "10.1.0.0/16" }))`), knownvalue.StringExact("3.2"))
}

func TestReverseDNSFunction_EmptyOptions(t *testing.T) {
	outputTest(t, outputConfig(`provider::swiss-knife::reverse_dns("10.1.2.3", {})`), knownvalue.StringExact("3.2.1.10.in-addr.arpa"))
}

func TestReverseDNSFunction_NullZone(t *testing.T) {
	outputTest(t, outputConfig(`provider::swiss-knife::reverse_dns("10.1.2.3", { zone = null })`), knownvalue.StringExact("3.2.1.10.in-addr.arpa"))
}

func TestReverseDNSFunction_OffBoundary(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::reverse_dns("10.1.0.0/20")`), `not\s+a\s+multiple\s+of\s+8`)
}

func TestReverseDNSFunction_InvalidAddress(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::reverse_dns("not-an-ip")`), `must\s+be\s+an\s+IP\s+address\s+or\s+a\s+CIDR`)
}

func TestReverseDNSFunction_TwoOptions(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::reverse_dns("10.1.2.3", {}, {})`), `at\s+most\s+one\s+options\s+object`)
}

func TestReverseDNSFunction_OptionsNotObject(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::reverse_dns("10.1.2.3", "10.1.0.0/16")`), `options\s+must\s+be\s+an\s+object`)
}

func TestReverseDNSFunction_UnknownKey(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::reverse_dns("10.1.2.3", { zones = "10.1.0.0/16" })`), `unknown\s+key\s+"zones"`)
}

func TestReverseDNSFunction_ZoneNotString(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::reverse_dns("10.1.2.3", { zone = ["10.1.0.0/16"] })`), `options.zone\s+must\s+be\s+a\s+string`)
}

func TestReverseDNSFunction_BadZone(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::reverse_dns("10.1.2.3", { zone = "10.1.0.0/20" })`), `not\s+a\s+multiple\s+of\s+8`)
}

func TestReverseDNSFunction_OutsideZone(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::reverse_dns("10.2.0.1", { zone = "10.1.0.0/16" })`), `is\s+not\s+inside\s+the\s+zone`)
}

func TestReverseDNSFunction_ZoneApex(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::reverse_dns("10.1.0.0/16", { zone = "10.1.0.0/16" })`), `is\s+the\s+zone\s+itself`)
}

func TestReverseDNSFunction_Sensitive(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::reverse_dns(sensitive("10.1.2.3"))`), `Output\s+refers\s+to\s+sensitive\s+values`)
}

func TestReverseDNSFunction_UnknownAddress(t *testing.T) {
	config := `
resource "terraform_data" "test" {
  input = "10.1.2.3"
}
` + outputConfig(`provider::swiss-knife::reverse_dns(terraform_data.test.output)`)
	unknownAtPlanOutputTest(t, config, knownvalue.StringExact("3.2.1.10.in-addr.arpa"))
}

func TestReverseDNSFunction_UnknownZone(t *testing.T) {
	config := `
resource "terraform_data" "test" {
  input = "10.1.0.0/16"
}
` + outputConfig(`provider::swiss-knife::reverse_dns("10.1.2.3", { zone = terraform_data.test.output })`)
	unknownAtPlanOutputTest(t, config, knownvalue.StringExact("3.2"))
}

// OpenTofu 1.7 and 1.8 call the function with an unknown value inside the options object.
// Later engines return an unknown result before the call, so only a direct Run reaches this case.
func TestReverseDNSRun_UnknownZone(t *testing.T) {
	ctx := context.Background()
	opts := types.DynamicValue(types.ObjectValueMust(
		map[string]attr.Type{"zone": types.StringType},
		map[string]attr.Value{"zone": types.StringUnknown()},
	))
	req := function.RunRequest{Arguments: function.NewArgumentsData([]attr.Value{
		types.StringValue("10.1.2.3"),
		types.TupleValueMust([]attr.Type{types.DynamicType}, []attr.Value{opts}),
	})}
	resp := &function.RunResponse{Result: function.NewResultData(types.StringNull())}

	ReverseDNSFunction{}.Run(ctx, req, resp)

	if resp.Error != nil {
		t.Fatalf("Run failed: %v", resp.Error)
	}
	if !resp.Result.Value().IsUnknown() {
		t.Errorf("Run result = %v, want unknown", resp.Result.Value())
	}
}
