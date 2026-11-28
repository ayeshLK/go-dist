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

`release-please.yml` (workflow_dispatch) runs Release Please with `release-type: go`, `skip-github-release: true`, and a manifest, opening a release PR that bumps `.release-please-manifest.json` and `CHANGELOG.md`. It authenticates with a required `RELEASE_PLEASE_TOKEN` (fine-grained, scoped to this repository with contents and pull requests write) and fails if the secret is missing. There is no fallback to the default workflow token: the repository disables PR creation by that token, and PRs it creates do not start CI, so the reviewed release PR would not be tested. `release.yml` (workflow_dispatch, with a readiness confirmation input and an optional recovery commit) does the rest. Manual triggers keep publishing a deliberate act. The manifest starts at `0.0.0` and the first `feat:` commit makes Release Please propose `0.1.0` without any forced version; the maintainer confirms the proposed version in the release PR before merging. A sticky `release-as` is avoided because it would keep proposing the same version after the tag exists.

### Release pipeline

```
prepare --> build-release --> verify-installers (4 native) --\
   |             |                                           +--> publish
   |             +--> verify-signed-artifacts ---------------/   (environment: release)
   +-- gates: one merged "autorelease: pending" PR with approval evidence, valid non-zero
       semver, CHANGELOG section, tag free or equal to the commit, `make check`, race
```

- **Release source was reviewed.** A merged `autorelease: pending` PR only identifies a candidate. `prepare` also requires an `APPROVED` review on the PR's final head commit from a user with write access other than the PR's author, or the PR to have been merged by a repository administrator (accepted with a logged warning). The administrator path exists because the sole maintainer is an administrator and cannot approve their own PR, which also lets `RELEASE_PLEASE_TOKEN` be the maintainer's own scoped token; with a second maintainer the independent approval is the normal path and the administrator path can be removed. A recovery commit must descend from the release PR commit and be reachable from `master`, and every commit between them must belong to a merged PR with the same approval evidence; otherwise the release stops. Branch rules on `master` requiring PR review are a recommended setup step, but the gate does not rely on them.
- **Same checks as PR CI.** `prepare` runs `make check` and `go test -race -mod=readonly ./...` on the selected commit, and release binaries are built with `-mod=readonly`.

- `prepare` runs read-only, records the tested commit, and every later job checks out that exact commit.
- `build-release` is the only job with `id-token: write`. It runs `make release` (calls `scripts/build-release.sh`): `CGO_ENABLED=0 go build -trimpath` for the four targets, archives containing the binary, `LICENSE`, and `README.md`, and `SHA256SUMS` starting with a `# version=` line. It signs each archive and the manifest with Cosign (pinned v2.4.3, keyless) and immediately verifies each against the exact identity `https://github.com/ayeshLK/go-dist/.github/workflows/release.yml@refs/heads/master` and issuer `https://token.actions.githubusercontent.com`.
- `verify-installers` runs on `ubuntu-24.04`, `ubuntu-24.04-arm`, `macos-15-intel`, and `macos-latest`. It carries over the CI baseline: it asserts the runner architecture against the matrix, uses a temporary `HOME`, an explicit `XDG_CONFIG_HOME` on Linux, `GOENV=off`, and `GOWORK=off`, installs the binary through `install.sh` from the signed archive, and runs the smoke assertions (two Go installs, default selection, project `toolchain` selection under `GOTOOLCHAIN=path`) against that installed binary. It then checks `go-dist version`, upgrades over the existing binary, and runs `uninstall.sh`. `scripts/smoke.sh` accepts a prebuilt binary (`GODIST_BIN`) so the same assertions serve PR CI and release verification.
- `verify-signed-artifacts` rechecks all signatures and checksums once more from the uploaded artifact set.
- `publish` has `contents: write`, runs in the protected `release` environment, creates a draft release, uploads an allowlisted asset set (`scripts/list-release-assets.sh` requires exactly four archives plus the manifest, signatures, and certificates), checks the draft's target and asset set, and publishes. A `concurrency` group prevents parallel publishes.
- `post-publish` runs after `publish` with `contents: read` and `pull-requests: write` (the label change needs it). It re-downloads the published assets, compares bytes to the tested artifacts, re-verifies signatures and checksums, and only then removes the `autorelease: pending` label.

### Publication fails closed

The `release` environment is configured and verified before the first release, not assumed. A first `preflight` step in `publish` reads the environment through the API and fails if it has no required reviewers or if deployments are not restricted to `master`; if the token cannot read the environment, the release stops. Policy: the maintainer dispatches the workflow, and the environment's required reviewer approves publication. While the repository has a single maintainer, one person holds both roles, so self-review prevention cannot be enabled; the approval then confirms a deliberate second step rather than a second person. Adding a second maintainer should turn on self-review prevention and the PR approval rule above. Administrator bypass stays allowed by maintainer decision: the sole maintainer is an administrator, so the environment approval can be bypassed and is a process control rather than an enforced one. The policy job therefore does not require bypass to be disabled. Both limits are stated in `SECURITY.md`; disabling bypass is the first hardening step once a second maintainer exists.

### Approval gates publication, not signing

`build-release` signs before the `release` environment approval so that native verification can test the signed artifacts, and approval then covers exactly what was tested. A run that is never approved therefore still leaves validly signed artifacts: a Rekor transparency-log entry and a workflow artifact that expires with its retention period. They are not a release. Installers resolve only published, non-draft, stable releases, and nothing is uploaded to a release until approval. The log entry cannot be avoided with keyless signing and is stated in `SECURITY.md`.

### Recovery after publication

Once `publish` succeeds the release is public and assets are never replaced. If `post-publish` fails, re-run `release.yml` with `verify_published_tag` set to the tag. That path skips build and publish, re-validates that the tag points to the reviewed commit, downloads the published assets, runs the same verification, and performs the label cleanup, so it cannot alter published assets. A bad release is fixed with a new version.

### Installer verifies before replacing

`scripts/install.sh` follows komposyn-lg's flow: resolve the platform (reject others before any download), resolve the latest tag from the GitHub API (non-draft, non-prerelease, `vX.Y.Z` only) unless `GODIST_VERSION` is set, download the archive, `SHA256SUMS`, and the `.sig`/`.pem` files for both, and verify in this order: the manifest signature with the pinned identity and issuer; the manifest's signed `# version=` line equals the requested tag; the exact line for the target archive in the manifest matches the archive's checksum; then the archive signature. A validly signed archive and manifest from a different release therefore cannot be installed under another tag. Then extract and install. Cosign is required; there is no unverified fallback. It adds one hardening: it copies the binary into the install directory under a temporary name and renames it, so the replacement is atomic on the same filesystem. Defaults: install directory `~/.local/bin`; `GODIST_INSTALL_DIR`, `GODIST_RELEASE_DIR` (local verified directory, used by CI), `GODIST_REPO`, and `GODIST_COSIGN_BIN` are overridable for testing. `uninstall.sh` removes only the executable. The collector stop/restart logic from komposyn-lg does not apply.

### Test the trust failures, not only the happy path

A script test (`scripts/test-installer-trust.sh`) runs the installer against a local release directory with a stub Cosign to assert that a checksum mismatch, a failing Cosign, an unsupported platform, and a validly signed archive and manifest for a different release (version mismatch) each leave an existing executable unchanged. A release-build test checks the four archives, their contents, the manifest, and that the host-target binary reports the injected version. Both run in CI so they gate every change to the scripts.

## Risks / Trade-offs

- `install.sh` is itself unsigned when fetched with `curl`. → Document fetching it from a pinned release tag, and the manual `cosign verify-blob` commands in the README and `SECURITY.md`.
- The default workflow token cannot create PRs here and its PRs do not start CI. → `RELEASE_PLEASE_TOKEN` is a required setup item and the workflow fails without it. A long-lived token is a credential to protect: scope it to this repository and rotate it.
- With one maintainer, dispatcher and approver are the same person. → Stated in `SECURITY.md`; second maintainer enables self-review prevention.
- The pinned signing identity is the workflow path on `master`; renaming the workflow or default branch breaks verification for new releases. → Treat the identity as part of the security policy and document it in `SECURITY.md`.
- Publishing cannot be fully dry-run without creating a release. → The first release is the real verification; every gate before `publish` runs for real, and `publish` creates a draft first.
- Native runner availability (`macos-15-intel`, `ubuntu-24.04-arm`) can block a release. → The jobs fail closed, and the release can be retried.

## Migration Plan

Land the change through a PR with the script tests passing, then configure and verify the `release` environment and `RELEASE_PLEASE_TOKEN`, run Prepare release, review and merge the release PR, and run Publish release. Rollback of the workflows is a normal revert. A published release is never overwritten; fixes ship as a new version.
