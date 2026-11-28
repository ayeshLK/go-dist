# Tasks

## 0. Implementation branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Staging and sweeping

- [ ] 1.1 Move all scratch under `<root>/tmp/` with `<kind>-<pid>-<random>` names, and split `fetch` into a staging step (download and extract, no lock) and a commit step (rename into `versions/`), without changing behavior. Add tests that nothing is left in `tmp/` or the root after a successful install and after each failure point (download error, checksum mismatch, bad archive), and that `versions/` never holds scratch. Verify `go test ./...` passes.
- [ ] 1.2 Add the sweep: remove a pid-named `tmp/` entry only when its owning pid no longer exists (treating `EPERM` as alive, and never using age for these), remove legacy `download-*`, `.install-*`, and `.uninstall-*` leftovers only when over 24 hours old, and run it first in `install`, `uninstall`, and project-mode `install`. Add tests with an injectable clock and a pid that does not exist: dead owner swept, live owner untouched even when its files look more than a day old, old legacy entries swept, young legacy entries kept, an already-vanished entry tolerated. Verify `go test ./...` passes.
- [ ] 1.3 Make `uninstall` rename the removed version into `tmp/removed-<version>-<pid>-<random>`, and update the delete-failure error to name that path and say a later command removes it automatically. Add tests that the leftover is in `tmp/`, is not listed, is swept by the next sweep, and that the error text matches the spec. Verify `go test ./...` passes.

## 2. Interruption

- [ ] 2.1 Give the store a context: build the archive request with it, check it between extraction entries, and have the install, uninstall, and project paths return its error so the cleanup runs. Add tests that cancelling during the download and during extraction returns a cancellation error promptly and leaves `tmp/` and `versions/` clean. Verify `go test ./...` passes.
- [ ] 2.2 Handle SIGINT and SIGTERM in `main`: cancel the context, print `go-dist: interrupted`, and exit 130 or 143 (a second signal exits at once). Add tests for the signal-to-exit-code mapping and an in-process test that signalling the test process cancels a running install and cleans up. Verify `go test ./...` and `make check` pass.

## 3. Locking

- [ ] 3.1 Add the advisory lock on `<root>/lock` with `flock`, acquired by polling every 100 ms, a notice after 2 seconds, a timeout after 60 seconds with the specified error, and context cancellation. Make the timings injectable. Add tests with two stores on the same root: the second waits and then proceeds, the notice is printed, the timeout error is returned, a closed holder frees the lock at once, and cancelling stops the wait. Verify `go test ./...` passes.
- [ ] 3.2 Take the lock in the commit step of `install` and project-mode `install` (re-checking installed state and reporting the existing already-installed outcome to the loser), in `use`, and around `uninstall`'s state changes, with the final delete outside the lock; `list` and `version` stay lock-free. Add tests with goroutines on two stores: concurrent installs of one version end with one intact installation and one already-installed report, concurrent `use` and `uninstall` of one version end with a valid default or none and no dangling link, and `list` never blocks while the lock is held. Verify `go test ./...` and `make check` pass.

## 4. Documentation and smoke coverage

- [ ] 4.1 Update the README to describe `tmp/`, the lock, interruption behavior and exit codes, the automatic sweep, and that an error naming a leftover is safe to delete. Verify the documented behavior against a real run.
- [ ] 4.2 Extend `scripts/smoke.sh` to run two `install` commands for the same version at once and assert that both exit successfully, one reports it as already installed, the version is installed once and works, and `tmp/` is empty afterwards; and, where timing allows, to interrupt an install mid-download with SIGTERM and assert nothing is left behind. Verify the script passes locally and in the CI smoke matrix.

## 5. Integration verification

- [ ] 5.1 Push the feature branch and open a pull request targeting `master` with a `fix:` or `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
