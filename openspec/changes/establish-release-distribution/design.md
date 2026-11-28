# Design

## Context

`go-dist` is a single-package Go CLI (`main.go`, `store.go`) with no dependencies and no version information. CI (see the archived CI baseline) already builds on the four native targets and pins Go 1.26.11. The model is adapted from `komposyn-lg`'s release workflows and `scripts/install.sh`; see [the proposal](proposal.md) for scope and the delta specs for required behavior.

## Goals / Non-Goals

**Goals:** reproduce `komposyn-lg`'s trust chain (reviewed release PR, keyless signing, native verification, gated publish, verifying installer) with the smallest set of moving parts that fits a dependency-free four-target CLI.

**Non-Goals:** Windows, package managers, SBOM or provenance attestations, third-party license bundling, historical-upgrade checks, and a `--verbose` version output.

## Decisions

### `go-dist version` reports only the CLI version

A package variable `cliVersion` defaults to `0.0.0-dev` and is set by release builds with `-ldflags "-X main.cliVersion=<version>"`. The command is handled with `help`, before the store is created, so it never touches the config directory and works even on a broken store. The active Go version stays in `list`; adding it would couple the command to local state and make release assertions fragile.

### Two manual workflows, as in komposyn-lg

`release-please.yml` (workflow_dispatch) runs Release Please with `release-type: go`, `skip-github-release: true`, and a manifest, opening a release PR that bumps `.release-please-manifest.json` and `CHANGELOG.md`. `release.yml` (workflow_dispatch, with a readiness confirmation input and an optional recovery commit that must descend from the release PR commit and be reachable from `master`) does the rest. Manual triggers keep publishing a deliberate act. The first release uses `release-as` in the config because existing history is not conventional commits; it is removed after the first release.

### Release pipeline

```
prepare --> build-release --> verify-installers (4 native) --\
   |             |                                           +--> publish
   |             +--> verify-signed-artifacts ---------------/   (environment: release)
   +-- gates: one merged "autorelease: pending" PR, valid non-zero semver,
       CHANGELOG section, tag free or equal to the commit, mod verify, vet, test, race
```

- `prepare` runs read-only, records the tested commit, and every later job checks out that exact commit.
- `build-release` is the only job with `id-token: write`. It runs `make release` (calls `scripts/build-release.sh`): `CGO_ENABLED=0 go build -trimpath` for the four targets, archives containing the binary, `LICENSE`, and `README.md`, and `SHA256SUMS` starting with a `# version=` line. It signs each archive and the manifest with Cosign (pinned v2.4.3, keyless) and immediately verifies each against the exact identity `https://github.com/ayeshLK/go-dist/.github/workflows/release.yml@refs/heads/master` and issuer `https://token.actions.githubusercontent.com`.
- `verify-installers` runs on `ubuntu-24.04`, `ubuntu-24.04-arm`, `macos-15-intel`, and `macos-latest`. Each job verifies the signatures, then runs `install.sh` from the local release directory, checks `go-dist version`, runs an install-and-use check, upgrades over the existing binary, and runs `uninstall.sh`.
- `verify-signed-artifacts` rechecks all signatures and checksums once more from the uploaded artifact set.
- `publish` has `contents: write`, runs in the protected `release` environment (required reviewer, no self-review), creates a draft release, uploads an allowlisted asset set (`scripts/list-release-assets.sh` requires exactly four archives plus the manifest, signatures, and certificates), checks the draft's target and asset set, publishes, then re-downloads, compares bytes to the tested artifacts, re-verifies signatures, and removes the `autorelease: pending` label. A `concurrency` group prevents parallel publishes.

### Installer verifies before replacing

`scripts/install.sh` follows komposyn-lg's flow: resolve the platform (reject others before any download), resolve the latest tag from the GitHub API (non-draft, non-prerelease, `vX.Y.Z` only) unless `GODIST_VERSION` is set, download the archive, `SHA256SUMS`, and `.sig`/`.pem`, check the checksum, run `cosign verify-blob` with the pinned identity and issuer, extract, and install. Cosign is required; there is no unverified fallback. It adds one hardening: it copies the binary into the install directory under a temporary name and renames it, so the replacement is atomic on the same filesystem. Defaults: install directory `~/.local/bin`; `GODIST_INSTALL_DIR`, `GODIST_RELEASE_DIR` (local verified directory, used by CI), `GODIST_REPO`, and `GODIST_COSIGN_BIN` are overridable for testing. `uninstall.sh` removes only the executable. The collector stop/restart logic from komposyn-lg does not apply.

### Test the trust failures, not only the happy path

A script test (`scripts/test-installer-trust.sh`) runs the installer against a local release directory with a stub Cosign to assert that a checksum mismatch, a failing Cosign, and an unsupported platform leave an existing executable unchanged. A release-build test checks the four archives, their contents, the manifest, and that the host-target binary reports the injected version. Both run in CI so they gate every change to the scripts.

## Risks / Trade-offs

- `install.sh` is itself unsigned when fetched with `curl`. → Document fetching it from a pinned release tag, and the manual `cosign verify-blob` commands in the README and `SECURITY.md`.
- Release PRs created with the default token do not trigger CI. → The workflow prefers `RELEASE_PLEASE_TOKEN` and falls back to the default token; the maintainer provisions the secret.
- The pinned signing identity is the workflow path on `master`; renaming the workflow or default branch breaks verification for new releases. → Treat the identity as part of the security policy and document it in `SECURITY.md`.
- Publishing cannot be fully dry-run without creating a release. → The first release is the real verification; every gate before `publish` runs for real, and `publish` creates a draft first.
- Native runner availability (`macos-15-intel`, `ubuntu-24.04-arm`) can block a release. → The jobs fail closed, and the release can be retried.

## Migration Plan

Land the change through a PR with the script tests passing, then configure the `release` environment and `RELEASE_PLEASE_TOKEN`, run Prepare release, review and merge the release PR, and run Publish release. Rollback of the workflows is a normal revert. A published release is never overwritten; fixes ship as a new version.
