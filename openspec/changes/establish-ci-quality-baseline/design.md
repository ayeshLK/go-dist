# Design

## Context

The current CI job combines unit tests, a CLI build, and a live test that installs two Go releases. `go.mod` declares Go 1.23, while CI builds with Go 1.26.2. See [the proposal](proposal.md) for the scope of the change.

## Goals and non-goals

Give contributors a repeatable check for a clean checkout and give reviewers distinct results for code quality, minimum Go compatibility, races, native smoke tests, and security scans. Keep this change focused on repository verification. Release packaging, signing, and publishing belong to a separate proposal.

## Decisions

### Share the routine checks through `make check`

Run a check-only `gofmt` pass over tracked Go files and print any files that need formatting. Follow it with `go mod verify`, `go vet ./...`, `go test ./...`, and a CLI build to the ignored `bin/` directory. Where commands resolve modules, use read-only module mode so checks cannot update dependency metadata. Use `make check` in the primary CI job with the maintained Go toolchain. Keep the formatting toolchain consistent with the version documented for contributors.

Use a separate Linux job with the latest Go 1.23 patch to test and build the CLI. Set `GOTOOLCHAIN=local` and verify the selected version so Go cannot switch toolchains and conceal a minimum-version regression. Run `go test -race ./...` on Linux with the maintained toolchain. This keeps the compatibility check focused on build and runtime behavior and avoids repeating the race check across the native smoke matrix.

### Verify managed toolchain selection on native runners

Use an explicit matrix of Linux amd64, Linux arm64, macOS amd64, and macOS arm64. Verify the runner architecture at runtime so a runner label change cannot silently drop coverage. Build the CLI before modifying `PATH`. Run each smoke test in a temporary directory outside the checkout with an isolated `HOME` and an explicit `XDG_CONFIG_HOME` on Linux. Set `GOENV=off` and `GOWORK=off` to keep ambient Go configuration and workspaces out of the assertions.

Install the two fixed official distributions from the current smoke test and switch between them with `go-dist use`. Verify that `list` shows both versions and marks the expected default. Prepend the managed binary directory, then verify that `go` and the versioned command resolve there. With `GOTOOLCHAIN=path`, check the default with `go version` outside a module and check the newer managed version inside a temporary module with a `toolchain` directive. Scope this setting to the smoke assertions. Native execution verifies the downloaded binaries and command links on each documented platform.

### Keep security checks independently visible

Run a pinned version of `govulncheck` in a Linux job using the maintained toolchain. Give Go CodeQL its own workflow for pull requests, pushes to the default branch, and scheduled analysis. Scope scan upload permissions to the job that needs them. Pin each GitHub Action to a full commit SHA and configure weekly Dependabot updates for Actions and Go modules. Keep normal CI permissions read-only and verify that pull request checks can run without repository secrets.

## Risks and trade-offs

- Native smoke jobs depend on official Go release downloads and hosted runner availability. Keep their results separate from the local checks and verify the runner labels and architecture during implementation.
- Linux race tests cover shared code on one platform. Native smoke tests exercise platform-specific install and command selection behavior across the documented matrix.
- CodeQL upload behavior depends on repository settings and pull request permissions. Verify that analysis results reach GitHub on the intended events before relying on the check.

## Rollout

Create a feature branch before implementation and open a pull request targeting `master`. Verify the new jobs on the pull request before merge, then verify the push-triggered CI run on `master` after merge. If any current job is required by a branch rule, coordinate the transition after the replacement jobs have reported. Keep workflow changes reversible through a normal revert.
