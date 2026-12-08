// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
)

// outputConfig returns a config whose "test" output holds expr.
func outputConfig(expr string) string {
	return `
output "test" {
  value = ` + expr + `
}
`
}

// unknownConfig adds a resource whose output stays unknown until apply.
func unknownConfig(expr string) string {
	return `
resource "terraform_data" "test" {
  input = "late-boom"
}
` + outputConfig(expr)
}

func errorTest(t *testing.T, config string, expectError string) {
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

func outputTest(t *testing.T, config string, expected knownvalue.Check) {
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

// unknownAtPlanOutputTest checks that the "test" output is unknown at plan time and equals expected after apply.
func unknownAtPlanOutputTest(t *testing.T, config string, expected knownvalue.Check) {
	t.Helper()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectUnknownOutputValue("test")},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownOutputValue("test", expected),
				},
			},
		},
	})
}
