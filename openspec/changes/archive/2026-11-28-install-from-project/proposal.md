# Proposal

## Why

Go 1.21+ selects a project's toolchain natively from the `go` and `toolchain` lines in `go.mod` or `go.work`, looking for a `go<version>` command on `PATH` and otherwise downloading the toolchain into the module cache. With `go-dist` today, a project that needs a toolchain `go-dist` has not installed either triggers that silent, unmanaged download or fails with `cannot find "go1.x.y" in PATH`, and the only way to install it is to learn the exact version and run `go-dist install <version>`, which also moves the machine-wide default. Users want per-project versions the way native Go works, without changing their default.

## What Changes

- Add a project mode: `go-dist install` with no version argument, run inside a Go module or workspace, works out which toolchain Go's own startup selection would switch to, installs it if missing, and makes its `go<version>` command available. It never changes the machine-wide default, so Go's native selection then finds the managed toolchain instead of downloading one.
- Mirror Go's selection rules: a `go.work` file takes precedence over `go.mod` (and `GOWORK=off` ignores it); a `toolchain` line counts only when newer than the default; otherwise a newer `go` line names `go<version>` (`go 1.28` means `go1.28.0`); `toolchain default` disables switching.
- Report clearly: what the project requires and why, what was installed, that the default is unchanged, or that the default already satisfies the project. Warn when `GOTOOLCHAIN` disables switching.
- Re-running is safe: an already-installed toolchain is not downloaded again, and its `go<version>` command is recreated if missing.
- Rewrite the README around the native model: declare a version with `go get go@… toolchain@…`, Go resolves it, `go-dist` provisions it; the `toolchain` line is a minimum, and what each `GOTOOLCHAIN` value does.
- Out of scope: editing `go.mod` (use `go get`), a `use --project` command, session or shell integration, `.go-version`-style files, and managing `GOTOOLCHAIN`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `distribution-management`: Adds a requirement for installing the toolchain a project requires without changing the default.

## Impact

- `store.go` (installation split from activation, a link-only provisioning path), a new project-resolution file, `main.go` (the no-argument form), unit tests, README, help text, and the smoke script.
- `go-dist install <version>`, `install latest`, and `use` are unchanged. Bare `go-dist install` currently prints a usage error, so no working invocation changes meaning.
- Resolves issue #13 in full, including the already-installed case.
