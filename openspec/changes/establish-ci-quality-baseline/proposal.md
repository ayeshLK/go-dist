# Proposal

## Why

The existing CI builds and tests `go-dist` on Linux and macOS, but contributors have no single command to reproduce the routine checks and CI does not explicitly cover all four documented OS and architecture combinations. Adopting the relevant checks from `komposyn-lg` would catch formatting, compatibility, and security regressions earlier while preserving the real-download smoke test.

## What Changes

- Add a non-mutating `make check` that checks formatting, verifies modules, runs `go vet` and unit tests, and builds the CLI. Use the same command locally and in pull request CI, document how to run it, and verify compatibility with the Go 1.23 minimum declared in `go.mod`. Run race tests in a separate Linux job.
- Give the real-download smoke test its own job matrix for Linux and macOS on amd64 and arm64. With isolated user configuration, install two official Go releases, verify the selected default, and verify that a project’s `toolchain` directive resolves to the managed version. Set `GOTOOLCHAIN=path` so automatic downloads cannot mask missing managed commands.
- Pin GitHub Actions to full commit SHAs, keep workflow permissions minimal, and configure Dependabot for GitHub Actions and Go modules. Run `govulncheck` and Go CodeQL in separate jobs so their results are visible independently of build and test failures.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. The smoke tests verify existing `distribution-management` requirements.

## Impact

- Adds a local verification entry point and contributor guidance, and updates GitHub Actions and Dependabot configuration.
- Native smoke tests use the official Go release service and runners for the four documented platform combinations.
- Release packaging, signing, and publishing are deferred to a separate proposal.
