# Tasks

## 0. Implementation branch

- [x] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Resolve and install latest

- [x] 1.1 Add `Stable` to the `release` struct and a `resolveLatest(releases, goos, goarch)` that considers only stable releases with a platform archive and picks the highest numeric `major.minor.patch`, skipping unparseable versions. Add unit tests for a prerelease newer than the newest stable, an unordered list, a pair whose text order and numeric order disagree (`1.9.2` and `1.27.4`), `go1` and `1.21`-style versions, the `1.21`/`1.21.0` tie-break, the newest stable release lacking a platform archive while an older one has it, and a list with no stable release. Verify `go test ./...` passes.
- [x] 1.2 Memoize the release list in the store and add a `latest` lookup that uses it. Add tests with the fake release server for resolving the newest stable version, the already-installed-latest outcome, `Latest` (capitalized) being rejected as an unavailable version, a missing stable release leaving the default unchanged, and an unavailable release list leaving the default unchanged. Verify `go test ./...` passes and the release list is requested once per install.
- [x] 1.3 Recognize `latest` in `installCommand` before version cleaning, print `Resolved latest to Go <version>` to stdout before downloading, and reuse the normal install path. Verify with `run` tests that the announcement precedes the install output, that the already-installed warning names the resolved version, and that `use latest` reports no version named `latest` is installed.

## 2. Documentation and smoke coverage

- [x] 2.1 Update the README and help text to describe `install latest`, its stable-only meaning, that the keyword is case-sensitive, and that running it when the newest version is already installed warns and does not make it the default. Verify the documented output against the smoke run.
- [x] 2.2 Extend `scripts/smoke.sh` with an opt-in final step (`SMOKE_LATEST=1`) that asserts the `Resolved latest to Go <version>` line, that `list` marks a default, and that `go version` runs, and that re-running `install latest` warns and exits 0 for the version the first run resolved (tolerating a newer release published mid-run). Enable it only in the `linux-amd64` CI job. Verify the script passes locally with and without the flag and in the CI smoke matrix.

## 3. Integration verification

- [x] 3.1 Push the feature branch and open a pull request targeting `master` with a `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
