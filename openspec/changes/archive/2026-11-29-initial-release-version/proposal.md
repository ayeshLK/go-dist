# Proposal

## Why

The first release pull request Release Please opened proposes **1.0.0**, not a 0.x version, although the project intends to stay below 1.0.0 until it is ready to declare a stable interface. The cause is in the configuration. `bump-minor-pre-major` is set, but it only applies once a 0.x release exists. With no tag and no release, Release Please treats the package as unreleased and takes its starting version from `initial-version`, which defaults to 1.0.0; the `0.0.0` in the manifest is only a placeholder that it ignores for a first release. The rule that go-dist starts at 0.x.0 was an intention but was not in the configuration, in a test, or in the specs.

## What Changes

- `release-please-config.json` sets `initial-version` to `0.1.0`, so the first release is 0.1.0. `bump-minor-pre-major` stays on, so afterwards features and breaking changes bump the minor version and fixes bump the patch, until 1.0.0 is declared.
- A small test checks the Release Please configuration (a 0.x `initial-version`, `bump-minor-pre-major` on) and runs in the existing release-scripts CI job, so the rule cannot silently regress.
- The `cli-release-distribution` spec gains a requirement that release versions start at 0.1.0 and stay below 1.0.0 until a maintainer declares it.
- CONTRIBUTING gets a short note on versioning: the first release is 0.1.0, the version stays below 1.0.0, and 1.0.0 is declared explicitly with a `Release-As: 1.0.0` footer in a commit message (not in a pull request description).
- The open release pull request is not edited by hand. Release Please does not rerun by itself: the **Prepare release** workflow is `workflow_dispatch` only, so the open pull request keeps saying 1.0.0 until someone dispatches it. After the merge the workflow is run manually and the regenerated pull request must say 0.1.0 before any release is cut.
- Out of scope: the 1.0.0 criteria themselves, and any change to how releases are built, signed, or published.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cli-release-distribution`: Adds a requirement for the release version scheme.

## Impact

- `release-please-config.json`, a new `scripts/test-release-config.sh`, `.github/workflows/ci.yml` (one step in the release-scripts job), and `CONTRIBUTING.md`.
- Release behavior: the next Release Please run proposes 0.1.0 instead of 1.0.0. Nothing is published by this change.
