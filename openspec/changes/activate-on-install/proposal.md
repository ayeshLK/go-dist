# Proposal

## Why

Installing a Go version with `go-dist install` leaves the machine without a default: `bin/go` does not exist until the user also runs `go-dist use`. A first-time user who has installed Go through `go-dist` sees "command not found" and has to discover a second step. Making a fresh install the default removes that step. This should land before the first release (`v0.1.0`) so no one has to adapt to a changed behavior later.

## What Changes

- A successful fresh `go-dist install <version>` also sets that version as the machine-wide default, as `go-dist use <version>` does. The output names the previous default when there was one, for example `Using Go 1.21.0 as the machine-wide default (was 1.26.2)`.
- Installing an already-installed version no longer fails. It prints a warning to stderr that the version is already installed and points to `go-dist use <version>`, leaves the default unchanged, and exits successfully, so `install` is safe to re-run in scripts.
- If the download succeeds but the version cannot be made the default, the command exits with an error that says the version is installed, that setting the default failed and may have partly applied, and that `go-dist use <version>` retries it. A failed install still leaves the default unchanged.
- The contract is stated plainly: a successful fresh `install` means the version is the default, while exit 0 from re-running `install` does **not** imply the version is the default.
- A fresh install also creates the version's `go<version>` command, so a `toolchain` directive resolves it right away. This resolves issue #13 for fresh installs.
- `go-dist use` is unchanged and remains the way to switch between versions that are already installed. There is no opt-out flag.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `distribution-management`: The "Install Go distributions" requirement now covers making a freshly installed version the default, the already-installed warning, and the partial-failure outcome.

## Impact

- `store.go` and `main.go` (install flow and messages), unit tests, README (including a prominent note that `install` moves the default), help text, and the smoke script and its CI jobs.
- Relates to issue #14 (atomic activation and staging cleanup); this change does not depend on it but the failure wording accounts for it.
- Behavior change in an unreleased CLI: re-installing an installed version changes from an error to a warning with exit 0. Users who ran `install` then `use` still get the same end state.
