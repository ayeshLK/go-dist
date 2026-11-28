# Proposal

## Why

`go-dist` has no release or distribution process: no tags, no published binaries, no way for a user to install it without building from source, and no way to tell which version they run. `komposyn-lg` already uses a secure, proven model (reviewed release PR, keyless-signed artifacts, native verification, a gated publish, and an installer that verifies before replacing). Adopting it gives `go-dist` the same supply-chain guarantees from its first release.

## What Changes

- Add a `go-dist version` command that prints the CLI's own version (`go-dist <version>`), with `0.0.0-dev` for unreleased builds. It does not report the active Go version and has no side effects.
- Build release archives for Linux and macOS on amd64 and arm64 with an injected version, plus a `SHA256SUMS` manifest. Sign every archive and the manifest with keyless Cosign from the release workflow only.
- Add a two-step release flow: a manually triggered Release Please workflow that opens a reviewed release PR (version bump and changelog), and a manually triggered publish workflow that validates the merged and approved release PR, runs the same checks as PR CI, builds, signs, verifies natively on all four targets, and publishes through a protected `release` environment as a draft first, then re-verifies the published assets in a separate step that can be re-run on its own.
- Add `scripts/install.sh` and `scripts/uninstall.sh`. The installer resolves the latest stable release, verifies the checksum and the Cosign certificate identity before replacing the executable, and leaves managed Go distributions and configuration untouched.
- Add `LICENSE` (maintainer's choice), `SECURITY.md`, and README install and verification instructions.
- Out of scope: Windows, Homebrew or other package managers, SBOM or provenance attestations, third-party license bundling (no dependencies), and historical-upgrade verification (no prior releases).

## Capabilities

### New Capabilities

- `cli-release-distribution`: How `go-dist` releases are produced, signed, published, installed, and removed, including the trust rules users and the installer rely on.

### Modified Capabilities

- `distribution-management`: Adds a requirement that the CLI reports its own version.

## Impact

- New workflows (`release-please.yml`, `release.yml`), Release Please config and manifest, build, installer, and verification scripts, `Makefile` target, `LICENSE`, `SECURITY.md`, `CHANGELOG.md` (generated), and README changes.
- `main.go` gains the `version` command and a build-time version variable.
- Repository settings the maintainer must provide: a `release` environment with a required reviewer, and a required `RELEASE_PLEASE_TOKEN` (the default workflow token cannot create release PRs here and its PRs do not start CI).
- Builds on the CI baseline; existing CI jobs are unchanged.
