// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// Ensure SwissKnifeProvider satisfies various provider interfaces.
var _ provider.Provider = &SwissKnifeProvider{}
var _ provider.ProviderWithFunctions = &SwissKnifeProvider{}

// SwissKnifeProvider is a functions-only provider: it has no configuration,
// resources, or data sources.
type SwissKnifeProvider struct {
	// version is set to the provider version on release, "dev" when the
	// provider is built and ran locally, and "test" when running acceptance
	// testing.
	version string
}

func (p *SwissKnifeProvider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "swiss-knife"
	resp.Version = p.version
}

func (p *SwissKnifeProvider) Schema(ctx context.Context, req provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Pure utility functions for Terraform 1.8+ and OpenTofu 1.7+.",
	}
}

func (p *SwissKnifeProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
}

func (p *SwissKnifeProvider) Resources(ctx context.Context) []func() resource.Resource {
	return nil
}

func (p *SwissKnifeProvider) DataSources(ctx context.Context) []func() datasource.DataSource {
	return nil
}

func (p *SwissKnifeProvider) Functions(ctx context.Context) []func() function.Function {
	return []func() function.Function{
		NewRaiseFunction,
		NewYAMLDecodeAllFunction,
		NewSliceFunction,
		NewDotenvDecodeFunction,
		NewReverseDNSFunction,
		NewCIDRMergeFunction,
		NewYAML12DecodeFunction,
		NewJSONEncodePrettyFunction,
		NewTimezoneConvertFunction,
	}
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &SwissKnifeProvider{
			version: version,
		}
	}
}
