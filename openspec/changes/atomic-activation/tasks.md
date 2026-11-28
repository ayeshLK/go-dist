# Tasks

## 0. Implementation branch

- [x] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Atomic activation

- [x] 1.1 Change `use` so every link is relative to its directory (`active -> versions/X`, `bin/goX -> ../versions/X/bin/go`), `bin/go` is the link `../active/bin/go` written once, and `active` is replaced last after `bin/go<version>` is ensured. When `bin/go` is not already that link (an earlier layout), rewrite it first only if `active` resolves to the same version, create it first if it is missing, and otherwise swap `active` first and rewrite afterwards, with a distinct error if the deferred rewrite fails. Add tests that a switch leaves `bin/go` untouched, that `bin/go` runs the new version afterwards, that the whole directory can be moved and `go` still runs, that a forced failure at the swap (an unreplaceable `active`) leaves the previous default fully intact with `list`, `active`, and `bin/go` agreeing, and the earlier-layout cases: old `bin/go` with no `active` and a forced swap failure still runs the old version, old `bin/go` pointing at A while `active` names B is not changed to B before a failed swap, a successful switch from each of those states ends with a working new-layout `bin/go`, and a consistent old layout is rewritten without changing the resolved version. Update the tests that assert absolute link targets. Verify `go test ./...` passes.
- [x] 1.2 Update the activation-failure messages in `install` and `uninstall` to say the default is unchanged and how to retry, and remove the "partly changed" wording. Update the tests that assert it. Verify `go test ./...` passes.
- [x] 1.3 Update `uninstall`: keep fallback activation as a single switch, keep the repair for a `go` command left pointing at the removed version by an earlier layout (re-running the activation rewrites it to the new layout), and make removing the last version remove `active` and `bin/go` by name. Add tests for removing the last version leaving neither link, for an old-layout `bin/go` being replaced when a fallback is activated, for the legacy repair ending with a working `go` and a `bin/go` that is exactly the new-layout link `../active/bin/go`, and for a failed fallback removing nothing and leaving the default unchanged. Verify `go test ./...` and `make check` pass.

## 2. Documentation and smoke coverage

- [x] 2.1 Update the README's description of the links: `bin/go` follows the default through `active`, `bin/go<version>` deliberately does not, all links are relative so the directory can be moved, and switching the default is atomic. Verify the documented layout against a real install.
- [x] 2.2 Extend `scripts/smoke.sh` to assert that `bin/go` is the link `../active/bin/go`, that `active` and `bin/go<version>` are relative, that `bin/go` is unchanged across a `use`, and that `go version` runs through the chain, while keeping the existing assertions. Verify the script passes locally and in the CI smoke matrix.

## 3. Integration verification

- [x] 3.1 Push the feature branch and open a pull request targeting `master` with a `feat:` or `fix:` title. Verify all CI jobs pass and record the PR URL in the handoff.
