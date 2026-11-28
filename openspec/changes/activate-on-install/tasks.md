# Tasks

## 0. Implementation branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Activate on install

- [ ] 1.1 In the store, make a fresh install activate through `use`, detect the previous default only if it is still an installed version, return a sentinel error for an already-installed version, and wrap an activation failure with the installed-but-default-may-be-partly-changed message. Add store unit tests for a fresh install becoming the default, the `go<ver>` command being created, a first install with no previous default, a dangling previous default, an unavailable version leaving the default unchanged, and an activation failure. Update the existing install test. Verify `go test ./...` passes.
- [ ] 1.2 In `main.go`, print the `Using Go X as the machine-wide default (was Y)` message and PATH guidance to stdout, turn the sentinel into a stderr warning that suggests `go-dist use <version>` with exit 0, and keep other errors non-zero. Add `run` tests for the stdout and stderr split, the exit codes, and the PATH guidance. Verify `go test ./...` and `make check` pass.
- [ ] 1.3 Update the README and help text: `install` also selects the default (stating prominently that this moves the machine-wide default), exit 0 on re-install does not imply the version is the default, and `use` switches between installed versions. Verify the documented output against a local release server or the smoke script.

## 2. Smoke coverage

- [ ] 2.1 Extend `scripts/smoke.sh` to assert that installing a version marks it as the default in `list` output, while keeping its explicit `use` steps for switching. Verify the script passes locally and in the CI smoke matrix and the release verification jobs.

## 3. Integration verification

- [ ] 3.1 Push the feature branch and open a pull request targeting `master` with a `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
