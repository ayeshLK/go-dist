# Tasks

## 0. Implementation branch

- [x] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Staging and sweeping

- [x] 1.1 Move all scratch under `<root>/tmp/` with `<kind>-<pid>-<random>` names, and split `fetch` into a staging step (download and extract, no lock) and a commit step (rename into `versions/`), without changing behavior. Add tests that nothing is left in `tmp/` or the root after a successful install and after each failure point (download error, checksum mismatch, bad archive), and that `versions/` never holds scratch. Verify `go test ./...` passes.
- [x] 1.2 Add the sweep: remove a pid-named `tmp/` entry only when its owning pid no longer exists (treating `EPERM` as alive, and never using age for these), remove legacy `download-*`, `.install-*`, and `.uninstall-*` leftovers only when over 24 hours old, and run it first in `install`, `uninstall`, and project-mode `install`. Add tests with an injectable clock and a pid that does not exist: dead owner swept, live owner untouched even when its files look more than a day old, old legacy entries swept, young legacy entries kept, an already-vanished entry tolerated. Verify `go test ./...` passes.
- [x] 1.3 Make `uninstall` rename the removed version into `tmp/removed-<version>-<pid>-<random>`, and update the delete-failure error to name that path and say a later command removes it automatically. Add tests that the leftover is in `tmp/`, is not listed, is swept by the next sweep, and that the error text matches the spec. Verify `go test ./...` passes.

## 2. Interruption

- [x] 2.1 Give the store a context: build the archive request with it, check it between extraction entries, and have the install, uninstall, and project paths return its error so the cleanup runs. Add tests that cancelling during the download and during extraction returns a cancellation error promptly and leaves `tmp/` and `versions/` clean. Verify `go test ./...` passes.
- [x] 2.2 Handle SIGINT and SIGTERM in `main`: cancel the context, print `go-dist: interrupted`, and exit 130 or 143 (a second signal exits at once). Make the signal source injectable (a channel given to the handler) and add tests for the signal-to-exit-code mapping and for a delivered signal cancelling a running install and cleaning up, without ever signalling the test process. Make the commit and activation steps ignore the context, and make `uninstall`'s final delete check the context between entries and abandon the rest (the leftover stays in `tmp/` for the sweep); add tests that a signal during the commit step still completes the install and reports the real outcome with the signal's exit code, and that a signal during the final delete returns promptly and leaves only a swept-able `tmp/removed-*` entry. Verify `go test ./...` and `make check` pass.

## 3. Locking

- [x] 3.1 Add the advisory lock on `<root>/lock` (opened with `os.OpenFile` for close-on-exec, mode `0600`, with `tmp/` at `0700`; test that a child process does not inherit the descriptor) with `syscall.Flock`, acquired by polling every 100 ms, a notice after 2 seconds, a timeout after 60 seconds with the specified error, and context cancellation. Make the timings injectable. Add tests with two stores on the same root: the second waits and then proceeds, the notice is printed, the timeout error is returned, a closed holder frees the lock at once, and cancelling stops the wait. Verify `go test ./...` passes.
- [x] 3.2 Take the lock once per command at the outermost step, with internal activation (`use`, `ensureVersionedCommand`) and removal helpers running in lock-held form, in the commit step of `install` and project-mode `install` (re-checking installed state and reporting the existing already-installed outcome to the loser), in `use`, and around `uninstall`'s state changes, with the final delete outside the lock; `list` and `version` stay lock-free. Add tests with goroutines on two stores: concurrent installs of one version end with one intact installation and one already-installed report, concurrent `use` and `uninstall` of one version end with a valid default or none and no dangling link, `list` never blocks while the lock is held, and `install` and `uninstall`-with-fallback complete without the waiting notice or the timeout. Verify `go test ./...` and `make check` pass.

## 4. Documentation and smoke coverage

- [x] 4.1 Update the README to describe `tmp/`, the lock, interruption behavior and exit codes, the automatic sweep, and that an error naming a leftover is safe to delete. Verify the documented behavior against a real run.
- [x] 4.2 Extend `scripts/smoke.sh` to run two `install` commands for the same version at once, on `linux-amd64` only (like the `install latest` step) to bound the download volume, and assert that both exit successfully, one reports it as already installed, the version is installed once and works, and `tmp/` is empty afterwards; and, where timing allows, to interrupt an install mid-download with SIGTERM and assert nothing is left behind (skipping rather than failing if the download finishes first). Verify the script passes locally and in the CI smoke matrix.

## 5. Integration verification

- [x] 5.1 Push the feature branch and open a pull request targeting `master` with a `fix:` or `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
