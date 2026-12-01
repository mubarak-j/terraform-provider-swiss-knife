## Summary

<!-- What does this PR change, and why? -->

## New function checklist

If the PR adds no function, delete this section.

- [ ] The function is pure: no environment variables, files, network, clock, or randomness.
- [ ] The code is in `internal/provider/<name>_function.go`, and `provider.go` registers it.
- [ ] Tests cover known, null, and unknown arguments, and they pass with Terraform and with OpenTofu.
- [ ] `examples/functions/<name>/function.tf` exists.
- [ ] I ran `make generate` and committed the changes under `docs/`.
- [ ] `CHANGELOG.md` has an entry.
