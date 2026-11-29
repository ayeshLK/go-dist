## 0. Branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Conformance test

- [ ] 1.1 Add a Go test that generates fixtures relative to `go env GOVERSION` (a `go` line one minor above with and without a patch, a toolchain line above and below, both lines with each newer, `toolchain default` with a newer `go` line, a project that needs nothing, a `go.work` overriding a `go.mod`, and `GOWORK=off`), runs the real `go version` over each with `GOTOOLCHAIN=path` and no `go<version>` on `PATH`, extracts the toolchain from `go: cannot find "go<version>" in PATH` (or "no switch"), and compares it with go-dist's selection computed through the same functions the CLI uses. The test skips with a message when no `go` of 1.21 or later is available, and fails instead of skipping when `CI` is set. Mutation-check it by breaking the `go 1.N` to `go1.N.0` mapping, the toolchain-versus-go-line comparison, and the `go.work` precedence in `project.go` and confirming the test fails for each. Verify `go test ./...` and `make check` pass.
- [ ] 1.2 Confirm the test runs in every CI job that sets up Go and fails there if `go` is unavailable (adjust `ci.yml` only if a job does not expose the real `go`); verify `actionlint` passes.

## 2. Integration verification

- [ ] 2.1 Push the feature branch and open a pull request targeting `master` with a `test:` title. Verify all CI jobs pass and record the PR URL in the handoff.
