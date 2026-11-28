# Design

## Context

Go (1.21+) separates three concerns. **Declare**: the `go` line is the hard minimum, the `toolchain` line is the suggested toolchain, `toolchain default` disables switching, and `go get go@… toolchain@…` edits them. **Resolve**: at startup Go compares its own version with the project's lines and runs a newer toolchain it finds as `go<version>` on `PATH` (or, with `GOTOOLCHAIN=auto`, downloads it into the module cache). **Provision**: finding or downloading that toolchain. `go-dist` already provides `go<version>` commands for versions it installed, but only for versions the user names, and `install` activates what it installs. See [the proposal](proposal.md) for the motivation and the delta spec for required behavior.

The resolution rules below were checked against Go 1.27.4 with `GOTOOLCHAIN=path` in temporary modules, reading the `cannot find "<name>" in PATH` result as the toolchain Go asked for.

## Goals / Non-Goals

**Goals:** per-project toolchain availability that matches what native Go would select; the machine-wide default is never touched; one place that states Go's rules, tested against the observed behavior.

**Non-Goals:** editing `go.mod` or `go.work`, a command that pins a project to an exact version, session or shell integration, version files other than `go.mod` and `go.work`, and managing `GOTOOLCHAIN`.

## Decisions

### Project mode is the no-argument form of `install`

`install` with no version today fails with a usage error, so the form is free and reads naturally ("install what this project needs"). With a version argument, and `install latest`, behavior is unchanged and still activates. In project mode `go-dist` never writes `active` or `bin/go`; it writes only `bin/go<version>`.

### Mirror Go's startup selection exactly

Observed behavior, with a default of Go 1.27.4:

| go.mod / go.work | Toolchain Go asks for |
|---|---|
| `go 1.28` | `go1.28.0` (a missing patch becomes `.0`) |
| `go 1.28.2` | `go1.28.2` |
| `go 1.28rc1` | `go1.28rc1` |
| `go 1.21`, `toolchain go1.28.2` | `go1.28.2` (the toolchain line is used literally) |
| `go 1.21`, `toolchain go1.22.0` | none (older than the default; ignored) |
| `go 1.30.1`, `toolchain go1.22.0` | `go1.30.1` (the toolchain line is not newer, so the `go` line applies) |
| `go 1.28`, `toolchain default` | none; Go runs the default, and builds then fail because the `go` line is newer |

The rule: use the file's `toolchain <name>` line if it is newer than the default; if the line is `toolchain default`, switching is off; otherwise use `go<version>` for the `go` line if that is newer than the default; otherwise nothing is needed. A `go.work` file, when one applies, replaces `go.mod` entirely. Discovery searches the working directory and its parents for `go.work` first, then `go.mod`, honoring `GOWORK` (`off` skips workspaces, a path names the file). The "default" is the `go-dist` default (`active`), the one the managed `go` runs; native Go compares with whichever `go` started, which can differ if another Go comes first on `PATH`, so the output names the default it compared against.

### Compare versions with Go's own ordering

`1.28rc1` must compare as newer than `1.27.4`, and Go orders `1.21` < `1.21rc1` < `1.21.0`. A small comparison treats each version as major, minor, a stage (language version, beta, release candidate, release) and a number, so the numeric resolver from `install latest` stays unchanged and prerelease names parse only here.

### Parse the two directives directly

`go-dist` has no dependencies and a user may have no working `go` yet, so the `go` and `toolchain` lines are read by a minimal line scanner that handles comments and quoted values, rather than shelling out to `go mod edit -json` or adding `golang.org/x/mod`. The behavior table above is the test oracle, so divergence from Go shows up as a failing case.

### Provision without activation

Installation is split into fetch-verify-extract and activation. Project mode runs the first and then creates only `go<version>`. If the version is already installed, nothing is downloaded and the link is recreated if missing, which fixes the case in issue #13 where a version has no versioned command. The linking reuses the atomic symlink replacement `use` already has.

### Report what and why, and warn about what defeats it

Messages name the file and line that caused the requirement (for example `go.mod toolchain line go1.26.2`) and the default that was compared. If the `GOTOOLCHAIN` environment variable is `local` or names one toolchain, Go will not select the installed toolchain, so the command still installs it but warns on stderr. Only the environment variable is read; a value stored with `go env -w` is not, because reading it needs a working `go`. With no default set, the command installs the toolchain, leaves `go` unset, and tells the user to run `go-dist use <version>`.

### The toolchain default case is an error

`toolchain default` plus a newer `go` line is a project Go itself cannot build under the default. Installing the named toolchain would not help because Go will not switch to it, so the command exits with an error that explains this and points to `go-dist install <version>` for a machine-wide change.

## Risks / Trade-offs

- Reimplementing selection can drift from Go. → The table is derived from observed Go 1.27.4 behavior, drives the unit tests, and a smoke step has native Go itself select the provisioned toolchain.
- A `go` line below 1.21 (such as `go 1.20`) names a `go1.20.0` that was never released. → Reported as an unavailable version; such a project is satisfied by any newer default anyway.
- Other readers of `go.mod` (workspace `use` directives, `-modfile`) are not interpreted. → Only the workspace's own `go` and `toolchain` lines and the module's lines matter for startup selection.
- The default compared against may not be the `go` that starts. → The output names the default used.
