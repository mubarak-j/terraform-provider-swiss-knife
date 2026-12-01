# terraform-provider-swiss-knife

swiss-knife is a functions-only provider for Terraform 1.8+ and OpenTofu 1.7+. It ships pure utility functions that users asked for in GitHub issues and that no core release or well-adopted provider ships.

The provider is in early development and has no release yet.

## Usage

Add the provider to `required_providers`, and then call its functions with the `provider::swiss-knife::` prefix:

```terraform
terraform {
  required_providers {
    swiss-knife = {
      source = "mubarak-j/swiss-knife"
    }
  }
}

variable "region" {
  type = string
}

locals {
  region = var.region != "" ? var.region : provider::swiss-knife::raise("var.region must not be empty")
}
```

The provider has no configuration, resources, or data sources.

## Requirements

- Terraform 1.8+ or OpenTofu 1.7+
- Go, at the version in `go.mod`, to build the provider

## Development

| Task | Command |
| --- | --- |
| Build and install the provider | `go install` |
| Run the tests with Terraform | `make test` |
| Run the tests with OpenTofu | `TF_ACC_TERRAFORM_PATH="$(command -v tofu)" TF_ACC_PROVIDER_HOST=registry.opentofu.org make test` |
| Regenerate the docs in `docs/` | `make generate` |
| Run the linters | `make lint` |

The function tests start the provider in-process, so they need no credentials and create no real resources. CI runs them on the oldest supported and the newest Terraform and OpenTofu releases.

## License

[MPL-2.0](LICENSE). This repo started from the [hashicorp/terraform-provider-scaffolding-framework](https://github.com/hashicorp/terraform-provider-scaffolding-framework) template, so the template files keep their HashiCorp copyright notices.
