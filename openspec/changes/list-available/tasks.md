# Tasks

## 0. Implementation branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Rendering the list

- [ ] 1.1 Build the Installed section: directories under `versions/` that are not dot-prefixed and contain `bin/go`, ordered newest first with Go's version ordering (unparseable names last, alphabetically), the default marked `*`, and `(latest)` on the newest stable release. Add tests for numeric ordering (`1.9.2` below `1.27.4`), skipped staging directories, an installed prerelease, an installed version missing from the feed, unrecognized names listed last alphabetically, the `(latest)` marker (and its absence without a feed), and the empty message. Verify `go test ./...` passes.
- [ ] 1.2 Build the Available groups: stable releases with an archive for the platform that are not installed, grouped by minor line (a `go1` release forms its own group), newest group first and patches newest first, with `(latest)` on the newest stable release, and rows wrapped at 80 columns with continuation lines aligned under the first version. Show patch-less releases (`1.20`) as written, last in their group, with the label column padded to the longest label so every row lines up. Add tests for each filter, grouping order, a patch-less release in a mixed group (`1.20.14` through `1.20.1` then `1.20`), the `go1` group rule, label alignment, wrapping at the 80-column boundary, a single over-long version, the all-installed message, and the no-stable-release message. Verify `go test ./...` passes.
- [ ] 1.3 Assemble the full output with the section headers, the blank-line separation, and the platform in the Available header, as pure functions over their inputs. Add golden-output tests for the mixed, nothing-installed, offline-installed-only, and nothing-installed-offline cases. Verify `go test ./...` passes.

## 2. Fetching and the command

- [ ] 2.1 Set transport limits on the default client (connection and TLS handshake 10 seconds, response headers 15 seconds, on a clone of the default transport so proxy settings still apply) and give the release-list request a caller-dependent total deadline: 30 seconds for `list` and 2 minutes for `install`, `install latest`, and project mode, while archive downloads keep the long client timeout. Add tests with stalled fake transports (stuck connection, stuck headers, a body that stops arriving, with short limits in tests) that the list fetch fails promptly, that the install paths use the longer deadline, and that archive downloads are unaffected. Verify `go test ./...` passes and the release list is still requested once per run.
- [ ] 2.2 Wire the `list` command in `main.go`: fetch the release list, print Installed and Available, and on any fetch failure print Installed, write the `could not fetch the available releases` warning to stderr, and exit 0. Keep the usage error for extra arguments. Add command tests with the fake feed and with failing, slow, and malformed feeds, including that no `(latest)` marker is printed offline. Verify `go test ./...` and `make check` pass.

## 3. Documentation and smoke coverage

- [ ] 3.1 Update the README and help text to describe the two sections, the `(latest)` marker, that `list` uses the network for the Available section, and that it degrades to Installed alone when go.dev cannot be reached. Verify the documented output against a smoke run.
- [ ] 3.2 Update `scripts/smoke.sh` to match `list` lines by prefix so the `(latest)` suffix does not break them, assert once that both section headers appear and that installed versions are not repeated under Available, and keep `list` calls to a minimum by checking the default through the `go version` assertions where a list assertion is not the point. Verify the script passes locally and in the CI smoke matrix.

## 4. Integration verification

- [ ] 4.1 Push the feature branch and open a pull request targeting `master` with a `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
