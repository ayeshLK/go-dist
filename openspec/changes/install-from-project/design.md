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
| `go 1.30.1`, `toolchain go1.22.0` | `go1.30.1` (the toolchain line is older, so the `go` line applies) |
| `go 1.30.1`, `toolchain go1.29.0` | `go1.30.1` (the toolchain line is newer than the default but older than the `go` line) |
| `go 1.29.0`, `toolchain go1.30.1` | `go1.30.1` |
| `go 1.28`, `toolchain default` | none; Go runs the default, and builds then fail because the `go` line is newer |
| `toolchain local` | an error, `invalid toolchain "local" in go.mod`; the scanner reports the same error |

The rule: if the line is `toolchain default`, switching is off. Otherwise the effective requirement is the **newer of** the `toolchain` line and `go<version>` for the `go` line, and it is needed only if it is newer than the base (below); if not, nothing is needed. Taking the `toolchain` line alone would install a toolchain Go then ignores in favor of the newer `go` line. A `go.work` file, when one applies, replaces `go.mod` entirely. Discovery searches the working directory and its parents for `go.work` first, then `go.mod`, honoring `GOWORK` (`off` skips workspaces, a path names the file). Under a `go.work` file the module's own `go` and `toolchain` lines are not consulted, so a module that needs a newer Go than the workspace file names does not cause a switch; this matches Go (`go version` in such a module does not switch) and is noted in the README.

### What the requirement is compared against

Native Go compares with the toolchain it started from. For `go-dist` that is, in order: the version named in `GOTOOLCHAIN` when it has the form `<name>+auto` or `<name>+path` (Go then starts from that toolchain, so with `GOTOOLCHAIN=go1.22.0+path` and `go 1.28` Go still asks for `go1.28.0`); otherwise the `go-dist` default (`active`); otherwise, when no default is set, the `go` found on `PATH`, queried with `GOTOOLCHAIN=local` so asking cannot trigger a switch; otherwise nothing, in which case the required toolchain is always installed. The output names what it compared against, such as `Go 1.25.0 (go-dist default)` or `Go 1.27.4 (found on PATH)`.

### Compare versions with Go's own ordering

`1.28rc1` must compare as newer than `1.27.4`, and Go orders `1.21` < `1.21rc1` < `1.21.0`. A small comparison treats each version as major, minor, a stage (language version, beta, release candidate, release) and a number, so the numeric resolver from `install latest` stays unchanged and prerelease names parse only here.

### Parse the two directives directly

`go-dist` has no dependencies and a user may have no working `go` yet, so the `go` and `toolchain` lines are read by a minimal line scanner that handles comments and quoted values, rather than shelling out to `go mod edit -json` or adding `golang.org/x/mod`. The behavior table above is the test oracle, so divergence from Go shows up as a failing case.

### Provision without activation

Installation is split into fetch-verify-extract and activation. Project mode runs the first and then creates only `go<version>`. If the version is already installed, nothing is downloaded and the link is recreated if missing, which fixes the case in issue #13 where a version has no versioned command. The linking reuses the atomic symlink replacement `use` already has.

### Report what and why, and warn about what defeats it

Messages name the file and line that caused the requirement (for example `go.mod toolchain line go1.26.2`) and the default that was compared. The `GOTOOLCHAIN` environment variable decides whether Go can switch at all, and its forms are not equivalent (observed with `go 1.28` and a default of 1.27.4):

| `GOTOOLCHAIN` | Go's behavior | `go-dist install` |
|---|---|---|
| unset, `auto`, `path`, `local+auto`, `local+path` | switches to `go1.28.0` from `PATH` (or downloads, for the `auto` forms) | no warning |
| `<name>+auto`, `<name>+path` | starts from `<name>`, then switches as needed | no warning; compares against `<name>` |
| `local` | never switches | installs, warns on stderr |
| a bare `<name>` such as `go1.29.1` | always uses that one toolchain | installs, warns on stderr |

Only the environment variable is read; a value stored with `go env -w` is not, because reading it needs a working `go`.

Go can only find the installed `go<version>` command if `go-dist`'s `bin` directory is on `PATH`, so project mode prints the existing PATH guidance whenever it is not. With no `go-dist` default but a system Go on `PATH`, nothing else is needed: that Go finds the managed command and switches to it. Only when no `go` exists at all does the command tell the user to run `go-dist use <version>` to get a `go` command.

### The toolchain default case is an error

`toolchain default` plus a newer `go` line is a project Go itself cannot build under the default. Installing the named toolchain would not help because Go will not switch to it, so the command exits with an error that explains this and points to `go-dist install <version>` for a machine-wide change.

## Risks / Trade-offs

- Reimplementing selection can drift from Go. → The table is derived from observed Go 1.27.4 behavior, drives the unit tests, and a smoke step has native Go itself select the provisioned toolchain.
- A `go` line below 1.21 (such as `go 1.20`) names a `go1.20.0` that was never released. → Any default at 1.20 or newer already satisfies it without the name being resolved, so this only surfaces when there is nothing to compare against; it is then reported as an unavailable version.
- Other readers of `go.mod` (workspace `use` directives, `-modfile`) are not interpreted. → Only the workspace's own `go` and `toolchain` lines and the module's lines matter for startup selection.
- The default compared against may not be the `go` that starts. → The output names the default used.
