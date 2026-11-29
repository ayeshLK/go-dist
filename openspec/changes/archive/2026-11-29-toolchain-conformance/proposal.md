## Why

Review finding 5 of issue #64: `project.go` reimplements Go's startup toolchain selection (the `go` and `toolchain` lines, `toolchain default`, `go.work` replacing `go.mod`, `GOWORK=off`, and how a `go 1.N` line with no patch maps to `go1.N.0`). Go owns those rules and has already changed them once (1.21 to 1.21.0 naming). Only unit tests we wrote ourselves check our reading of them, so a change in Go would leave go-dist installing the wrong toolchain while every test stays green. The check can be made against the real thing: with `GOTOOLCHAIN=path` the real `go` fails with `go: cannot find "go1.28.0" in PATH`, and that message names exactly the toolchain Go selected.

## What Changes

- Add a conformance test that writes fixture `go.mod` and `go.work` files, runs the real `go` over each with `GOTOOLCHAIN=path`, and compares the toolchain it asks for (or the absence of a switch) with what go-dist's selection logic returns for the same fixture. Fixtures are built relative to the running Go's version so they always require something newer.
- Run it in the CI jobs that track the current Go (`check` and `race`, both on `GO_VERSION`; the release-scripts and smoke jobs do not run `go test`), and fail the build on any disagreement. The `min-go` job, which verifies the build on the oldest supported Go, skips it. Locally it runs with `go test` whenever a `go` of 1.21 or later is on `PATH`.
- No change to go-dist's behavior; a disagreement the test finds is fixed as its own change.

## Capabilities

### New Capabilities

### Modified Capabilities

## Impact

- A new test file and fixtures; `.github/workflows/ci.yml` only if a job needs a step to expose the real `go`.
- No runtime behavior, no spec change (`skip_specs`): the specified behavior is "go-dist selects what Go selects", and this change adds the check that keeps it true.
