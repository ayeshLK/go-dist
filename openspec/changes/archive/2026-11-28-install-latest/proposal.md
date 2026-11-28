# Proposal

## Why

Installing Go with `go-dist` requires an exact version, so a user with no Go has to look up the current number on go.dev before the first command. `go-dist install latest` removes that lookup and gives new users a one-line path to a working, current Go. It should land before the first release (`v0.1.0`) so the first release ships the complete install experience.

## What Changes

- `go-dist install latest` resolves to the newest **stable** Go release that has an archive for the current platform, then installs it exactly as `go-dist install <version>` does, including becoming the machine-wide default.
- Release candidates and betas are never chosen. The newest version is found by comparing `major.minor.patch` numerically, not by trusting the order of go.dev's release list.
- The command prints `Resolved latest to Go <version>` before it downloads, so the user sees what is being installed. If that version is already installed, the existing already-installed warning names the resolved version and changes nothing.
- If the release list cannot be fetched or has no stable release for the platform, the command fails with an error and leaves the default unchanged.
- `latest` is recognized only by `install`. `go-dist use latest` is not supported, and minor aliases such as `install 1.26` and a remote listing are out of scope.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `distribution-management`: Adds a requirement for installing the latest stable release.

## Impact

- `store.go` (the release list gains its `stable` flag, version resolution, and a single fetch per run), `main.go` (the `latest` keyword and announcement), unit tests, README, help text, and the smoke script.
- No change to installing an exact version or to `use`.
