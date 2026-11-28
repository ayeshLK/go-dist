# Tasks

## 0. Implementation branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Resolving a project's requirement

- [ ] 1.1 Add Go's version ordering (`1.21` < `1.21rc1` < `1.21.0`, prereleases included) and a scanner for the `go` and `toolchain` directives of `go.mod` and `go.work` that handles comments, quoted values, and `toolchain default`. Add table tests for ordering and parsing. Verify `go test ./...` passes.
- [ ] 1.2 Add project discovery (nearest `go.work`, else nearest `go.mod`, honoring `GOWORK=off` and a `GOWORK` path) and the selection rule that yields one of: a toolchain to install, satisfied by the default, switching disabled, or not in a project. Add tests that reproduce the observed-behavior table in the design, the workspace precedence cases, and discovery from a subdirectory. Verify `go test ./...` passes.

## 2. Provisioning without activation

- [ ] 2.1 Split installation into fetch-verify-extract and activation, and add a provisioning path that creates only `go<version>`, recreating it for an already-installed version without downloading. Add tests with the fake release server that the default and `bin/go` stay unchanged, the versioned command resolves, a missing command is recreated, an installed version is not re-downloaded, and an unavailable version changes nothing. Verify `go test ./...` passes and the existing install tests still pass.
- [ ] 2.2 Handle `install` with no version in `main.go`: report the requirement and its source, the default compared, and the result; exit non-zero for `toolchain default` with a newer `go` line, for no project, and for an unavailable version; warn on stderr when `GOTOOLCHAIN` is `local` or names one toolchain; advise `go-dist use` when no default is set. Add command-level tests for each spec scenario. Verify `go test ./...` and `make check` pass.

## 3. Documentation and smoke coverage

- [ ] 3.1 Rewrite the README around the native model (declare with `go get go@… toolchain@…`, Go resolves, `go-dist` provisions), document that the `toolchain` line is a minimum and what each `GOTOOLCHAIN` value does, and document project mode; update the help text. Verify the documented output against the smoke run.
- [ ] 3.2 Extend `scripts/smoke.sh` so the project toolchain is provisioned by running `go-dist install` inside a project, asserting the default is unchanged, the managed `go<version>` exists, and native Go with `GOTOOLCHAIN=path` selects it inside the project and the default outside it, while keeping the existing activate-on-install, re-install, and negative assertions. Verify the script passes locally and in the CI smoke matrix.

## 4. Integration verification

- [ ] 4.1 Push the feature branch and open a pull request targeting `master` with a `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
