# Contributing

## Adding a function

Each function must be pure and offline. If a function needs environment variables, files, the network, the clock, or randomness, it does not belong in this provider yet.

1. Write the tests in `internal/provider/<name>_function_test.go`. Cover known, null, and unknown arguments. `raise_function_test.go` shows the pattern.
2. Run the tests, and make sure that they fail.
3. Write the function in `internal/provider/<name>_function.go`.
4. Add the function's constructor to `Functions()` in `internal/provider/provider.go`.
5. Add an example in `examples/functions/<name>/function.tf`. If the example is missing, `TestFunctionExamples` fails.
6. Run `make generate`, and commit the changes under `docs/`. If `docs/` is out of date, CI fails.
7. Add a line under `FEATURES:` in `CHANGELOG.md`.

Do not add `tfversion.SkipBelow` to tests. OpenTofu reports its own version, so a version gate for Terraform 1.8 skips OpenTofu 1.7 without a failure.

## Running the tests

The tests start the provider in-process. They need no credentials and create no real resources.

| CLI | Command |
| --- | --- |
| Terraform | `go test ./internal/provider/` |
| OpenTofu | `TF_ACC_TERRAFORM_PATH="$(command -v tofu)" TF_ACC_PROVIDER_HOST=registry.opentofu.org go test ./internal/provider/` |

OpenTofu looks up providers on `registry.opentofu.org`, so the tests need `TF_ACC_PROVIDER_HOST` for OpenTofu. CI runs the tests on Terraform 1.8, the latest Terraform, OpenTofu 1.7, and the latest OpenTofu.

The engines print function errors in different formats:

- Terraform prints `Call to function "<name>" failed: <message>`.
- OpenTofu prints `Invalid value for "<parameter>" parameter: <message>`.
- Both engines wrap long messages across lines.

Write `ExpectError` patterns that match both formats, for example `(failed|parameter):\s+<message>`. In a long pattern, put `\s+` between the words.

## Go version

`go.mod` sets the Go version. If your local Go is older, Go downloads the newer toolchain. That download can make `make test` fail with `go: no such tool "covdata"`. To fix this, install the Go version from `go.mod`.
