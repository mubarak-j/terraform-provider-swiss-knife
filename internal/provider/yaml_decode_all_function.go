// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/types"
	ctyyaml "github.com/zclconf/go-cty-yaml"
	"github.com/zclconf/go-cty/cty"
)

var _ function.Function = YAMLDecodeAllFunction{}

func NewYAMLDecodeAllFunction() function.Function {
	return YAMLDecodeAllFunction{}
}

type YAMLDecodeAllFunction struct{}

func (f YAMLDecodeAllFunction) Metadata(_ context.Context, _ function.MetadataRequest, resp *function.MetadataResponse) {
	resp.Name = "yaml_decode_all"
}

func (f YAMLDecodeAllFunction) Definition(_ context.Context, _ function.DefinitionRequest, resp *function.DefinitionResponse) {
	resp.Definition = function.Definition{
		Summary: "Decodes a multi-document YAML string into a list",
		MarkdownDescription: "Decodes a string that holds one or more YAML documents. " +
			"The result is a list with one element per document, in input order. " +
			"Each document decodes as `yamldecode` decodes it. " +
			"Some engine releases ship an older YAML decoder. Those releases decode rare forms differently, " +
			"such as `1_000` and a merge key (`<<`) with a list of maps. " +
			"The function leaves out empty documents and documents that decode to `null`, " +
			"for example the comment-only documents in `helm template` output. " +
			"The example below creates one resource for each document in a file.\n\n" +
			"The function has the same limits as `yamldecode`:\n\n" +
			"* YAML 1.1 rules apply to booleans. Unquoted `y`, `yes`, `on`, `n`, `no`, and `off` decode as booleans in lower, title, or upper case.\n" +
			"* The boolean rule also applies to map keys. For example, the key `n` becomes `\"false\"`. Quote a key or a value to keep it a string.\n" +
			"* A number with a leading zero, such as `0644`, decodes as decimal `644`. kubectl reads it as octal, which is `420`. " +
			"Write file modes, such as `defaultMode`, in decimal.\n" +
			"* A `%YAML 1.2` directive fails.\n" +
			"* Anchors and aliases work inside one document only.\n" +
			"* Timestamps decode as RFC 3339 strings. For example, `2024-01-01` becomes `\"2024-01-01T00:00:00Z\"`.\n\n" +
			"~> **Warning:** If a value does not match its explicit tag, such as `!!binary`, the error shows the value in plain text. " +
			"This also happens for a sensitive input.",
		Parameters: []function.Parameter{
			function.StringParameter{
				Name:                "src",
				MarkdownDescription: "The YAML text. It can hold one or more documents.",
			},
		},
		// Dynamic, because each document can have a different type.
		Return: function.DynamicReturn{},
	}
}

func (f YAMLDecodeAllFunction) Run(ctx context.Context, req function.RunRequest, resp *function.RunResponse) {
	var src string

	resp.Error = req.Arguments.Get(ctx, &src)
	if resp.Error != nil {
		return
	}

	elemTypes := []attr.Type{}
	elems := []attr.Value{}
	for i, part := range splitYAMLDocuments(src) {
		// The same two calls as YAMLDecodeFunc, which core yamldecode uses.
		ty, err := ctyyaml.Standard.ImpliedType([]byte(part))
		if err != nil {
			resp.Error = function.NewArgumentFuncError(0, fmt.Sprintf("document %d: %s", i+1, err))
			return
		}
		v, err := ctyyaml.Standard.Unmarshal([]byte(part), ty)
		if err != nil {
			resp.Error = function.NewArgumentFuncError(0, fmt.Sprintf("document %d: %s", i+1, err))
			return
		}
		if v.IsNull() {
			continue
		}

		elem, err := ctyToAttrValue(ctx, v)
		if err != nil {
			resp.Error = function.NewFuncError(err.Error())
			return
		}
		elemTypes = append(elemTypes, elem.Type(ctx))
		elems = append(elems, elem)
	}

	tuple, diags := types.TupleValue(elemTypes, elems)
	if diags.HasError() {
		resp.Error = function.FuncErrorFromDiags(ctx, diags)
		return
	}
	result := types.DynamicValue(tuple)
	resp.Error = resp.Result.Set(ctx, &result)
}

// ctyToAttrValue converts a go-cty-yaml result to a framework value.
func ctyToAttrValue(ctx context.Context, v cty.Value) (attr.Value, error) {
	ty := v.Type()
	switch {
	case v.IsNull():
		return types.DynamicNull(), nil
	case ty.IsObjectType():
		attrTypes := map[string]attr.Type{}
		attrs := map[string]attr.Value{}
		for name, av := range v.AsValueMap() {
			converted, err := ctyToAttrValue(ctx, av)
			if err != nil {
				return nil, err
			}
			attrTypes[name] = converted.Type(ctx)
			attrs[name] = converted
		}
		obj, diags := types.ObjectValue(attrTypes, attrs)
		if diags.HasError() {
			return nil, fmt.Errorf("converting a YAML mapping: %v", diags)
		}
		return obj, nil
	case ty.IsTupleType():
		elemTypes := []attr.Type{}
		elems := []attr.Value{}
		for _, ev := range v.AsValueSlice() {
			converted, err := ctyToAttrValue(ctx, ev)
			if err != nil {
				return nil, err
			}
			elemTypes = append(elemTypes, converted.Type(ctx))
			elems = append(elems, converted)
		}
		tuple, diags := types.TupleValue(elemTypes, elems)
		if diags.HasError() {
			return nil, fmt.Errorf("converting a YAML sequence: %v", diags)
		}
		return tuple, nil
	case ty == cty.String:
		return types.StringValue(v.AsString()), nil
	case ty == cty.Number:
		return types.NumberValue(v.AsBigFloat()), nil
	case ty == cty.Bool:
		return types.BoolValue(v.True()), nil
	default:
		return nil, fmt.Errorf("unexpected YAML value type %s", ty.FriendlyName())
	}
}

// splitYAMLDocuments cuts src into one part per YAML document. The YAML spec forbids a line that starts
// with "---" or "..." plus whitespace inside a document, so such a line is always a marker.
// Each part starts with one "\n" per input line before it, so decoder errors give line numbers in src.
// Parts with only comments and blank lines are left out.
func splitYAMLDocuments(src string) []string {
	var parts, part []string
	start := 0
	flush := func(next int) {
		if slices.ContainsFunc(part, isYAMLContent) {
			parts = append(parts, strings.Repeat("\n", start)+strings.Join(part, ""))
		}
		part, start = nil, next
	}

	lines := strings.SplitAfter(strings.TrimPrefix(src, "\xef\xbb\xbf"), "\n")
	for i, line := range lines {
		// Directives and comments before a "---" belong to the document it starts.
		if isYAMLMarker(line, "---") && slices.ContainsFunc(part, isYAMLBody) {
			flush(i)
		}
		part = append(part, line)
		if isYAMLMarker(line, "...") {
			flush(i + 1)
		}
	}
	flush(len(lines))
	return parts
}

func isYAMLMarker(line, marker string) bool {
	rest, ok := strings.CutPrefix(line, marker)
	return ok && (rest == "" || strings.IndexByte(" \t\r\n", rest[0]) >= 0)
}

// isYAMLContent reports whether line is more than a comment, blank space, or a "..." marker.
// libyaml skips repeated "..." markers, so a part with only those is empty.
func isYAMLContent(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed != "" && !strings.HasPrefix(trimmed, "#") && !isYAMLMarker(line, "...")
}

// isYAMLBody reports whether line is content other than a directive.
func isYAMLBody(line string) bool {
	return isYAMLContent(line) && !strings.HasPrefix(line, "%")
}
