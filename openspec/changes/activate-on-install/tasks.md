# Tasks

## 0. Implementation branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Activate on install

- [ ] 1.1 Make `install` set the new version as the default using the same activation as `use`, report the previous default, return a sentinel for an already-installed version that `main.go` turns into a stderr warning with exit 0 and an unchanged default, and report an installed-but-not-active error when activation fails. Add unit tests for each spec scenario (fresh install becomes default, previous default named, unavailable version leaves default, already installed warns and exits 0, activation failure message) and update the existing install test. Verify `go test ./...` and `make check` pass.
- [ ] 1.2 Update the README and the help text so `install` is described as also selecting the default and `use` as the way to switch. Verify the documented commands produce the described output against a local release server or the smoke script.

## 2. Smoke coverage

- [ ] 2.1 Extend `scripts/smoke.sh` to assert that installing a version marks it as the default in `list` output, while keeping its explicit `use` steps for switching. Verify the script passes locally and in the CI smoke matrix and the release verification jobs.

## 3. Integration verification

- [ ] 3.1 Push the feature branch and open a pull request targeting `master` with a `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
