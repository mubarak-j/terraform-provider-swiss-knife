// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var _ function.Function = ReverseDNSFunction{}

func NewReverseDNSFunction() function.Function {
	return ReverseDNSFunction{}
}

type ReverseDNSFunction struct{}

func (f ReverseDNSFunction) Metadata(_ context.Context, _ function.MetadataRequest, resp *function.MetadataResponse) {
	resp.Name = "reverse_dns"
}

func (f ReverseDNSFunction) Definition(_ context.Context, _ function.DefinitionRequest, resp *function.DefinitionResponse) {
	resp.Definition = function.Definition{
		Summary: "Returns the reverse DNS name for an IP address or a CIDR",
		MarkdownDescription: "Returns the `in-addr.arpa` or `ip6.arpa` name for an IPv4 or IPv6 address or CIDR. " +
			"An address gives the name for a PTR record, and a CIDR gives the name of a reverse zone. " +
			"The result has no trailing dot. If a DNS provider needs the dot, add it with `\"${...}.\"`.\n\n" +
			"* An IPv4 prefix length must be a multiple of 8, and an IPv6 prefix length must be a multiple of 4. Host bits are ignored, so `10.1.2.3/16` acts as `10.1.0.0/16`.\n" +
			"* With `{ zone = \"10.1.0.0/16\" }`, the result is the record name inside that zone, for example `3.2` for `10.1.2.3`. " +
			"The address must be inside the zone, and it must not be the zone itself.\n" +
			"* An IPv4 octet with a leading zero, such as `010`, fails. An IPv4-mapped IPv6 address, such as `::ffff:10.1.2.3`, returns an `ip6.arpa` name.",
		Parameters: []function.Parameter{
			function.StringParameter{
				Name:                "address",
				MarkdownDescription: "The IP address or CIDR, for example `10.1.2.3` or `2001:db8::/32`.",
			},
		},
		// Variadic, so a caller can leave out the options without a null: OpenTofu fails calls with a null argument (opentofu#4819).
		VariadicParameter: function.DynamicParameter{
			Name:                "options",
			MarkdownDescription: "An optional object with the key `zone`, a CIDR. With a zone, the result is the record name inside that zone.",
		},
		Return: function.StringReturn{},
	}
}

func (f ReverseDNSFunction) Run(ctx context.Context, req function.RunRequest, resp *function.RunResponse) {
	var address string
	var options types.Tuple

	resp.Error = req.Arguments.Get(ctx, &address, &options)
	if resp.Error != nil {
		return
	}

	var zone *string
	switch items := options.Elements(); len(items) {
	case 0:
	case 1:
		var unknown bool
		zone, unknown, resp.Error = reverseDNSZoneOption(items[0])
		if resp.Error != nil {
			return
		}
		if unknown {
			resp.Error = resp.Result.Set(ctx, types.StringUnknown())
			return
		}
	default:
		resp.Error = function.NewArgumentFuncError(2, "reverse_dns takes at most one options object")
		return
	}

	p, err := parseReverseDNSPrefix(address)
	if err != nil {
		resp.Error = function.NewArgumentFuncError(0, "address "+err.Error())
		return
	}
	if zone == nil {
		resp.Error = resp.Result.Set(ctx, reverseDNSName(p))
		return
	}

	z, err := parseReverseDNSPrefix(*zone)
	if err != nil {
		resp.Error = function.NewArgumentFuncError(1, "options.zone "+err.Error())
		return
	}
	name, err := reverseDNSRelative(p, z)
	if err != nil {
		resp.Error = function.NewArgumentFuncError(0, "address "+err.Error())
		return
	}
	resp.Error = resp.Result.Set(ctx, name)
}

// reverseDNSZoneOption reads zone from the options object or map. It reports unknown when a value is
// unknown. Terraform 1.8+ and OpenTofu 1.7+ skip the call in that case, so this guards other callers.
func reverseDNSZoneOption(v attr.Value) (zone *string, unknown bool, funcErr *function.FuncError) {
	if v.IsUnknown() {
		return nil, true, nil
	}
	if d, ok := v.(types.Dynamic); ok {
		if d.IsUnderlyingValueUnknown() {
			return nil, true, nil
		}
		v = d.UnderlyingValue()
	}

	var keys map[string]attr.Value
	switch o := v.(type) {
	case basetypes.ObjectValue:
		keys = o.Attributes()
	case basetypes.MapValue:
		keys = o.Elements()
	default:
		return nil, false, function.NewArgumentFuncError(1, fmt.Sprintf("options must be an object, such as { zone = \"10.1.0.0/16\" }, not %s", typeName(v)))
	}
	// Sorted, so the same input always gives the same error.
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		if key != "zone" {
			return nil, false, function.NewArgumentFuncError(1, fmt.Sprintf("options has an unknown key %q. Use zone", key))
		}
	}

	value, ok := keys["zone"]
	if !ok || value.IsNull() {
		return nil, false, nil
	}
	if value.IsUnknown() {
		return nil, true, nil
	}
	s, ok := value.(basetypes.StringValue)
	if !ok {
		return nil, false, function.NewArgumentFuncError(1, "options.zone must be a string")
	}
	z := s.ValueString()
	return &z, false, nil
}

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
