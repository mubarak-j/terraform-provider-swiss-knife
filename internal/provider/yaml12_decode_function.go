// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.yaml.in/yaml/v4"
)

var _ function.Function = YAML12DecodeFunction{}

func NewYAML12DecodeFunction() function.Function {
	return YAML12DecodeFunction{}
}

type YAML12DecodeFunction struct{}

func (f YAML12DecodeFunction) Metadata(_ context.Context, _ function.MetadataRequest, resp *function.MetadataResponse) {
	resp.Name = "yaml12_decode"
}

func (f YAML12DecodeFunction) Definition(_ context.Context, _ function.DefinitionRequest, resp *function.DefinitionResponse) {
	resp.Definition = function.Definition{
		Summary: "Decodes a YAML string with YAML 1.2 rules",
		MarkdownDescription: "Decodes a string that holds one YAML document. " +
			"The function uses the YAML 1.2 core schema, so `yes`, `no`, `on`, `off`, `y`, `n`, and `NO` stay strings. " +
			"Core `yamldecode` uses YAML 1.1 rules, and it decodes those words as booleans. " +
			"The example below decodes a list of country codes that includes Norway (`NO`).\n\n" +
			"An unquoted value decodes with these rules:\n\n" +
			"* `true`, `True`, `TRUE`, `false`, `False`, and `FALSE` are booleans.\n" +
			"* `null`, `Null`, `NULL`, `~`, and an empty value are `null`.\n" +
			"* Decimal integers, `0o` octal integers, `0x` hexadecimal integers, decimal floats, and `.inf` are numbers. " +
			"Numbers keep their full precision.\n" +
			"* A leading zero does not mean octal. For example, `0644` is `644`. Write `0o644` for octal.\n" +
			"* All other values are strings. For example, `0b101`, `1_000`, and `2024-01-01` stay strings.\n\n" +
			"The function differs from `yamldecode` in these ways too:\n\n" +
			"* A map key keeps its text. For example, the key `0x1F` stays `\"0x1F\"`.\n" +
			"* A map key that is defined twice is an error.\n" +
			"* A `%YAML 1.2` directive works. Any `%YAML` directive keeps the YAML 1.2 rules.\n" +
			"* Empty input, or input with only comments, decodes as `null`.\n\n" +
			"Other rules:\n\n" +
			"* Merge keys (`<<`) work, as in `yamldecode`. A key in the map wins over a merged key. " +
			"For a list of maps, an earlier map wins over a later map.\n" +
			"* Input with more than one document is an error. Use `yaml_decode_all` for multi-document input.\n" +
			"* `.nan` is an error, because Terraform numbers cannot hold NaN.\n" +
			"* The tags `!!str`, `!!int`, `!!float`, `!!bool`, and `!!null` work. Any other tag, such as `!Ref` or `!!binary`, is an error.",
		Parameters: []function.Parameter{
			function.StringParameter{
				Name:                "src",
				MarkdownDescription: "The YAML text. It must hold one document or none.",
			},
		},
		// Dynamic, because the type depends on the YAML text.
		Return: function.DynamicReturn{},
	}
}

func (f YAML12DecodeFunction) Run(ctx context.Context, req function.RunRequest, resp *function.RunResponse) {
	var src string

	resp.Error = req.Arguments.Get(ctx, &src)
	if resp.Error != nil {
		return
	}

	v, err := decodeYAML12(ctx, src)
	if err != nil {
		resp.Error = function.NewArgumentFuncError(0, err.Error())
		return
	}
	result := types.DynamicValue(v)
	resp.Error = resp.Result.Set(ctx, &result)
}

// maxYAML12AliasValues stops an alias bomb, a small input whose aliases expand to billions of values.
const maxYAML12AliasValues = 1_000_000

func decodeYAML12(ctx context.Context, src string) (attr.Value, error) {
	dec := yaml.NewDecoder(strings.NewReader(rewriteYAML12Directive(src)))
	var doc yaml.Node
	if err := dec.Decode(&doc); err == io.EOF {
		return types.DynamicNull(), nil
	} else if err != nil {
		return nil, errors.New(strings.TrimPrefix(err.Error(), "yaml: "))
	}
	if err := dec.Decode(&yaml.Node{}); err != io.EOF {
		return nil, errors.New("the input holds more than one YAML document")
	}

	d := yaml12Decoder{expanding: map[*yaml.Node]bool{}}
	return d.value(ctx, doc.Content[0], false)
}

type yaml12Decoder struct {
	aliasValues int
	// expanding holds the anchored nodes whose alias expansion is in progress, to find cycles.
	expanding map[*yaml.Node]bool
}

func (d *yaml12Decoder) value(ctx context.Context, n *yaml.Node, viaAlias bool) (attr.Value, error) {
	if viaAlias {
		d.aliasValues++
		if d.aliasValues > maxYAML12AliasValues {
			return nil, fmt.Errorf("aliases expand to more than %d values", maxYAML12AliasValues)
		}
	}

	switch n.Kind {
	case yaml.ScalarNode:
		return yaml12Scalar(n)
	case yaml.AliasNode:
		if d.expanding[n.Alias] {
			return nil, yaml12NodeError(n, "the alias *%s refers to a value that contains it", n.Value)
		}
		d.expanding[n.Alias] = true
		v, err := d.value(ctx, n.Alias, true)
		delete(d.expanding, n.Alias)
		return v, err
	case yaml.SequenceNode:
		elemTypes := []attr.Type{}
		elems := []attr.Value{}
		for _, c := range n.Content {
			elem, err := d.value(ctx, c, viaAlias)
			if err != nil {
				return nil, err
			}
			elemTypes = append(elemTypes, elem.Type(ctx))
			elems = append(elems, elem)
		}
		tuple, diags := types.TupleValue(elemTypes, elems)
		if diags.HasError() {
			return nil, fmt.Errorf("converting a YAML sequence: %v", diags)
		}
		return tuple, nil
	case yaml.MappingNode:
		return d.mapping(ctx, n, viaAlias)
	default:
		return nil, yaml12NodeError(n, "unexpected YAML node kind %d", n.Kind)
	}
}

func (d *yaml12Decoder) mapping(ctx context.Context, n *yaml.Node, viaAlias bool) (attr.Value, error) {
	attrs := map[string]attr.Value{}
	explicit := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]

		// Merged keys never replace a key that is already set, so a key in the map always wins.
		if k.ShortTag() == "!!merge" {
			sources := []*yaml.Node{v}
			if target := yaml12Deref(v); target.Kind == yaml.SequenceNode {
				sources = target.Content
			}
			for _, s := range sources {
				merged, err := d.value(ctx, s, viaAlias)
				if err != nil {
					return nil, err
				}
				obj, ok := merged.(types.Object)
				if !ok {
					return nil, yaml12NodeError(s, "a merge key (<<) value must be a map or a list of maps")
				}
				for name, av := range obj.Attributes() {
					if _, set := attrs[name]; !set {
						attrs[name] = av
					}
				}
			}
			continue
		}

		key := yaml12Deref(k)
		if key.Kind != yaml.ScalarNode {
			return nil, yaml12NodeError(k, "a map key must be a scalar")
		}
		if explicit[key.Value] {
			return nil, yaml12NodeError(k, "the key %q is already defined", key.Value)
		}
		explicit[key.Value] = true
		av, err := d.value(ctx, v, viaAlias)
		if err != nil {
			return nil, err
		}
		attrs[key.Value] = av
	}

	attrTypes := map[string]attr.Type{}
	for name, av := range attrs {
		attrTypes[name] = av.Type(ctx)
	}
	obj, diags := types.ObjectValue(attrTypes, attrs)
	if diags.HasError() {
		return nil, fmt.Errorf("converting a YAML mapping: %v", diags)
	}
	return obj, nil
}

// yaml12Scalar decodes a scalar with the YAML 1.2 core schema. The tag that go-yaml resolves for a plain
// scalar uses some YAML 1.1 rules, so the function reads only tags written in the input.
func yaml12Scalar(n *yaml.Node) (attr.Value, error) {
	tag := ""
	if n.Style&yaml.TaggedStyle != 0 {
		tag = n.ShortTag()
	} else if n.Style != 0 || n.Tag == "!" {
		// A quoted or block scalar without a tag is a string. So is a scalar with the non-specific tag "!".
		return types.StringValue(n.Value), nil
	}

	switch tag {
	case "!!str":
		return types.StringValue(n.Value), nil
	case "", "!!null", "!!bool", "!!int", "!!float":
	default:
		return nil, yaml12NodeError(n, "the tag %q is not supported", tag)
	}

	v, resolved, err := resolveYAML12(n.Value)
	if err != nil {
		return nil, yaml12NodeError(n, "%s", err)
	}
	if tag != "" && tag != resolved && (tag != "!!float" || resolved != "!!int") {
		return nil, yaml12NodeError(n, "the value does not match its %q tag", tag)
	}
	return v, nil
}

var (
	yaml12Decimal = regexp.MustCompile(`^[-+]?[0-9]+$`)
	yaml12Octal   = regexp.MustCompile(`^0o[0-7]+$`)
	yaml12Hex     = regexp.MustCompile(`^0x[0-9a-fA-F]+$`)
	yaml12Float   = regexp.MustCompile(`^[-+]?(\.[0-9]+|[0-9]+(\.[0-9]*)?)([eE][-+]?[0-9]+)?$`)
	yaml12Inf     = regexp.MustCompile(`^[-+]?\.(inf|Inf|INF)$`)
)

// resolveYAML12 returns the value of a plain scalar and its YAML 1.2 core schema tag.
func resolveYAML12(s string) (attr.Value, string, error) {
	switch s {
	case "", "~", "null", "Null", "NULL":
		return types.DynamicNull(), "!!null", nil
	case "true", "True", "TRUE":
		return types.BoolValue(true), "!!bool", nil
	case "false", "False", "FALSE":
		return types.BoolValue(false), "!!bool", nil
	case ".nan", ".NaN", ".NAN":
		return nil, "!!float", errors.New("NaN is not a valid number")
	}

	// The base is explicit, because big.Int with base 0 reads "0644" as octal and accepts "1_000".
	var digits string
	base := 0
	switch {
	case yaml12Decimal.MatchString(s):
		digits, base = s, 10
	case yaml12Octal.MatchString(s):
		digits, base = s[2:], 8
	case yaml12Hex.MatchString(s):
		digits, base = s[2:], 16
	}
	if base != 0 {
		i, _ := new(big.Int).SetString(digits, base)
		return types.NumberValue(new(big.Float).SetInt(i)), "!!int", nil
	}

	if yaml12Inf.MatchString(s) {
		return types.NumberValue(new(big.Float).SetInf(s[0] == '-')), "!!float", nil
	}
	if yaml12Float.MatchString(s) {
		// The same precision as go-cty, which Terraform uses for numbers.
		f, _, err := big.ParseFloat(s, 10, 512, big.ToNearestEven)
		if err != nil {
			return nil, "", err
		}
		return types.NumberValue(f), "!!float", nil
	}
	return types.StringValue(s), "!!str", nil
}

func yaml12Deref(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

func yaml12NodeError(n *yaml.Node, format string, args ...any) error {
	return fmt.Errorf("line %d, column %d: %s", n.Line, n.Column, fmt.Sprintf(format, args...))
}

var yaml12Directive = regexp.MustCompile(`^(?:\x{FEFF})?%YAML[ \t]+1\.(2)(?:[ \t\r\n]|$)`)

// rewriteYAML12Directive changes "%YAML 1.2" to "%YAML 1.1", because go-yaml rejects version 1.2.
// The length stays the same, so error positions stay correct. The decode uses YAML 1.2 rules either way.
func rewriteYAML12Directive(src string) string {
	offset := 0
	for _, line := range strings.SplitAfter(src, "\n") {
		if m := yaml12Directive.FindStringSubmatchIndex(line); m != nil {
			i := offset + m[2]
			return src[:i] + "1" + src[i+1:]
		}
		// Directives come before the document, after only comments, blank lines, and other directives.
		trimmed := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if trimmed != "" && trimmed[0] != '#' && trimmed[0] != '%' {
			break
		}
		offset += len(line)
	}
	return src
}
