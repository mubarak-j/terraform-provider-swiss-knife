// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/provider"
)

// TestFunctionExamples fails when a registered function has no example, so every doc page gets one.
func TestFunctionExamples(t *testing.T) {
	ctx := context.Background()
	p := New("test")().(provider.ProviderWithFunctions)

	for _, newFunction := range p.Functions(ctx) {
		var meta function.MetadataResponse
		newFunction().Metadata(ctx, function.MetadataRequest{}, &meta)

		// Go runs tests from the package folder, internal/provider.
		path := filepath.Join("..", "..", "examples", "functions", meta.Name, "function.tf")
		if _, err := os.Stat(path); err != nil {
			t.Errorf("function %q has no example at %s", meta.Name, path)
		}
	}
}
