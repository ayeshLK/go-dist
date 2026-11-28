# Tasks

## 0. Implementation branch

- [x] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Version command

- [x] 1.1 Add `cliVersion` (default `0.0.0-dev`) and the `version` command, handled before the store is created, with tests for the output, extra-argument error, and no config directory creation. Update the help text and README. Verify `go test ./...` passes and `go build -ldflags "-X main.cliVersion=1.2.3"` prints `go-dist 1.2.3`.

## 2. Release build

- [x] 2.1 Add the maintainer-chosen `LICENSE` file (the maintainer picks the license; stop and ask if it is not yet decided). Verify the file is present and referenced by the README.
- [x] 2.2 Add `scripts/build-release.sh`, `scripts/list-release-assets.sh`, and a `make release` target producing four archives and `SHA256SUMS`, plus `scripts/test-release-assets.sh`. Verify the test checks archive names and contents, checksums, the exact asset allowlist, and that the host-target binary reports the injected version.

## 3. Installer

- [x] 3.1 Add `scripts/install.sh` with platform checks, stable-release resolution, manifest signature and signed-version check against the requested tag, exact-archive checksum and Cosign verification against the pinned identity, and atomic replacement. Add `scripts/test-installer-trust.sh`. Verify the test shows a successful install from a local release directory and that a checksum mismatch, a failing Cosign, an unsupported platform, and a validly signed archive and manifest for a different release leave an existing executable unchanged.
- [x] 3.2 Add `scripts/uninstall.sh`. Verify it removes only the executable and leaves a managed-distributions directory intact.
- [x] 3.3 Document install, upgrade, uninstall, and manual `cosign verify-blob` verification in the README, and add `SECURITY.md` stating the pinned identity and issuer, supported versions, the single-maintainer approval limitation, and private vulnerability reporting. Verify the documented commands run as written against a local release directory.
- [x] 3.4 Let `scripts/smoke.sh` accept a prebuilt binary (`GODIST_BIN`) and keep PR CI using the freshly built binary. Verify PR CI still passes and the script rejects an unusable `GODIST_BIN`.
- [x] 3.5 Run the release-build and installer tests in CI as a separate job. Verify the job reports its own result on a pull request.

## 4. Release automation

- [x] 4.1 Add `release-please-config.json`, `.release-please-manifest.json`, and `.github/workflows/release-please.yml` (workflow_dispatch, SHA-pinned, minimal permissions, failing when `RELEASE_PLEASE_TOKEN` is missing). Verify `actionlint` passes and the config validates against the Release Please schema.
- [x] 4.2 Add `.github/workflows/release.yml` with the prepare (approval evidence, recovery-commit ancestry, `make check`, race), build-release, verify-installers (four native targets, runner-architecture assertion, isolated environment, binary installed from the signed archive), verify-signed-artifacts, publish (with the environment preflight), and post-publish jobs described in the design, plus the `verify_published_tag` re-run path, with every action pinned to a full commit SHA and only the signing job granted `id-token: write`. Verify `actionlint` passes and each gate fails for its negative case when reasoned through against the workflow.
- [x] 4.3 Maintainer setup: create the `release` environment with a required reviewer and deployments restricted to `master` (administrator bypass stays allowed, a maintainer decision recorded in the design); add the required, repository-scoped `RELEASE_PLEASE_TOKEN` secret; and consider a `master` rule requiring PR review. Verify with `gh api repos/ayeshLK/go-dist/environments/release` and by running the preflight. (Environment created; the `RELEASE_PLEASE_TOKEN` secret is still to be added by the maintainer before the first release.)

## 5. Integration verification

- [x] 5.1 Push the feature branch and open a pull request targeting `master`. Verify all existing CI jobs and the new release-script job report distinct passing results, and record the PR URL in the handoff.

## Workflow follow-up

- After the PR merges, run Prepare release, review and merge the release PR, then run Publish release and approve the `release` environment.
- Verify the first release: the asset set, `cosign verify-blob` for each asset with the pinned identity, the `post-publish` result (re-run with `verify_published_tag` if it failed), and `install.sh` on a clean machine reporting `go-dist 0.1.0` from `go-dist version`.
- Confirm the release PR proposes 0.1.0 before merging it.
