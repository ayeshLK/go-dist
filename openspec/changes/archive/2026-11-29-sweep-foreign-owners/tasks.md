## 0. Branch

- [x] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Quiet period in the sweep

- [x] 1.1 Change `sweep` so a `tmp/` entry with a pid is removed only when its owner is not alive and the newest modification time in the entry and its contents is more than ten minutes old (using the store's `now`), and a temporary link only when its own time is that old; correct the `processAlive` comment. Add Go tests with injected `alive`, `now`, and file times: dead pid and old tree is removed; dead pid and a recent file deep in the tree is kept (the pid owner invisible, as in another namespace); live pid and old tree is kept; a recent link of a dead pid is kept and an old one removed; a directory whose own time is old but holds a recent file is kept; unrelated names are never touched; a live foreign command whose clock lags by more than ten minutes is swept, pinned as the documented limit; and extracting an archive entry with an old header time yields a recent file, so the walk's premise cannot silently break. Mutation-check each of the two conditions and the walk (own time only). Verify `go test ./...` and `make check` pass, including the existing sweep tests updated for the quiet period.
- [x] 1.2 Describe the behavior where users look: a line in the README troubleshooting about a shared home and the ten-minute quiet period, and a note in `go-dist help install`; both say that the protection assumes the clocks of the environments sharing the home roughly agree and that every go-dist using a shared home must be upgraded. Verify the README drift test and `go test ./...` pass.

## 2. Integration verification

- [x] 2.1 Push the feature branch and open a pull request targeting `master` with a `fix:` title. Verify all CI jobs pass and record the PR URL in the handoff. PR: https://github.com/ayeshLK/go-dist/pull/70
