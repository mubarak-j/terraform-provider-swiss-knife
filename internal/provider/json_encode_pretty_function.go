// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var _ function.Function = JSONEncodePrettyFunction{}

func NewJSONEncodePrettyFunction() function.Function {
	return JSONEncodePrettyFunction{}
}

type JSONEncodePrettyFunction struct{}

func (f JSONEncodePrettyFunction) Metadata(_ context.Context, _ function.MetadataRequest, resp *function.MetadataResponse) {
	resp.Name = "json_encode_pretty"
}

func (f JSONEncodePrettyFunction) Definition(_ context.Context, _ function.DefinitionRequest, resp *function.DefinitionResponse) {
	resp.Definition = function.Definition{
		Summary: "Encodes a value as JSON with an indent of two spaces",
		MarkdownDescription: "Encodes `value` as JSON, like core `jsonencode`, but puts each item on its own line with an indent of two spaces.\n\n" +
			"* Object and map keys are in sorted order, as in `jsonencode`.\n" +
			"* Numbers keep their full precision.\n" +
			"* The characters `<`, `>`, and `&` stay as they are. `jsonencode` escapes them as `\\u003c`, `\\u003e`, and `\\u0026`.\n" +
			"* An empty object is `{}`, and an empty list is `[]`.\n" +
			"* The output does not end with a newline. To write a file, add one, for example `\"${provider::swiss-knife::json_encode_pretty(v)}\\n\"`.\n\n" +
			"`jsondecode` of the output gives the same value as `jsondecode` of the `jsonencode` output.",
		Parameters: []function.Parameter{
			function.DynamicParameter{
				Name:                "value",
				MarkdownDescription: "The value to encode.",
			},
		},
		Return: function.StringReturn{},
	}
}

func (f JSONEncodePrettyFunction) Run(ctx context.Context, req function.RunRequest, resp *function.RunResponse) {
	var value types.Dynamic

	resp.Error = req.Arguments.Get(ctx, &value)
	if resp.Error != nil {
		return
	}

	data, err := jsonValue(value.UnderlyingValue())
	if errors.Is(err, errUnknownValue) {
		resp.Error = resp.Result.Set(ctx, types.StringUnknown())
		return
	}
	if err != nil {
		resp.Error = function.NewArgumentFuncError(0, err.Error())
		return
	}

	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(data); err != nil {
		resp.Error = function.NewFuncError(err.Error())
		return
	}

	resp.Error = resp.Result.Set(ctx, string(bytes.TrimSuffix(out.Bytes(), []byte("\n"))))
}

// Terraform 1.8+ and OpenTofu 1.7+ skip the call when the value holds an unknown value, so this guards other callers.
var errUnknownValue = errors.New("value is unknown")

// jsonValue converts a framework value to a value that encoding/json encodes the same way as core jsonencode.
// encoding/json sorts map keys, so objects and maps come out in sorted order.
func jsonValue(v attr.Value) (any, error) {
	if v.IsNull() {
		return nil, nil
	}
	if v.IsUnknown() {
		return nil, errUnknownValue
	}

	switch v := v.(type) {
	case basetypes.DynamicValue:
		return jsonValue(v.UnderlyingValue())
	case basetypes.StringValue:
		return v.ValueString(), nil
	case basetypes.BoolValue:
		return v.ValueBool(), nil
	case basetypes.NumberValue:
		// The same text as core jsonencode, so large numbers and long fractions keep their precision.
		return json.Number(v.ValueBigFloat().Text('f', -1)), nil
	case basetypes.ListValue:
		return jsonList(v.Elements())
	case basetypes.SetValue:
		return jsonList(v.Elements())
	case basetypes.TupleValue:
		return jsonList(v.Elements())
	case basetypes.MapValue:
		return jsonMap(v.Elements())
	case basetypes.ObjectValue:
		return jsonMap(v.Attributes())
	default:
		return nil, fmt.Errorf("value cannot be %s", typeName(v))
	}
}

func jsonList(elems []attr.Value) (any, error) {
	out := make([]any, len(elems))
	for i, e := range elems {
		var err error
		if out[i], err = jsonValue(e); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func jsonMap(elems map[string]attr.Value) (any, error) {
	out := make(map[string]any, len(elems))
	for k, e := range elems {
		var err error
		if out[k], err = jsonValue(e); err != nil {
			return nil, err
		}
	}
	return out, nil
}
