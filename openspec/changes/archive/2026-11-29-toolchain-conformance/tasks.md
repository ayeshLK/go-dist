## 0. Branch

- [x] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Conformance test

- [x] 1.1 Add a Go test that resolves the absolute path of `go` once, reads `GOTOOLCHAIN=local go env GOVERSION` through it, and generates fixtures relative to that version (a `go` line one minor above with and without a patch, a toolchain line above and below, both lines with each newer, `toolchain default` with a newer `go` line, a project that needs nothing, a `go.work` overriding a `go.mod`, `GOWORK=off`, `GOWORK=<path>`, the real `go` run from a subdirectory of a module and from a nested module under a `go.work`, and `GOTOOLCHAIN=local`). Run the same binary over each with a hermetic child environment (`GOTOOLCHAIN=path`, `GOPROXY=off`, `GOFLAGS=`, `GOENV=off`, a temporary `HOME`, `GOWORK` set per fixture, and a `PATH` with no `go<version>`), extract the toolchain from `go: cannot find "go<version>" in PATH` (or "no switch"), require the extracted name, without its `go` prefix, to match the shared version grammar, and compare it with go-dist's selection computed through the functions the CLI uses with the same `GOVERSION` as its base. Skip with a message when no `go` of 1.21 or later is available, when `GODIST_SKIP_CONFORMANCE=1` is set, or when `GOVERSION` does not parse; fail instead of skipping when `CI` is set and the cause is a missing `go` or an unparseable version. Mutation-check it by breaking the `go 1.N` to `go1.N.0` mapping, the toolchain-versus-go-line comparison, the `go.work` precedence, and the upward search in `project.go`, and confirming the test fails for each. Verify `go test ./...` and `make check` pass.
- [x] 1.2 Make CI run it only where it is expected to conform: confirm it runs in `check` and `race` (the jobs that run `go test` on `GO_VERSION`), set `GODIST_SKIP_CONFORMANCE=1` in the `min-go` job with a comment saying why, and verify the job log shows the skip reason; verify `actionlint` passes.

## 2. Integration verification

- [x] 2.1 Push the feature branch and open a pull request targeting `master` with a `test:` title. Verify all CI jobs pass and record the PR URL in the handoff. PR: https://github.com/ayeshLK/go-dist/pull/72
