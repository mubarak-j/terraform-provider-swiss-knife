// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"math"
	"math/big"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
)

func TestSliceIndexes(t *testing.T) {
	p := func(v int64) *int64 { return &v }
	all := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	reversed := []int{9, 8, 7, 6, 5, 4, 3, 2, 1, 0}

	// Python 3 produced each want value with list(range(length))[start:end:step].
	cases := []struct {
		length     int
		start, end *int64
		step       int64
		want       []int
	}{
		{10, nil, nil, 1, all},
		{10, p(0), p(-1), 1, []int{0, 1, 2, 3, 4, 5, 6, 7, 8}},
		{10, p(-3), nil, 1, []int{7, 8, 9}},
		{10, nil, nil, 2, []int{0, 2, 4, 6, 8}},
		{10, nil, nil, -1, reversed},
		{10, p(1), p(7), 3, []int{1, 4}},
		{10, p(8), p(2), -2, []int{8, 6, 4}},
		{10, p(-1), p(-1), -1, nil},
		{10, nil, p(-1), -1, nil},
		{10, p(0), p(100), 1, all},
		{10, p(-100), p(3), 1, []int{0, 1, 2}},
		{10, p(100), nil, -1, reversed},
		{10, nil, p(-100), -1, reversed},
		{10, p(5), p(2), 1, nil},
		{10, p(2), p(5), -1, nil},
		{0, nil, nil, 1, nil},
		{0, nil, nil, -1, nil},
		{2, p(-3), nil, 1, []int{0, 1}},
		{3, p(math.MinInt64), p(math.MaxInt64), 1, []int{0, 1, 2}},
		{3, p(math.MaxInt64), p(math.MinInt64), -1, []int{2, 1, 0}},
		{3, nil, nil, math.MaxInt64, []int{0}},
		{3, nil, nil, math.MinInt64, []int{2}},
	}

	str := func(v *int64) any {
		if v == nil {
			return "nil"
		}
		return *v
	}
	for _, tc := range cases {
		got := sliceIndexes(tc.length, tc.start, tc.end, tc.step)
		if !slices.Equal(got, tc.want) {
			t.Errorf("sliceIndexes(%d, %v, %v, %d) = %v, want %v", tc.length, str(tc.start), str(tc.end), tc.step, got, tc.want)
		}
	}
}

func stringChecks(values ...string) []knownvalue.Check {
	checks := []knownvalue.Check{}
	for _, v := range values {
		checks = append(checks, knownvalue.StringExact(v))
	}
	return checks
}

func TestSliceFunction_DropLast(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::slice(split("-", "a-b-c"), { end = -1 })`),
		knownvalue.ListExact(stringChecks("a", "b")),
	)
}

func TestSliceFunction_Step(t *testing.T) {
	checks := []knownvalue.Check{}
	for _, n := range []int64{1, 3, 5, 7, 9} {
		checks = append(checks, knownvalue.NumberExact(big.NewFloat(float64(n))))
	}
	outputTest(t, outputConfig(`provider::swiss-knife::slice(range(1, 11), { step = 2 })`), knownvalue.ListExact(checks))
}

func TestSliceFunction_LastThreeOfShortList(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::slice(tolist(["a", "b"]), { start = -3 })`),
		knownvalue.ListExact(stringChecks("a", "b")),
	)
}

func TestSliceFunction_Reverse(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::slice(tolist(["a", "b", "c"]), { step = -1 })`),
		knownvalue.ListExact(stringChecks("c", "b", "a")),
	)
}

func TestSliceFunction_MixedTuple(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::slice([1, "a", true], { step = -1 })`),
		knownvalue.TupleExact([]knownvalue.Check{
			knownvalue.Bool(true),
			knownvalue.StringExact("a"),
			knownvalue.NumberExact(big.NewFloat(1)),
		}),
	)
}

func TestSliceFunction_TupleStep(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::slice([1, "a", true], { start = 0, step = 2 })`),
		knownvalue.TupleExact([]knownvalue.Check{knownvalue.NumberExact(big.NewFloat(1)), knownvalue.Bool(true)}),
	)
}

func TestSliceFunction_EmptyTypedList(t *testing.T) {
	config := `
variable "l" {
  type    = list(string)
  default = []
}
` + outputConfig(`provider::swiss-knife::slice(var.l, {})`)
	outputTest(t, config, knownvalue.ListSizeExact(0))
}

func TestSliceFunction_EmptyResult(t *testing.T) {
	outputTest(t, outputConfig(`provider::swiss-knife::slice(tolist(["a", "b"]), { start = 1, end = 0 })`), knownvalue.ListSizeExact(0))
}

func TestSliceFunction_StepZero(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::slice(["a"], { step = 0 })`), `(failed|parameter):\s+options\.step\s+must\s+not\s+be\s+0`)
}

func TestSliceFunction_Set(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::slice(toset(["a"]), {})`), `Call\s+tolist\(\)\s+first`)
}

func TestSliceFunction_Map(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::slice({ a = 1 }, {})`), `must\s+be\s+a\s+list\s+or\s+a\s+tuple`)
}

func TestSliceFunction_NullList(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::slice(null, {})`), `argument\s+must\s+not\s+be\s+null`)
}

func TestSliceFunction_FractionIndex(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::slice(["a"], { start = 1.5 })`), `options\.start\s+must\s+be\s+a\s+whole\s+number`)
}

func TestSliceFunction_UnknownList(t *testing.T) {
	config := `
resource "terraform_data" "test" {
  input = ["a", "b", "c"]
}
` + outputConfig(`provider::swiss-knife::slice(terraform_data.test.output, { start = 1 })`)
	// A terraform_data input keeps the tuple type of the literal.
	unknownAtPlanOutputTest(t, config, knownvalue.TupleExact(stringChecks("b", "c")))
}

func TestSliceFunction_UnknownIndex(t *testing.T) {
	// length("late-boom") - 8 is 1 after apply.
	unknownAtPlanOutputTest(t,
		unknownConfig(`provider::swiss-knife::slice(tolist(["a", "b", "c"]), { start = length(terraform_data.test.output) - 8 })`),
		knownvalue.ListExact(stringChecks("b", "c")),
	)
}

func TestSliceFunction_UnknownItem(t *testing.T) {
	// Without AllowUnknownValues on list, Terraform returns an unknown result and count fails at plan time.
	config := `
resource "terraform_data" "test" {
  input = "late-boom"
}

locals {
  picked = provider::swiss-knife::slice(tolist(["a", terraform_data.test.output, "c"]), { start = 1 })
}

resource "terraform_data" "each" {
  count = length(local.picked)
  input = local.picked[count.index]
}

output "test" {
  value = terraform_data.each[*].output
}
`
	outputTest(t, config, knownvalue.TupleExact(stringChecks("late-boom", "c")))
}

func TestSliceFunction_Sensitive(t *testing.T) {
	errorTest(t,
		outputConfig(`provider::swiss-knife::slice(sensitive(tolist(["a", "b"])), { end = 1 })`),
		`Output\s+refers\s+to\s+sensitive\s+values`,
	)
}

func TestSliceFunction_NullOptionMeansDefault(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::slice(tolist(["a", "b", "c"]), { start = 1, end = null })`),
		knownvalue.ListExact(stringChecks("b", "c")),
	)
}

func TestSliceFunction_MapOptions(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::slice(tolist(["a", "b", "c"]), tomap({ end = -1 }))`),
		knownvalue.ListExact(stringChecks("a", "b")),
	)
}

func TestSliceFunction_HugeIndex(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::slice(tolist(["a", "b", "c"]), { start = -1e30, end = 1e30 })`),
		knownvalue.ListExact(stringChecks("a", "b", "c")),
	)
}

func TestSliceFunction_UnknownKey(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::slice(["a"], { stop = 1 })`), `unknown\s+key\s+"stop"`)
}

func TestSliceFunction_OptionsNotObject(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::slice(["a"], 1)`), `options\s+must\s+be\s+an\s+object`)
}

func TestSliceFunction_OptionsTuple(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::slice(["a"], [1, 2])`), `options\s+must\s+be\s+an\s+object,\s+such\s+as\s+\{\s+start\s+=\s+1\s+\},\s+not\s+a\s+tuple`)
}

func TestSliceFunction_OptionNotNumber(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::slice(["a"], { end = "x" })`), `options\.end\s+must\s+be\s+a\s+whole\s+number`)
}

func TestSliceOptions_BadKeyWinsOverUnknownValue(t *testing.T) {
	// Engines skip the call when an option is unknown, so only a direct call reaches this guard.
	// A bad key must fail on every run, whatever the map order.
	options := types.ObjectValueMust(
		map[string]attr.Type{"start": types.NumberType, "stop": types.NumberType},
		map[string]attr.Value{"start": types.NumberUnknown(), "stop": types.NumberValue(big.NewFloat(1))},
	)
	for range 50 {
		_, _, _, unknown, funcErr := sliceOptions(options)
		if funcErr == nil || unknown {
			t.Fatalf("sliceOptions() = unknown %v, error %v, want the unknown key error", unknown, funcErr)
		}
	}
}
