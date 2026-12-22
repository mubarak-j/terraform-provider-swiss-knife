// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
)

func TestJSONEncodePrettyFunction_Object(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::json_encode_pretty({
    b = [1, 2.5, -3e-7]
    a = "x<&>y"
    c = null
    d = {}
    e = []
    f = { g = true, h = "line\n\"q\"" }
  })`),
		knownvalue.StringExact(`{
  "a": "x<&>y",
  "b": [
    1,
    2.5,
    -0.0000003
  ],
  "c": null,
  "d": {},
  "e": [],
  "f": {
    "g": true,
    "h": "line\n\"q\""
  }
}`),
	)
}

func TestJSONEncodePrettyFunction_Primitives(t *testing.T) {
	cases := map[string]string{
		`"a"`:                     `"a"`,
		`12345678901234567890123`: `12345678901234567890123`,
		`false`:                   `false`,
		`[]`:                      `[]`,
		`toset(["b", "a"])`:       "[\n  \"a\",\n  \"b\"\n]",
		`tomap({ z = 1, y = 2 })`: "{\n  \"y\": 2,\n  \"z\": 1\n}",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			outputTest(t, outputConfig(`provider::swiss-knife::json_encode_pretty(`+expr+`)`), knownvalue.StringExact(want))
		})
	}
}

// The output decodes to the same value as core jsonencode output, so only whitespace differs.
func TestJSONEncodePrettyFunction_MatchesJsonencode(t *testing.T) {
	outputTest(t,
		outputConfig(`[for v in [
    { Version = "2012-10-17", Statement = [{ Effect = "Allow", Action = ["s3:GetObject"], Resource = "*" }] },
    [1, "two", null, { three = [3.25] }],
    "héllo \u2028 <b>",
  ] : jsonencode(jsondecode(provider::swiss-knife::json_encode_pretty(v))) == jsonencode(v)]`),
		knownvalue.ListExact([]knownvalue.Check{knownvalue.Bool(true), knownvalue.Bool(true), knownvalue.Bool(true)}),
	)
}

// Numbers have the same text as in core jsonencode output, so only whitespace differs.
func TestJSONEncodePrettyFunction_NumberText(t *testing.T) {
	outputTest(t,
		// One line, because OpenTofu 1.7 does not find a provider function in a multi-line expression in parentheses.
		outputConfig(`replace(provider::swiss-knife::json_encode_pretty([-3e-7, 0.1, 1e30, 12345678901234567890123, 1/3]), "/\\s/", "") == jsonencode([-3e-7, 0.1, 1e30, 12345678901234567890123, 1/3])`),
		knownvalue.Bool(true),
	)
}

func TestJSONEncodePrettyFunction_Null(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::json_encode_pretty(null)`), `argument\s+must\s+not\s+be\s+null`)
}

func TestJSONEncodePrettyFunction_Sensitive(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::json_encode_pretty({ a = sensitive("s") })`), `Output\s+refers\s+to\s+sensitive\s+values`)
}

func TestJSONEncodePrettyFunction_Unknown(t *testing.T) {
	unknownAtPlanOutputTest(t,
		unknownConfig(`provider::swiss-knife::json_encode_pretty({ a = terraform_data.test.output })`),
		knownvalue.StringExact("{\n  \"a\": \"late-boom\"\n}"),
	)
}

// Terraform 1.8+ and OpenTofu 1.7+ skip the call when a nested value is unknown, so only a direct Run reaches this guard.
func TestJSONEncodePrettyRun_NestedUnknown(t *testing.T) {
	value := types.ObjectValueMust(
		map[string]attr.Type{"a": types.StringType},
		map[string]attr.Value{"a": types.StringUnknown()},
	)
	req := function.RunRequest{Arguments: function.NewArgumentsData([]attr.Value{types.DynamicValue(value)})}
	resp := &function.RunResponse{Result: function.NewResultData(types.StringNull())}
	JSONEncodePrettyFunction{}.Run(context.Background(), req, resp)
	if resp.Error != nil {
		t.Fatalf("Run failed: %v", resp.Error)
	}
	if !resp.Result.Value().IsUnknown() {
		t.Errorf("Run result = %v, want unknown", resp.Result.Value())
	}
}
