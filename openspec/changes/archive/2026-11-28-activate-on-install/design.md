# Design

## Context

`store.install` downloads, verifies, extracts, and renames the toolchain into `versions/<ver>`; `store.use` points `active`, `bin/go`, and `bin/go<ver>` at it. `main.go` prints the user-facing messages and returns an error for an already-installed version. See [the proposal](proposal.md) for the motivation and the delta spec for required behavior.

## Goals / Non-Goals

**Goals:** a fresh install leaves the machine ready to use with no second command; re-running `install` is harmless; every outcome is reported clearly.

**Non-Goals:** an opt-out flag, changes to `use`, or any new way to select a project toolchain.

## Decisions

### Install calls the same activation as `use`

After a successful extraction, `install` calls `store.use(version)` so there is one definition of "make this the default". It reads `store.active()` first and names the previous version only when that directory still exists under `versions/`, so a dangling `active` link is ignored rather than reported: `Using Go X as the machine-wide default` with ` (was Y)` when a different, installed default existed. Progress and results go to stdout, the already-installed warning to stderr. Because activation reuses `use`, a fresh install also creates `go<ver>` (issue #13). The existing PATH guidance is printed afterward.

### Already installed is a typed, non-fatal outcome

`store.install` returns a sentinel error (`errAlreadyInstalled`) instead of a formatted string, and `main.go` handles it with a warning on stderr and a nil result. Keeping the sentinel in the store keeps the unit tests able to assert the condition, and keeps the exit-code policy in one place. The default is not touched on this path. Exit 0 keeps provisioning scripts idempotent; the alternative, a non-zero exit, would break `set -e` pipelines for a case that changed nothing. The contract is deliberately explicit rather than "install always activates": a fresh install means the version is the default, but exit 0 from a re-run does not, and the spec and README say so. Re-activating on re-install was considered, since it would make the end state always "X is the default"; it was rejected because re-running `install` should never change state, and `use` is the single explicit switch.

### Activation failure after a good download is reported, not rolled back

The extracted version is valid and verified, so it stays installed. `store.use` updates `active`, `bin/go`, and `bin/go<ver>` as separate steps, so a failure midway can leave the default partly changed; the message therefore must not claim it is unchanged. The error is `Go X was installed but setting it as the default failed, and the default may be partly changed: <cause>; run 'go-dist use X' to retry`. Each link is replaced atomically and idempotently, so re-running `use X` fully repairs any mixed state. Making `use` all-or-nothing is tracked in issue #14 and is not required here. Rolling back would throw away a verified download for a local link failure.

### No opt-out flag

`go-dist use <previous>` restores the old default, and the output names the previous default, so the switch is visible and reversible. A flag would add CLI surface for a case the user can already handle.

## Risks / Trade-offs

- Installing a version only to pre-fetch a `go.mod` toolchain silently moves the machine-wide default. → The message names the previous default, and `use` restores it.
- Scripts that relied on `install` failing for an installed version now succeed. → The CLI is unreleased; the warning on stderr still reports it.
- The smoke script installs two versions and then selects explicitly. → It keeps working, and gains an assertion that install itself sets the default.
