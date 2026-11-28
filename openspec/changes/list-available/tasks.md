# Tasks

## 0. Implementation branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Rendering the list

- [ ] 1.1 Build the Installed section: directories under `versions/` that are not dot-prefixed and contain `bin/go`, ordered newest first with Go's version ordering (unparseable names last, alphabetically), the default marked `*`, and `(latest)` on the newest stable release. Add tests for numeric ordering (`1.9.2` below `1.27.4`), skipped staging directories, an installed prerelease, the `(latest)` marker, and the empty message. Verify `go test ./...` passes.
- [ ] 1.2 Build the Available groups: stable releases with an archive for the platform that are not installed, grouped by minor line (a `go1` release forms its own group), newest group first and patches newest first, with `(latest)` on the newest stable release, and rows wrapped at 80 columns with continuation lines aligned under the first version. Add tests for each filter, grouping order, the `go1` entry, wrapping at the 80-column boundary, a single over-long version, and the all-installed message. Verify `go test ./...` passes.
- [ ] 1.3 Assemble the full output with the section headers, the blank-line separation, and the platform in the Available header, as pure functions over their inputs. Add golden-output tests for the mixed, nothing-installed, and offline-installed-only cases. Verify `go test ./...` passes.

## 2. Fetching and the command

- [ ] 2.1 Give the release-list request a 30-second deadline covering the whole request and body, shared by every use of the list, while archive downloads keep the long client timeout. Add tests with a stalled fake transport that the list fetch fails after the deadline (using a short deadline in tests) and that archive downloads are unaffected. Verify `go test ./...` passes and the release list is still requested once per run.
- [ ] 2.2 Wire the `list` command in `main.go`: fetch the release list, print Installed and Available, and on any fetch failure print Installed, write the `could not fetch the available releases` warning to stderr, and exit 0. Keep the usage error for extra arguments. Add command tests with the fake feed and with failing, slow, and malformed feeds. Verify `go test ./...` and `make check` pass.

## 3. Documentation and smoke coverage

- [ ] 3.1 Update the README and help text to describe the two sections, the `(latest)` marker, that `list` uses the network for the Available section, and that it degrades to Installed alone when go.dev cannot be reached. Verify the documented output against a smoke run.
- [ ] 3.2 Update `scripts/smoke.sh` to match `list` lines by prefix so the `(latest)` suffix does not break them, and assert that both section headers appear and that installed versions are not repeated under Available. Verify the script passes locally and in the CI smoke matrix.

## 4. Integration verification

- [ ] 4.1 Push the feature branch and open a pull request targeting `master` with a `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
