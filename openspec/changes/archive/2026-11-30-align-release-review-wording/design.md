# Design

## Context

See `proposal.md` for why. The requirement is a statement about the release process, so its wording has to match what `release.yml` enforces and what `SECURITY.md` documents. Facts checked against the repository on 2026-11-30:

- `release.yml`'s `require_approval` accepts a merged release PR with an approving review on its final head commit from a user with `write`, `maintain`, or `admin` permission other than the PR's author, or a PR merged by a repository administrator (logged as a warning).
- The `release` environment has one required reviewer, deploys only from `master` (custom branch policy), allows administrator bypass (`can_admins_bypass: true`), and does not prevent self-review. The workflow's environment guard fails when there are no required reviewers, no custom branch policy, or a branch list other than `master`. It does not require bypass to be off.
- `SECURITY.md` says the same, and calls the publication approval "a process control, not an enforced one".

## Goals / Non-Goals

**Goals:**
- Make the requirement sentence true as written, so it no longer contradicts its own scenario.
- State in a scenario the one limit that is currently only in `SECURITY.md`.

**Non-Goals:**
- Changing `release.yml`, the environment, or any release behavior.
- Renaming the requirement or its scenarios.
- Recording a plan to add a second maintainer or enable self-review prevention.

## Decisions

### Reword the sentence; keep the names
The requirement is still called "Reviewed and tested publication" and two scenarios still say "reviewed". They are identifiers, nothing refers to them by name, and their WHEN and THEN lines are already precise. Renaming would add a RENAMED operation and churn for no change in meaning.

### Say what is enforced, not what is intended
The new sentence uses the same two-way rule as the existing "Release source not reviewed" scenario, and names "the publication environment's required reviewer" instead of "a designated maintainer", since that is what the workflow actually checks. The sole-maintainer context and the future second maintainer stay in `SECURITY.md`: a behavior contract should not promise a plan.

### A scenario for administrator bypass
The bypass is real and documented, so the spec states it. The scenario is deliberately narrow: with required reviewers and a `master`-only policy in place, an environment that allows administrator bypass does not block the release. That matches the workflow's guard exactly, which is what makes the scenario testable against the live settings.

## Risks / Trade-offs

- **[The spec now documents a weakness]** → That is the point. A requirement that implied an enforced gate was the larger risk. The scenario cites `SECURITY.md` for the reasoning.
- **[A future change closes the gap]** → Enabling self-review prevention and disabling bypass would make the scenario false. That change should remove it in the same change that makes the guard stricter, so the spec and the workflow move together.

## Migration Plan

Spec-only. Merging the change and archiving it updates `openspec/specs/cli-release-distribution/spec.md`. Nothing to deploy and nothing to roll back beyond reverting the commit.
