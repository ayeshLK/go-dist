## Context

See proposal.md. `selectToolchain` in `project.go` takes the directives of a `go.mod` or `go.work` and a base toolchain and returns what Go would switch to. Its unit tests encode our reading of Go's documentation. The real `go` command, started with `GOTOOLCHAIN=path`, performs the same selection and, when the toolchain it picks is not on `PATH`, stops with `go: cannot find "go<version>" in PATH`. When no switch is needed it just runs.

## Goals / Non-Goals

**Goals:**
- Detect a divergence between go-dist's selection and Go's, on the Go versions CI uses, without downloading any toolchain.

**Non-Goals:**
- Testing every Go release, or testing the oldest supported Go: the check runs against the Go the job has, and only the jobs on `GO_VERSION` (which Dependabot moves forward) are expected to conform. go-dist has one implementation of the rules, so jobs on a Go whose rules differ would fail permanently whichever way it is written.
- The `<name>+auto` and `<name>+path` base rule and a pinned `GOTOOLCHAIN=go1.X`: observing them needs a stand-in toolchain executable on `PATH` that the real `go` starts and that must itself behave like a toolchain, which is fragile. They stay covered by the unit tests and are out of scope here until a stand-in proves reliable.
- Testing builds: only the startup selection is compared. `toolchain default` with a newer `go` line makes builds fail while `go version` still runs; both go-dist and Go count that as "no switch".

## Decisions

### Which jobs run it, and the hermetic harness

- **Jobs.** `check` and `race`, the jobs that run `go test` on `GO_VERSION`, run it (the release-scripts and smoke jobs run no Go tests). The `min-go` job sets `GODIST_SKIP_CONFORMANCE=1` and the test skips with that reason, because it verifies the build and the unit tests on the oldest supported Go, not the current selection rules. Any other skip is explicit: no `go` of 1.21 or later, or an unparseable version (below).
- **One binary.** The test resolves the absolute path of `go` once, runs `GOTOOLCHAIN=local go env GOVERSION` through it (so the ambient setting cannot make it switch or download), and uses the same path for every fixture run. go-dist's side takes that same `GOVERSION` as its base; it never goes through `PATH` or `goVersionOnPath`, so both sides always describe the same Go.
- **Hermetic child environment.** Each fixture runs in a fresh temporary directory with `GOTOOLCHAIN=path`, `GOPROXY=off`, `GOFLAGS=` and `GOENV=off`, a temporary `HOME`, `GOWORK` set explicitly (empty, `off`, or a path, per fixture), and a `PATH` that holds no `go<version>` command. `path` mode never downloads; the rest means a future Go change cannot reach the network or a developer's configuration.
- **Unparseable versions.** If `GOVERSION` does not match the version grammar (a `devel go1.27-<hash> ...` build, an experiment suffix, an internal string), the test skips with the string in the message, and fails instead of skipping when `CI` is set, like a missing `go`, so it cannot silently become a no-op.

### Compare outcomes, not text

For each fixture the harness runs `go version` in the fixture directory with `GOTOOLCHAIN=path`, a `PATH` without any `go<version>` command, and the real `go` reachable by its absolute path. It classifies the result as "switch to X" (the error names X) or "no switch". go-dist's side calls the same function the CLI uses (`findProjectFile`, `scanDirectives`, `selectToolchain` with the running Go as the base) and classifies `outcomeInstall` with version X as "switch to X" and the other outcomes as "no switch". The test fails with both answers and the fixture when they differ. Comparing outcomes means error wording changes in Go only matter if they stop the name from being extractable, which fails the test loudly. The extracted name has its `go` prefix removed and must match the shared version grammar (`parseVersion`'s pattern); a quoted string that is not a version fails the test with the message, instead of comparing as "different".

### Fixtures are relative to the running Go

The running Go is read with `GOTOOLCHAIN=local go env GOVERSION` through the one resolved binary. Fixtures are generated from it: a `go` line one minor above (with and without a patch), a toolchain line above and below, both lines with each one newer, `toolchain default` with a newer `go` line, an older project that needs nothing, a `go.work` that replaces a `go.mod` with a different requirement, `GOWORK=off`, `GOWORK=<path>`, the real `go` run from a subdirectory of a module and from a nested module under a `go.work` (the upward search in `findProjectFile`), and `GOTOOLCHAIN=local` (no switch). Generating them keeps the test valid when CI's Go moves.

### Where it runs

As an ordinary Go test that skips with a clear message when no `go` of 1.21 or later is found or `GODIST_SKIP_CONFORMANCE=1` is set (only the `min-go` job sets it), and fails instead of skipping when `CI` is set and the cause is a missing `go` or an unparseable version, so it cannot silently turn into a no-op. `CI=true` is also set by some downstream builds without a network; the hermetic environment above makes that harmless.

## Risks / Trade-offs

- [Go changes the wording of the error] → The test fails and says the message could not be parsed; the fix is in the test's one extraction function.
- [A new Go release changes a rule go-dist mirrors] → That is the point: CI goes red when Dependabot bumps `GO_VERSION`, before users see the divergence.
- [Running real `go` in a temporary directory is slow] → About a dozen invocations, each far under a second.

## Migration Plan

None.
