# Proposal

## Why

Installing multiple Go versions and making one the version used by ordinary `go` commands currently requires manual setup. A dedicated CLI would make it easier to install Go distributions, see which versions are available, and choose a machine-wide default.

## What Changes

- Add a `go-dist` CLI for installing Go distributions, listing installed versions, and selecting the machine-wide default.
- Make the selected default available to ordinary `go` commands.
- Leave project-specific toolchain selection to Go's existing `go.mod`, `go.work`, and `GOTOOLCHAIN` behavior.

## Capabilities

### New Capabilities

- `distribution-management`: Install and list Go distributions and select the machine-wide default used by ordinary `go` commands.

### Modified Capabilities

None.

## Impact

- Adds a standalone CLI and local management of Go distributions.
- Affects how the active Go version is resolved for ordinary `go` commands.
- Must coexist with Go's native project-level toolchain selection.
