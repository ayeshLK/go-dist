# Tasks

## 0. Implementation branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Atomic activation

- [ ] 1.1 Change `use` so `bin/go` is the relative link `../active/bin/go`, written once and rewritten only if it points elsewhere (including an old-layout link straight at a version), and so `active` is replaced last, after `bin/go<version>` is ensured. Add tests that a switch leaves `bin/go` untouched, that `bin/go` runs the new version afterwards, that an old-layout `bin/go` is rewritten without changing the resolved version, and that a forced failure at the `active` swap (an unreplaceable `active`) leaves the previous default fully intact, with `list`, `active`, and `bin/go` all agreeing. Verify `go test ./...` passes.
- [ ] 1.2 Update the activation-failure messages in `install` and `uninstall` to say the default is unchanged and how to retry, and remove the "partly changed" wording. Update the tests that assert it. Verify `go test ./...` passes.
- [ ] 1.3 Update `uninstall`: keep fallback activation as a single switch, keep the repair for a `go` command left pointing at the removed version by an earlier layout (re-running the activation rewrites it to the new layout), and make removing the last version remove `active` and `bin/go` by name. Add tests for removing the last version leaving neither link, for an old-layout `bin/go` being replaced when a fallback is activated, for the legacy repair ending with a working `go` and a new-layout `bin/go`, and for a failed fallback removing nothing and leaving the default unchanged. Verify `go test ./...` and `make check` pass.

## 2. Documentation and smoke coverage

- [ ] 2.1 Update the README's description of the `bin/go` link and state that switching the default is atomic. Verify the documented layout against a real install.
- [ ] 2.2 Extend `scripts/smoke.sh` to assert that `bin/go` is the link `../active/bin/go`, that it is unchanged across a `use`, and that `go version` runs through the chain, while keeping the existing assertions. Verify the script passes locally and in the CI smoke matrix.

## 3. Integration verification

- [ ] 3.1 Push the feature branch and open a pull request targeting `master` with a `feat:` or `fix:` title. Verify all CI jobs pass and record the PR URL in the handoff.
