# Proposal

## Why

The `cli-release-distribution` spec says a release is published only from a "reviewed" release pull request and only after a maintainer "approves" it, without qualification. What `release.yml` enforces, and what `SECURITY.md` says, is narrower: the merged release PR needs an independent approving review or an administrator merge, and the `release` environment allows administrator bypass, so the publication approval is a process control rather than an enforced one. The spec's own scenario for an unreviewed source already allows the administrator merge, so the requirement sentence overstates its own scenarios. A public trust claim should not round up (the project site was already corrected for this in #90).

## What Changes

- Reword the requirement sentence for publication so it states the actual rule: an approving review from a user with write access other than the author, or a merge by a repository administrator, plus approval by the publication environment's required reviewer.
- Add a scenario that states the limit `SECURITY.md` already documents: the environment permits administrator bypass, and the workflow does not require it to be off.
- Drop the word "reviewed" from the capability's Purpose, where it described the release workflow without saying what was reviewed.
- No behavior changes: `release.yml`, the installer, and the release assets stay exactly as they are. Requirement and scenario names are kept as identifiers.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cli-release-distribution`: the "Reviewed and tested publication" requirement is reworded to match what is enforced, and gains a scenario for administrator bypass. The capability's Purpose, which is edited in the main spec directly, also loses the word "reviewed".

## Impact

- **Spec only:** `openspec/specs/cli-release-distribution/spec.md`. No code, workflow, script, or release change.
- **Documents that already agree:** `SECURITY.md` and the project site describe the same limits, so neither needs an edit.
- **Out of scope:** renaming the requirement or its scenarios, enabling self-review prevention or disabling administrator bypass, and any mention of a future second maintainer (that belongs in `SECURITY.md`, not in a behavior contract).
