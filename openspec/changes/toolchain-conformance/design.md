## Context

See proposal.md. `selectToolchain` in `project.go` takes the directives of a `go.mod` or `go.work` and a base toolchain and returns what Go would switch to. Its unit tests encode our reading of Go's documentation. The real `go` command, started with `GOTOOLCHAIN=path`, performs the same selection and, when the toolchain it picks is not on `PATH`, stops with `go: cannot find "go<version>" in PATH`. When no switch is needed it just runs.

## Goals / Non-Goals

**Goals:**
- Detect a divergence between go-dist's selection and Go's, on the Go versions CI uses, without downloading any toolchain.

**Non-Goals:**
- Testing every Go release; the check runs against the Go the job has, which `GO_VERSION` in CI pins and Dependabot moves forward.
- Testing builds: only the startup selection is compared. `toolchain default` with a newer `go` line makes builds fail while `go version` still runs; both go-dist and Go count that as "no switch".

## Decisions

### Compare outcomes, not text

For each fixture the harness runs `go version` in the fixture directory with `GOTOOLCHAIN=path`, a `PATH` without any `go<version>` command, and the real `go` reachable by its absolute path. It classifies the result as "switch to X" (the error names X) or "no switch". go-dist's side calls the same function the CLI uses (`findProjectFile`, `scanDirectives`, `selectToolchain` with the running Go as the base) and classifies `outcomeInstall` with version X as "switch to X" and the other outcomes as "no switch". The test fails with both answers and the fixture when they differ. Comparing outcomes means error wording changes in Go only matter if they stop the name from being extractable, which fails the test loudly.

### Fixtures are relative to the running Go

The running Go is read with `go env GOVERSION`. Fixtures are generated from it: a `go` line one minor above (with and without a patch), a toolchain line above and below, both lines with each one newer, `toolchain default` with a newer `go` line, an older project that needs nothing, a `go.work` that replaces a `go.mod` with a different requirement, and `GOWORK=off`. Generating them keeps the test valid when CI's Go moves.

### Where it runs

As an ordinary Go test that skips with a clear message when no `go` of 1.21 or later is found, and fails (does not skip) in CI, detected with the `CI` variable, so a missing `go` there cannot silently turn it into a no-op.

## Risks / Trade-offs

- [Go changes the wording of the error] → The test fails and says the message could not be parsed; the fix is in the test's one extraction function.
- [A new Go release changes a rule go-dist mirrors] → That is the point: CI goes red when Dependabot bumps `GO_VERSION`, before users see the divergence.
- [Running real `go` in a temporary directory is slow] → About a dozen invocations, each far under a second.

## Migration Plan

None.
