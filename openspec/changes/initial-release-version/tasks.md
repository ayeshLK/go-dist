# Tasks

## 0. Implementation branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Configuration and test

- [ ] 1.1 Add `scripts/test-release-config.sh`, which requires `release-please-config.json` to give the package an `initial-version` of exactly `0.1.0` and `bump-minor-pre-major` true, fails with a message naming the offending key, and checks nothing about the manifest; run it in the release-scripts job of `.github/workflows/ci.yml` on Linux and macOS. Then set `initial-version` to `0.1.0` in `release-please-config.json`. Mutation-check the test: a missing `initial-version`, `1.0.0`, `0.2.0`, an `initial-version` set on the wrong level, `bump-minor-pre-major` false or missing, and invalid JSON must each fail. Verify the script passes, `actionlint` passes on the workflow, and `make check` passes.

## 2. Documentation

- [ ] 2.1 Add a short versioning note to `CONTRIBUTING.md`: the first release is 0.1.0, the version stays below 1.0.0 (features and breaking changes bump the minor number, fixes the patch), and 1.0.0 is declared explicitly with a commit carrying a `Release-As: 1.0.0` footer. Verify the wording against `release-please-config.json`.

## 3. Integration verification

- [ ] 3.1 Push the feature branch and open a pull request targeting `master` with a `fix:` title. Verify all CI jobs pass and record the PR URL in the handoff, together with the post-merge check: after the merge, the open release pull request must be regenerated as `release 0.1.0` with manifest value `0.1.0`, and no release is cut until it is.
