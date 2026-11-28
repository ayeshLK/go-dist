# Tasks

## 0. Implementation branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep implementation commits on that branch for review through a pull request targeting `master`.

## 1. Local checks and pull request CI

- [ ] 1.1 Add the non-mutating `make check` target and document the required Go toolchain and local command in `CONTRIBUTING.md`. Verify the command succeeds on a clean checkout, reports an unformatted tracked Go file without rewriting it, and writes build output under `bin/`.
- [ ] 1.2 Run `make check` in CI and add a separate Linux race job. Verify the workflow on a pull request targeting `master` without access to repository secrets.
- [ ] 1.3 Add a Linux compatibility job using the latest Go 1.23 patch with `GOTOOLCHAIN=local`. Verify the job reports Go 1.23.x and passes both `go test ./...` and the CLI build.

## 2. Native smoke tests

- [ ] 2.1 Extract the live install and selection test into a locally runnable smoke script using the isolation and path assertions in the design. Document its invocation and network requirement, then verify both installed versions, the selected default, and the project-selected version. Confirm that the project assertion fails when the managed versioned command is removed.
- [ ] 2.2 Run the smoke script in a separate CI matrix with four native targets. Verify each job reports the expected architecture and passes the smoke assertions.

## 3. Security and workflow maintenance

- [ ] 3.1 Add the pinned `govulncheck` job and the separate Go CodeQL workflow. Verify the vulnerability scan reports its outcome and CodeQL uploads results for the configured events. Check that only the CodeQL job receives the scan upload permission.
- [ ] 3.2 Pin every workflow action to a full commit SHA and add weekly GitHub Actions and Go module updates in Dependabot. Verify workflow syntax, the pins and their upstream refs, and GitHub's acceptance of the Dependabot configuration.

## 4. Integration verification

- [ ] 4.1 Push the feature branch and open a pull request targeting `master`. Record the PR URL in the implementation handoff.
- [ ] 4.2 Verify the pull request reports distinct results for local checks, minimum Go, race, native smoke, and security analysis before merge. Identify any required check names whose branch rules need a coordinated transition.

## Workflow follow-up

- After the pull request merges, verify the push-triggered CI run on `master`.
