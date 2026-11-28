# Proposal

## Why

`go-dist` can install any number of Go toolchains, each around 200 MB, but has no way to remove one. Users must find and delete directories under the config directory by hand, and deleting the default that way leaves `bin/go` and the `active` link dangling, which breaks `go` in their shell. A supported `uninstall` closes the lifecycle and keeps the machine usable while doing it.

## What Changes

- Add `go-dist uninstall <version>`, which removes an installed Go distribution and its `go<version>` command. It takes exactly one version and asks for no confirmation, since the user names the version and it can be installed again.
- If the removed version is the machine-wide default, the newest **stable** remaining version becomes the default, activated exactly as `go-dist use` does. A prerelease becomes the default only when no stable version remains. If no version remains, the default is cleared and the machine is back to the state before `go-dist` installed any Go (a `go` on the user's `PATH`, if any, is used again).
- The output states what happened: what was removed, and the new default or that none is set.
- Removal is safe to interrupt: the version is renamed to a hidden name before its files are deleted, so a half-deleted toolchain is never listed as installed.
- Uninstalling a version that is not installed warns on stderr and succeeds, like re-running `install`. An incomplete installation (a directory with no toolchain in it) can also be removed, and the output says so. A name `list` shows can always be removed, even if it is not a Go version.
- Out of scope: removing several versions in one command, bulk pruning (`--all`, `--older-than`), a confirmation prompt, and reporting disk space freed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `distribution-management`: Adds a requirement for uninstalling a distribution, including how the default is handled.

## Impact

- `store.go` and `main.go` (the new command), a small default-fallback helper, unit tests, README, help text, and the smoke script.
- After removal, `go-dist list` shows the version under Available again.
- Existing commands are unchanged.
