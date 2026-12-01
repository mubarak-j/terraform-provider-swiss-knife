// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/function"
)

var _ function.Function = RaiseFunction{}

func NewRaiseFunction() function.Function {
	return RaiseFunction{}
}

type RaiseFunction struct{}

func (f RaiseFunction) Metadata(_ context.Context, _ function.MetadataRequest, resp *function.MetadataResponse) {
	resp.Name = "raise"
}

func (f RaiseFunction) Definition(_ context.Context, _ function.DefinitionRequest, resp *function.DefinitionResponse) {
	resp.Definition = function.Definition{
		Summary: "Fails with a custom error message",
		MarkdownDescription: "Stops evaluation with the given error message. " +
			"Use it in the branch of a conditional expression that must not happen, for example " +
			"`var.region != \"\" ? var.region : provider::swiss-knife::raise(\"var.region must not be empty\")`. " +
			"A call in the branch that is not taken does not fail. " +
			"If the condition is unknown during plan, the error appears during apply. " +
			"The engine evaluates every function argument, so `raise` also fails inside another call, " +
			"for example `coalesce(var.region, provider::swiss-knife::raise(\"...\"))`. " +
			"Use a conditional expression instead. `try()` and `can()` catch the error.\n\n" +
			"~> **Warning:** Do not pass sensitive values. The message appears in plain text in the error output.",
		Parameters: []function.Parameter{
			function.StringParameter{
				Name:                "message",
				MarkdownDescription: "The error message to show.",
			},
		},
		// Dynamic, so a call fits either branch of a conditional whatever the other branch's type.
		Return: function.DynamicReturn{},
	}
}

func (f RaiseFunction) Run(ctx context.Context, req function.RunRequest, resp *function.RunResponse) {
	var message string

	resp.Error = req.Arguments.Get(ctx, &message)
	if resp.Error != nil {
		return
	}

	if strings.TrimSpace(message) == "" {
		resp.Error = function.NewArgumentFuncError(0, "raise was called with an empty message")
		return
	}

	resp.Error = function.NewFuncError(message)
}
