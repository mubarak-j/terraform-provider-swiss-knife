// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
)

func TestRaiseFunction_Fails(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::raise("boom")`), `(failed|parameter):\s+boom`)
}

func TestRaiseFunction_EmptyMessage(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::raise("")`), `raise was called with an empty\s+message`)
}

func TestRaiseFunction_NullMessage(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::raise(null)`), `argument must not be null`)
}

func TestRaiseFunction_BranchNotTaken(t *testing.T) {
	outputTest(t, outputConfig(`true ? "ok" : provider::swiss-knife::raise("boom")`), knownvalue.StringExact("ok"))
}

func TestRaiseFunction_BranchTaken(t *testing.T) {
	errorTest(t, outputConfig(`false ? "ok" : provider::swiss-knife::raise("boom")`), `(failed|parameter):\s+boom`)
}

func TestRaiseFunction_ListBranch(t *testing.T) {
	outputTest(t,
		outputConfig(`true ? ["a", "b"] : provider::swiss-knife::raise("boom")`),
		knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("a"), knownvalue.StringExact("b")}),
	)
}

func TestRaiseFunction_Try(t *testing.T) {
	outputTest(t, outputConfig(`try(provider::swiss-knife::raise("boom"), "fallback")`), knownvalue.StringExact("fallback"))
}

func TestRaiseFunction_UnknownConditionPlan(t *testing.T) {
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:             unknownConfig(`terraform_data.test.output == "y" ? "ok" : provider::swiss-knife::raise("boom")`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestRaiseFunction_UnknownConditionApply(t *testing.T) {
	errorTest(t, unknownConfig(`terraform_data.test.output == "y" ? "ok" : provider::swiss-knife::raise("boom")`), `(failed|parameter):\s+boom`)
}

func TestRaiseFunction_UnknownMessage(t *testing.T) {
	errorTest(t, unknownConfig(`provider::swiss-knife::raise(terraform_data.test.output)`), `(failed|parameter):\s+late-boom`)
}

// The dynamic return type matters only here: with an unknown message, the call is skipped at plan
// time and its unknown result must fit next to a list.
func TestRaiseFunction_ListBranchUnknownMessage(t *testing.T) {
	outputTest(t,
		unknownConfig(`true ? ["a", "b"] : provider::swiss-knife::raise(terraform_data.test.output)`),
		knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("a"), knownvalue.StringExact("b")}),
	)
}

func TestRaiseFunction_WhitespaceMessage(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::raise("   ")`), `raise was called with an empty\s+message`)
}

// Pins the documented behavior: raise fails inside another function's arguments, even when they are not needed.
func TestRaiseFunction_InsideFunctionArgument(t *testing.T) {
	errorTest(t, outputConfig(`coalesce("x", provider::swiss-knife::raise("boom"))`), `(failed|parameter):\s+boom`)
}
