# Tasks

## 0. Implementation branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Removing a version

- [ ] 1.1 Add the default-fallback rule: from the installed names, the newest stable version by Go's ordering, else the newest prerelease, else none, ignoring names that do not parse as Go versions. Add table tests for numeric ordering (`1.9.2` below `1.27.4`), a stable version preferred over a newer prerelease, a prerelease chosen only when nothing stable remains, unparseable names ignored, and an empty set. Verify `go test ./...` passes.
- [ ] 1.2 Add the store operation that removes a non-default version: validate the name (cleaned, not starting with a dot), require a real directory under `versions/`, remove `bin/go<version>` and any `active` or `bin/go` link that points into the version, rename the directory to a hidden `.uninstall-*` name, then delete it. Return a distinct outcome for a version that is not installed. Add tests that the version and its command are gone, other versions' links are untouched, a hidden leftover is not listed, invalid and hidden names remove nothing, a symlinked directory is refused, and a missing version changes nothing. Verify `go test ./...` passes.
- [ ] 1.3 Add default handling to that operation: when the version is the default, activate the fallback first with the same code `use` runs, then remove; with no fallback, remove `active` and `bin/go`. A failure to activate must leave everything unchanged. Add tests for removing the default with fallbacks remaining (including a stable version chosen over a newer prerelease), removing the last version, a forced activation failure that removes nothing, and an inconsistent state where `bin/go` points at the removed version while `active` does not. Verify `go test ./...` passes.

## 2. The command

- [ ] 2.1 Add `uninstall` to `main.go`: exactly one argument (otherwise `usage: go-dist uninstall <version>` before anything is touched), the output lines for each outcome, the not-installed warning on stderr with exit 0, and non-zero exits for invalid names and failures. Add command tests for each spec scenario. Verify `go test ./...` and `make check` pass.

## 3. Documentation and smoke coverage

- [ ] 3.1 Update the README and help text to document `uninstall`, including what happens to the default and that no confirmation is asked. Verify the documented output against a smoke run.
- [ ] 3.2 Extend `scripts/smoke.sh` to uninstall a non-default version, then the default (asserting the fallback to the remaining version when the optional latest install is present), then the last version, asserting through `list --offline` and the absence of `bin/go` and `active` that the machine is back to no default. Verify the script passes locally and in the CI smoke matrix.

## 4. Integration verification

- [ ] 4.1 Push the feature branch and open a pull request targeting `master` with a `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
