# Tasks

## 0. Implementation branch

- [x] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Resolving a project's requirement

- [x] 1.1 Add Go's version ordering (`1.21` < `1.21rc1` < `1.21.0`, prereleases included) and a scanner for the `go` and `toolchain` directives of `go.mod` and `go.work` that handles comments, quoted values, and `toolchain default`. Add table tests for ordering and parsing. Verify `go test ./...` passes.
- [x] 1.2 Add project discovery (nearest `go.work`, else nearest `go.mod`, honoring `GOWORK=off` and a `GOWORK` path) and the selection rule (the newer of the `toolchain` line and the `go` line, needed only if newer than the base) that yields one of: a toolchain to install, satisfied, switching disabled, or not in a project. Make the scanner reject `toolchain local` as Go does. Add tests that reproduce the observed-behavior table in the design, including `go 1.30.1` with `toolchain go1.29.0` yielding `go1.30.1`, the workspace precedence cases, and discovery from a subdirectory. Verify `go test ./...` passes.
- [x] 1.3 Add `GOTOOLCHAIN` interpretation (warn for `local` and bare names; quiet for unset, `auto`, `path`, `local+auto`, `local+path`; use `<name>` as the comparison base for `<name>+auto` and `<name>+path`) and the base lookup order: that name, the `go-dist` default, the `go` on `PATH` queried with `GOTOOLCHAIN=local`, otherwise none. Add table tests for each form and each base, using a stub `go` on `PATH`. Verify `go test ./...` passes.

## 2. Provisioning without activation

- [x] 2.1 Split installation into fetch-verify-extract and activation without changing behavior. Verify the existing install, `install latest`, and activation tests still pass unchanged.
- [x] 2.2 Add a provisioning path that fetches a version and creates only `go<version>`, and recreates the command for an already-installed version without downloading. Add tests with the fake release server that the default and `bin/go` stay unchanged, the versioned command resolves, a missing command is recreated, an installed version is not re-downloaded, and an unavailable version changes nothing. Verify `go test ./...` passes.
- [x] 2.3 Handle `install` with no version in `main.go`: report the requirement and its source and what it was compared against, and the result; print the PATH guidance when `bin` is not on `PATH`; exit non-zero for `toolchain default` with a newer `go` line, an invalid toolchain line, no project, and an unavailable version; warn on stderr per the `GOTOOLCHAIN` rules; advise `go-dist use` only when no `go` is available at all. Add command-level tests for each spec scenario. Verify `go test ./...` and `make check` pass.

## 3. Documentation and smoke coverage

- [x] 3.1 Rewrite the README around the native model (declare with `go get go@… toolchain@…`, Go resolves, `go-dist` provisions), document that the `toolchain` line is a minimum and what each `GOTOOLCHAIN` value does, and document project mode; update the help text. Verify the documented output against the smoke run.
- [x] 3.2 Extend `scripts/smoke.sh` so the project toolchain is provisioned by running `go-dist install` inside a project, asserting the default is unchanged, the managed `go<version>` exists, and native Go with `GOTOOLCHAIN=path` selects it inside the project and the default outside it, while keeping the existing activate-on-install, re-install, and negative assertions. Verify the script passes locally and in the CI smoke matrix.

## 4. Integration verification

- [x] 4.1 Push the feature branch and open a pull request targeting `master` with a `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
