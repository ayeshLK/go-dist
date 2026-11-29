# Design

## Context

Release Please runs in manifest mode with one package, `.`, of type `go`, tagged without a component. The configuration has `bump-minor-pre-major: true`, and `.release-please-manifest.json` holds `0.0.0`. There are no tags and no releases yet. Release Please proposed `1.0.0`: with no earlier release it uses the package's `initial-version`, which defaults to 1.0.0, rather than bumping the manifest's `0.0.0`. See [the proposal](proposal.md).

## Goals / Non-Goals

**Goals:** the first release is 0.1.0, every later release stays below 1.0.0 until a maintainer declares 1.0.0, and the rule is written down and tested.

**Non-Goals:** deciding when go-dist reaches 1.0.0, and changing the release pipeline.

## Decisions

### Set `initial-version` rather than relying on the manifest or a footer

Three ways to get 0.1.0 were considered:

- `initial-version: "0.1.0"` in the package configuration. It states the rule where Release Please reads it, applies to exactly the first release, and needs no cleanup afterwards. This is the choice.
- Editing the manifest to a real version. Release Please does not use the manifest for a first release when there is no matching tag, which is how `0.0.0` came to be ignored.
- A `Release-As: 0.1.0` commit footer. It works once, but it lives in history rather than in the configuration, and the `release-as` configuration key it mirrors is deprecated.

`bump-minor-pre-major` stays on. Below 1.0.0 a feature or a breaking change then bumps the minor version, and fixes bump the patch, so nothing can jump to 1.0.0 by accident, however many breaking changes land.

### Reaching 1.0.0 is explicit

No commit message produces 1.0.0 by itself while the version is below it. When the maintainer decides, they add a commit with a `Release-As: 1.0.0` footer. The footer has to be in a **commit message**: Release Please reads commit messages, and a pull request description never reaches it. This repository squash-merges with the commit messages as the squashed message (`squash_merge_commit_message: COMMIT_MESSAGES`), and a merge commit carries only the pull request title, so text typed only into a pull request body is dropped and the version would silently stay below 1.0.0, which is safe but confusing. An empty commit does the job: `git commit --allow-empty -m "chore: release 1.0.0" -m "Release-As: 1.0.0"`. CONTRIBUTING says so.

### A test keeps the rule from regressing

`scripts/test-release-config.sh` reads `release-please-config.json` and requires, for the package, an `initial-version` of exactly `0.1.0` and `bump-minor-pre-major` set to true. It deliberately does not check the manifest: Release Please rewrites the manifest in every release pull request, and a check on it would fail the release pull request that finally declares 1.0.0. The test runs in the existing release-scripts CI job on both Linux and macOS and needs only `python3`, which both runners have.

### Verification after the merge

The configuration can only be proven by Release Please itself, and Release Please does not run on its own here: `.github/workflows/release-please.yml` (**Prepare release**) is `workflow_dispatch` only, so after the merge the open release pull request keeps saying 1.0.0 until someone dispatches it. The post-merge procedure is therefore explicit:

1. Merge this pull request.
2. Run the **Prepare release** workflow manually.
3. Confirm the open release pull request is retitled `release 0.1.0` and its manifest value is `0.1.0`.
4. Only then proceed to the release. If it still says 1.0.0, the release does not proceed, and the cause is investigated before anything is published.

The "nothing is published until it passes" safeguard depends on step 3, so the procedure is recorded in the pull request and in the task list, and repeated before the first release is cut. Release Please's own source agrees with the diagnosis: with no latest release it uses the configured `initial-version`, else 1.0.0.

## Risks / Trade-offs

- The cause is inferred from Release Please's documented behavior, its source, and the pull request's diff, not reproduced locally. → The post-merge procedure above is the confirmation, and nothing is published until it passes.
- The test asserts the exact `0.1.0` forever, though the key stops mattering after the first release. → It is cheap, and removing it later is a deliberate, reviewable act.
- A maintainer may forget the `Release-As` footer when 1.0.0 is wanted. → The version simply stays below 1.0.0, which is the safe direction.
