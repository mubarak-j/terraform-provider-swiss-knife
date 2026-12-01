// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
)

// raiseOutputConfig returns a config whose "test" output holds expr.
func raiseOutputConfig(expr string) string {
	return `
output "test" {
  value = ` + expr + `
}
`
}

// raiseUnknownConfig adds a resource whose output stays unknown until apply.
func raiseUnknownConfig(expr string) string {
	return `
resource "terraform_data" "test" {
  input = "late-boom"
}
` + raiseOutputConfig(expr)
}

func raiseErrorTest(t *testing.T, config string, expectError string) {
	t.Helper()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      config,
				ExpectError: regexp.MustCompile(expectError),
			},
		},
	})
}

func raiseOutputTest(t *testing.T, config string, expected knownvalue.Check) {
	t.Helper()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownOutputValue("test", expected),
				},
			},
		},
	})
}

func TestRaiseFunction_Fails(t *testing.T) {
	raiseErrorTest(t, raiseOutputConfig(`provider::swiss-knife::raise("boom")`), `(failed|parameter):\s+boom`)
}

func TestRaiseFunction_EmptyMessage(t *testing.T) {
	raiseErrorTest(t, raiseOutputConfig(`provider::swiss-knife::raise("")`), `raise was called with an empty\s+message`)
}

func TestRaiseFunction_NullMessage(t *testing.T) {
	raiseErrorTest(t, raiseOutputConfig(`provider::swiss-knife::raise(null)`), `argument must not be null`)
}

func TestRaiseFunction_BranchNotTaken(t *testing.T) {
	raiseOutputTest(t, raiseOutputConfig(`true ? "ok" : provider::swiss-knife::raise("boom")`), knownvalue.StringExact("ok"))
}

func TestRaiseFunction_BranchTaken(t *testing.T) {
	raiseErrorTest(t, raiseOutputConfig(`false ? "ok" : provider::swiss-knife::raise("boom")`), `(failed|parameter):\s+boom`)
}

func TestRaiseFunction_ListBranch(t *testing.T) {
	raiseOutputTest(t,
		raiseOutputConfig(`true ? ["a", "b"] : provider::swiss-knife::raise("boom")`),
		knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("a"), knownvalue.StringExact("b")}),
	)
}

func TestRaiseFunction_Try(t *testing.T) {
	raiseOutputTest(t, raiseOutputConfig(`try(provider::swiss-knife::raise("boom"), "fallback")`), knownvalue.StringExact("fallback"))
}

func TestRaiseFunction_UnknownConditionPlan(t *testing.T) {
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:             raiseUnknownConfig(`terraform_data.test.output == "y" ? "ok" : provider::swiss-knife::raise("boom")`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestRaiseFunction_UnknownConditionApply(t *testing.T) {
	raiseErrorTest(t, raiseUnknownConfig(`terraform_data.test.output == "y" ? "ok" : provider::swiss-knife::raise("boom")`), `(failed|parameter):\s+boom`)
}

func TestRaiseFunction_UnknownMessage(t *testing.T) {
	raiseErrorTest(t, raiseUnknownConfig(`provider::swiss-knife::raise(terraform_data.test.output)`), `(failed|parameter):\s+late-boom`)
}

// The dynamic return type matters only here: with an unknown message, the call is skipped at plan
// time and its unknown result must fit next to a list.
func TestRaiseFunction_ListBranchUnknownMessage(t *testing.T) {
	raiseOutputTest(t,
		raiseUnknownConfig(`true ? ["a", "b"] : provider::swiss-knife::raise(terraform_data.test.output)`),
		knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("a"), knownvalue.StringExact("b")}),
	)
}

func TestRaiseFunction_WhitespaceMessage(t *testing.T) {
	raiseErrorTest(t, raiseOutputConfig(`provider::swiss-knife::raise("   ")`), `raise was called with an empty\s+message`)
}

// Pins the documented behavior: raise fails inside another function's arguments, even when they are not needed.
func TestRaiseFunction_InsideFunctionArgument(t *testing.T) {
	raiseErrorTest(t, raiseOutputConfig(`coalesce("x", provider::swiss-knife::raise("boom"))`), `(failed|parameter):\s+boom`)
}
