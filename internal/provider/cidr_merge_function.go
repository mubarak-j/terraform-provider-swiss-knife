// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ function.Function = CIDRMergeFunction{}

func NewCIDRMergeFunction() function.Function {
	return CIDRMergeFunction{}
}

type CIDRMergeFunction struct{}

func (f CIDRMergeFunction) Metadata(_ context.Context, _ function.MetadataRequest, resp *function.MetadataResponse) {
	resp.Name = "cidr_merge"
}

func (f CIDRMergeFunction) Definition(_ context.Context, _ function.DefinitionRequest, resp *function.DefinitionResponse) {
	resp.Definition = function.Definition{
		Summary: "Merges a list of CIDRs into the smallest list that covers the same addresses",
		MarkdownDescription: "Merges a list of IPv4 and IPv6 CIDRs into the smallest list of CIDRs that covers exactly the same addresses. " +
			"It joins two halves of a larger block into that block, and it drops a block that is inside another block. " +
			"It never fills a gap, so the result never covers an address that is not in the input.\n\n" +
			"* IPv4 and IPv6 merge on their own. The result holds IPv4 CIDRs first, then IPv6 CIDRs, each in address order.\n" +
			"* A bare address, such as `192.0.2.1`, acts as a `/32` or a `/128`. Every result element is in CIDR form.\n" +
			"* A CIDR with host bits set, such as `192.0.2.1/24`, fails. An IPv4 octet with a leading zero, such as `010`, fails. " +
			"An IPv4-mapped IPv6 CIDR, such as `::ffff:192.0.2.0/120`, stays IPv6.",
		Parameters: []function.Parameter{
			function.ListParameter{
				Name:                "cidrs",
				ElementType:         types.StringType,
				MarkdownDescription: "The IP addresses and CIDRs to merge, for example `[\"192.0.2.0/25\", \"192.0.2.128/25\"]`.",
			},
		},
		Return: function.ListReturn{ElementType: types.StringType},
	}
}

func (f CIDRMergeFunction) Run(ctx context.Context, req function.RunRequest, resp *function.RunResponse) {
	var cidrs types.List
	resp.Error = req.Arguments.Get(ctx, &cidrs)
	if resp.Error != nil {
		return
	}

	var elems []types.String
	if diags := cidrs.ElementsAs(ctx, &elems, false); diags.HasError() {
		resp.Error = function.FuncErrorFromDiags(ctx, diags)
		return
	}
	// Terraform 1.8+ and OpenTofu 1.7+ skip the call in this case, so this guards other callers.
	if slices.ContainsFunc(elems, types.String.IsUnknown) {
		resp.Error = resp.Result.Set(ctx, types.ListUnknown(types.StringType))
		return
	}

	prefixes := make([]netip.Prefix, 0, len(elems))
	for i, v := range elems {
		if v.IsNull() {
			resp.Error = function.NewArgumentFuncError(0, fmt.Sprintf("cidrs[%d] must not be null", i))
			return
		}
		p, err := parseAddrOrPrefix(v.ValueString())
		if err != nil {
			resp.Error = function.NewArgumentFuncError(0, fmt.Sprintf("cidrs[%d] %s", i, err))
			return
		}
		// No hint with the masked CIDR, because it repeats most of a possibly sensitive value.
		if p != p.Masked() {
			resp.Error = function.NewArgumentFuncError(0, fmt.Sprintf("cidrs[%d] has host bits set for its /%d prefix. Use the first address of the block", i, p.Bits()))
			return
		}
		prefixes = append(prefixes, p)
	}

	merged := mergePrefixes(prefixes)
	out := make([]string, len(merged))
	for i, p := range merged {
		out[i] = p.String()
	}
	result, diags := types.ListValueFrom(ctx, types.StringType, out)
	if diags.HasError() {
		resp.Error = function.FuncErrorFromDiags(ctx, diags)
		return
	}
	resp.Error = resp.Result.Set(ctx, result)
}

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
