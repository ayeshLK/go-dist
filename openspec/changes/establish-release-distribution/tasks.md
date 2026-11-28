# Tasks

## 0. Implementation branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Version command

- [ ] 1.1 Add `cliVersion` (default `0.0.0-dev`) and the `version` command, handled before the store is created, with tests for the output, extra-argument error, and no config directory creation. Update the help text and README. Verify `go test ./...` passes and `go build -ldflags "-X main.cliVersion=1.2.3"` prints `go-dist 1.2.3`.

## 2. Release build

- [ ] 2.1 Add the maintainer-chosen `LICENSE` file (the maintainer picks the license; stop and ask if it is not yet decided). Verify the file is present and referenced by the README.
- [ ] 2.2 Add `scripts/build-release.sh`, `scripts/list-release-assets.sh`, and a `make release` target producing four archives and `SHA256SUMS`, plus `scripts/test-release-assets.sh`. Verify the test checks archive names and contents, checksums, the exact asset allowlist, and that the host-target binary reports the injected version.

## 3. Installer

- [ ] 3.1 Add `scripts/install.sh` with platform checks, stable-release resolution, checksum and Cosign verification against the pinned identity, and atomic replacement. Add `scripts/test-installer-trust.sh`. Verify the test shows a successful install from a local release directory and that a checksum mismatch, a failing Cosign, and an unsupported platform leave an existing executable unchanged.
- [ ] 3.2 Add `scripts/uninstall.sh`. Verify it removes only the executable and leaves a managed-distributions directory intact.
- [ ] 3.3 Document install, upgrade, uninstall, and manual `cosign verify-blob` verification in the README, and add `SECURITY.md` stating the pinned identity and issuer, supported versions, and private vulnerability reporting. Verify the documented commands run as written against a local release directory.
- [ ] 3.4 Run the release-build and installer tests in CI as a separate job. Verify the job reports its own result on a pull request.

## 4. Release automation

- [ ] 4.1 Add `release-please-config.json`, `.release-please-manifest.json`, and `.github/workflows/release-please.yml` (workflow_dispatch, SHA-pinned, minimal permissions), with `release-as` for the first release. Verify `actionlint` passes and the config validates against the Release Please schema.
- [ ] 4.2 Add `.github/workflows/release.yml` with the prepare, build-release, verify-installers (four native targets), verify-signed-artifacts, and publish jobs described in the design, with every action pinned to a full commit SHA and only the signing job granted `id-token: write`. Verify `actionlint` passes and each gate in `prepare` fails for its negative case when reasoned through against the workflow.
- [ ] 4.3 Maintainer setup: create the `release` environment with a required reviewer and no self-review, and add the optional `RELEASE_PLEASE_TOKEN` secret. Verify with `gh api repos/ayeshLK/go-dist/environments`.

## 5. Integration verification

- [ ] 5.1 Push the feature branch and open a pull request targeting `master`. Verify all existing CI jobs and the new release-script job report distinct passing results, and record the PR URL in the handoff.

## Workflow follow-up

- After the PR merges, run Prepare release, review and merge the release PR, then run Publish release and approve the `release` environment.
- Verify the first release: the asset set, `cosign verify-blob` for each asset with the pinned identity, and `install.sh` on a clean machine reporting `go-dist 0.1.0` from `go-dist version`.
- Remove `release-as` from the Release Please config after the first release.
