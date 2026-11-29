# Tasks

## 0. Implementation branch

- [x] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Sweep switch leftovers

- [x] 1.1 Add the link rule to the sweep: in the config root and `bin/`, remove a symlink named `active.tmp-<pid>` (root only) or `go.tmp-<pid>` / `go<digit…>.tmp-<pid>` (`bin/` only) when the owning pid no longer exists, using the same injectable liveness check (`EPERM` is alive). Add tests: a dead-owner link is removed in each of the three locations (`active`, `go`, `go<version>`, including a dangling one); a live-owner link is kept; a regular file, a directory, and a symlink with a non-matching name (for example `gofmt.tmp-<pid>`, `go.tmp-abc`, `active.tmp-<pid>` inside `bin/`) are kept; a vanished entry is tolerated; and `install`, `provision`, and `uninstall` each sweep them. Mutation-check the symlink, name, and liveness filters. Verify `go test ./...` passes.

## 2. Documentation

- [x] 2.1 Update the README sentence on automatic cleanup to include leftover temporary links from a killed switch. Verify the behavior with a real run: create a dead-pid `bin/go.tmp-<pid>` and `active.tmp-<pid>` in an isolated config directory, run `go-dist uninstall` of an absent version, and confirm they are removed while a live-pid link and an unrelated file remain.

## 3. Integration verification

- [x] 3.1 Push the feature branch and open a pull request targeting `master` with a `fix:` title that closes #39. Verify all CI jobs pass and record the PR URL in the handoff.
