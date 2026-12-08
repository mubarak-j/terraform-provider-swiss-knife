// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var _ function.Function = SliceFunction{}

func NewSliceFunction() function.Function {
	return SliceFunction{}
}

type SliceFunction struct{}

func (f SliceFunction) Metadata(_ context.Context, _ function.MetadataRequest, resp *function.MetadataResponse) {
	resp.Name = "slice"
}

func (f SliceFunction) Definition(_ context.Context, _ function.DefinitionRequest, resp *function.DefinitionResponse) {
	resp.Definition = function.Definition{
		Summary: "Returns part of a list or a tuple, with negative indices and a step",
		MarkdownDescription: "Returns the items of `list` from `start` up to, but not including, `end`, " +
			"taking every `step`th item. Set `start`, `end`, and `step` in the `options` object, " +
			"for example `slice(l, { start = -3 })`. The rules are the same as Python `list[start:end:step]`:\n\n" +
			"* A missing or `null` key means the default. `{}` returns the whole list. The default step is `1`.\n" +
			"* A negative index counts from the end, so `-1` is the last item.\n" +
			"* An index outside the list moves to the nearest end of the list. It does not fail.\n" +
			"* A negative step walks backward, so `slice(l, { step = -1 })` reverses the list. A step of `0` fails.\n" +
			"* With a negative step, an explicit end of `-1` means the last item, so `slice(l, { end = -1, step = -1 })` returns `[]`. " +
			"Leave out `end` to include the first item.\n\n" +
			"A list returns a list, and a tuple returns a tuple. A set fails, because a set has no index order. Call `tolist()` first.\n\n" +
			"To get one item from the end, use core `element(list, -1)` in Terraform 1.10+ and OpenTofu 1.10+.",
		Parameters: []function.Parameter{
			function.DynamicParameter{
				Name:                "list",
				MarkdownDescription: "The list or tuple to slice.",
				// Without this, Terraform returns an unknown result when any item is unknown.
				AllowUnknownValues: true,
			},
			// An object, not three nullable numbers, because OpenTofu fails calls with a null argument (opentofu#4819).
			function.DynamicParameter{
				Name:                "options",
				MarkdownDescription: "An object with the optional keys `start` (the first index to keep), `end` (the index to stop before), and `step`.",
			},
		},
		// Dynamic, because a list returns a list and a tuple returns a tuple.
		Return: function.DynamicReturn{},
	}
}

func (f SliceFunction) Run(ctx context.Context, req function.RunRequest, resp *function.RunResponse) {
	var list, options types.Dynamic

	resp.Error = req.Arguments.Get(ctx, &list, &options)
	if resp.Error != nil {
		return
	}

	if list.IsUnknown() || list.IsUnderlyingValueUnknown() {
		resp.Error = resp.Result.Set(ctx, types.DynamicUnknown())
		return
	}

	start, end, step, unknown, funcErr := sliceOptions(options.UnderlyingValue())
	if funcErr != nil {
		resp.Error = funcErr
		return
	}
	if unknown {
		resp.Error = resp.Result.Set(ctx, types.DynamicUnknown())
		return
	}

	var result attr.Value
	switch v := list.UnderlyingValue().(type) {
	case basetypes.ListValue:
		all := v.Elements()
		elems := []attr.Value{}
		for _, i := range sliceIndexes(len(all), start, end, step) {
			elems = append(elems, all[i])
		}
		out, diags := types.ListValue(v.ElementType(ctx), elems)
		if diags.HasError() {
			resp.Error = function.FuncErrorFromDiags(ctx, diags)
			return
		}
		result = out
	case basetypes.TupleValue:
		all, allTypes := v.Elements(), v.ElementTypes(ctx)
		elems, elemTypes := []attr.Value{}, []attr.Type{}
		for _, i := range sliceIndexes(len(all), start, end, step) {
			elems = append(elems, all[i])
			elemTypes = append(elemTypes, allTypes[i])
		}
		out, diags := types.TupleValue(elemTypes, elems)
		if diags.HasError() {
			resp.Error = function.FuncErrorFromDiags(ctx, diags)
			return
		}
		result = out
	case basetypes.SetValue:
		resp.Error = function.NewArgumentFuncError(0, "cannot slice a set, because a set has no index order. Call tolist() first")
		return
	default:
		// The type only, never the value, because the value can be sensitive.
		resp.Error = function.NewArgumentFuncError(0, fmt.Sprintf("list must be a list or a tuple, not %s", typeName(v)))
		return
	}

	resp.Error = resp.Result.Set(ctx, types.DynamicValue(result))
}

// sliceOptions reads start, end, and step from the options object or map. It reports unknown
// when a value is unknown. Terraform 1.8+ and OpenTofu 1.7+ skip the call in that case, so this guards other callers.
func sliceOptions(v attr.Value) (start, end *int64, step int64, unknown bool, funcErr *function.FuncError) {
	var keys map[string]attr.Value
	switch o := v.(type) {
	case basetypes.ObjectValue:
		keys = o.Attributes()
	case basetypes.MapValue:
		keys = o.Elements()
	default:
		return nil, nil, 0, false, function.NewArgumentFuncError(1, fmt.Sprintf("options must be an object, such as { start = 1 }, not %s", typeName(v)))
	}

	// Check every key before any value, in sorted order, so the same input always gives the same result.
	names := slices.Sorted(maps.Keys(keys))
	for _, key := range names {
		if key != "start" && key != "end" && key != "step" {
			return nil, nil, 0, false, function.NewArgumentFuncError(1, fmt.Sprintf("options has an unknown key %q. Use start, end, or step", key))
		}
	}

	step = 1
	for _, key := range names {
		value := keys[key]
		if value.IsUnknown() {
			return nil, nil, 0, true, nil
		}
		if value.IsNull() {
			continue
		}
		number, ok := value.(basetypes.NumberValue)
		if !ok || !number.ValueBigFloat().IsInt() {
			return nil, nil, 0, false, function.NewArgumentFuncError(1, fmt.Sprintf("options.%s must be a whole number", key))
		}
		// Int64 moves a value outside the int64 range to the nearest int64 value. The clamp in sliceIndexes gives the same result.
		i, _ := number.ValueBigFloat().Int64()
		switch key {
		case "start":
			start = &i
		case "end":
			end = &i
		case "step":
			if i == 0 {
				return nil, nil, 0, false, function.NewArgumentFuncError(1, "options.step must not be 0")
			}
			step = i
		}
	}
	return start, end, step, false, nil
}

// typeName names the kind of a framework value in words, for error messages.
func typeName(v attr.Value) string {
	switch v.(type) {
	case basetypes.MapValue:
		return "a map"
	case basetypes.ObjectValue:
		return "an object"
	case basetypes.StringValue:
		return "a string"
	case basetypes.BoolValue:
		return "a bool"
	case basetypes.NumberValue:
		return "a number"
	case basetypes.ListValue:
		return "a list"
	case basetypes.TupleValue:
		return "a tuple"
	case basetypes.SetValue:
		return "a set"
	default:
		return "this type"
	}
}

// sliceIndexes returns the indexes that Python list[start:end:step] keeps, in output order.
// A nil start or end means the Python default. The caller makes sure that step is not 0.
func sliceIndexes(length int, start, end *int64, step int64) []int {
	n := int64(length)
	lower, upper := int64(0), n
	if step < 0 {
		lower, upper = -1, n-1
	}

	// The same clamp as CPython PySlice_AdjustIndices. It stays in int64, so extreme values do not overflow.
	adjust := func(v *int64, def int64) int64 {
		if v == nil {
			return def
		}
		i := *v
		if i < 0 {
			i += n
			if i < lower {
				i = lower
			}
		} else if i > upper {
			i = upper
		}
		return i
	}

	var i, stop int64
	if step > 0 {
		i, stop = adjust(start, lower), adjust(end, upper)
	} else {
		i, stop = adjust(start, upper), adjust(end, lower)
	}

	var out []int
	for (step > 0 && i < stop) || (step < 0 && i > stop) {
		out = append(out, int(i))
		// Stop before i += step can overflow: the distance to stop always fits in int64.
		if (step > 0 && step >= stop-i) || (step < 0 && step <= stop-i) {
			break
		}
		i += step
	}
	return out
}
