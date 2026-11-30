# Tasks

## 1. Align the spec with what is enforced

- [x] 1.1 Check the new wording against `release.yml` and the live `release` environment. Verify that `require_approval` accepts exactly an independent approving review or an administrator merge, that the environment guard checks required reviewers, a custom branch policy, and `master` only (and not bypass), and that `gh api repos/ayeshLK/go-dist/environments/release` shows one required reviewer, a `master`-only policy, and `can_admins_bypass: true`.
- [x] 1.2 Edit the Purpose in `openspec/specs/cli-release-distribution/spec.md` directly to drop "reviewed". Verify that the Purpose no longer contains the word and that `openspec validate --specs --strict` passes.
- [x] 1.3 Sync the MODIFIED requirement into the main spec. Verify that the main requirement block equals the delta block (seven scenarios, the reworded sentence, the new bypass scenario), that no delta headers remain, and that `openspec validate --specs --strict` passes.

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied.
- Verify the archived result, and that `cli-release-distribution` still appears in `openspec list --specs` with 5 requirements.
