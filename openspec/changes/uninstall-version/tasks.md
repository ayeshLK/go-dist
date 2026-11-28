# Tasks

## 0. Implementation branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Removing a version

- [ ] 1.1 Add the default-fallback rule: from the installed names, the newest stable version by Go's ordering, else the newest prerelease, else none, ignoring names that do not parse as Go versions. Add table tests for numeric ordering (`1.9.2` below `1.27.4`), a stable version preferred over a newer prerelease, a prerelease chosen only when nothing stable remains, unparseable names ignored, and an empty set. Verify `go test ./...` passes.
- [ ] 1.2 Add the store operation that removes a non-default version: validate the name (cleaned, not starting with a dot), require a real directory under `versions/`, remove `bin/go<version>` and any `active` or `bin/go` link that points into the version, rename the directory to a hidden `.uninstall-*` name, then delete it. Treat a directory without `bin/go` as an incomplete installation (removable, reported as such), allow names that are not Go versions, and return a distinct outcome for a version with no directory. If deleting fails after the rename, return an error naming the leftover path and saying it is safe to delete. Add tests that the version and its command are gone, other versions' links are untouched, a hidden leftover is not listed, names with separators or a leading dot remove nothing, a symlinked directory is refused, an incomplete installation is removed and reported, a name such as `weird` is removed, a missing version changes nothing, and a forced delete failure reports the leftover path while leaving a valid default. Verify `go test ./...` passes.
- [ ] 1.3 Add default handling to that operation: when the version is the default, activate the fallback first with the same code `use` runs, then remove; with no fallback, remove `active` and `bin/go`. A failure to activate must remove nothing, and its error must say the default may be partly changed and that re-running `uninstall` or `go-dist use` repairs it. After removal, if `active` names a different installed version but `bin/go` is missing or points elsewhere, activate that version again. Add tests for removing the default with fallbacks remaining (including a stable version chosen over a newer prerelease), removing the last version, a forced activation failure that removes nothing and reports the partly-changed wording, and the inconsistent state where `active` names 1.26.2 while `bin/go` points at the removed 1.25.0, which must end with a working `go` at 1.26.2. Verify `go test ./...` passes.

## 2. The command

- [ ] 2.1 Add `uninstall` to `main.go`: exactly one argument (otherwise `usage: go-dist uninstall <version>` before anything is touched), the output lines for each outcome (including `Removed incomplete Go X`), the not-installed warning on stderr with exit 0, and non-zero exits for invalid names and failures, with the leftover path in the delete-failure message. Add command tests for each spec scenario. Verify `go test ./...` and `make check` pass.

## 3. Documentation and smoke coverage

- [ ] 3.1 Update the README and help text to document `uninstall`, including what happens to the default, that no confirmation is asked, that a project still needing the removed version makes Go download it (or fail under `GOTOOLCHAIN=path`) until `go-dist install` is run in the project, and that hidden `.uninstall-*` leftovers are safe to delete. Verify the documented output against a smoke run.
- [ ] 3.2 Extend `scripts/smoke.sh` so the fallback is always exercised: select the newer fixture version as the default, uninstall it and assert the older one becomes the default, then uninstall that last version and assert through `list --offline` and the absence of `bin/go` and `active` that the machine is back to no default. When the optional latest install is present, also uninstall a non-default version first. Verify the script passes locally and in the CI smoke matrix.

## 4. Integration verification

- [ ] 4.1 Push the feature branch and open a pull request targeting `master` with a `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
