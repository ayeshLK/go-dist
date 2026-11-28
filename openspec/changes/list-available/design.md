# Design

## Context

`store.list` reads the directories under `versions/`, prints `* goX` or `  goX` per directory, and never touches the network. It sorts by directory name as text, so `1.9.2` follows `1.27.4`, and it prints any entry, including dot-prefixed `.install-*` staging directories left by an interrupted install (issue #14). The release list `install` already fetches (`go.dev/dl/?mode=json&include=all`, about 2.2 MB, 371 releases) has a `stable` flag per release; for one platform the stable set is 156 to 286 versions across about 12 minor lines. The request shares the HTTP client's 10-minute timeout with archive downloads (issue #20). See [the proposal](proposal.md) for the motivation and the delta spec for required behavior.

## Goals / Non-Goals

**Goals:** one command that answers "what do I have and what can I get"; output that stays readable when hundreds of versions exist; correct behavior offline and on a slow network.

**Non-Goals:** marking what the current project needs, a persistent cache, color or terminal-width detection, machine-readable output, and showing prereleases as available.

## Decisions

### Output format

Plain ASCII, two sections, separated by a blank line:

```
Installed
* go1.27.4 (latest)
  go1.25.0

Available (stable, not installed, for darwin/arm64)
  go1.27   1.27.3  1.27.2  1.27.1  1.27.0
  go1.26   1.26.11  1.26.10  1.26.9  1.26.8  1.26.7  1.26.6  1.26.5  1.26.4
           1.26.3  1.26.1  1.26.0
```

Installed lines keep today's shape (`*` or two spaces, then `go<version>`) so the default is still found by its marker. Available rows use bare patch numbers under a `go<major>.<minor>` label. A release with no minor component, such as the feed's `go1`, forms its own group labelled `go1`.

### The Installed section

Entries are the directories under `versions/` that do not start with a dot and whose `bin/go` exists. They are ordered by Go's own version ordering (the comparison built for project mode), newest first, with names that do not parse listed after the parsed ones alphabetically. An installed prerelease appears here whether or not the feed lists it. A version that is installed but no longer in the feed still appears here.

### The Available section

From the release list, keep releases that are stable, have an archive for the current OS and architecture (the same test `install` applies), and are not installed. Group by minor line, newest group first, patches newest first within a group. The newest stable release for the platform, as `install latest` would resolve it, gets ` (latest)` after its version wherever it appears, in Installed or Available. If nothing remains, the section says that every available stable release is installed.

### Wrapping without terminal detection

Rows wrap at a fixed 80 columns, because `go-dist` has no dependencies and a fixed width keeps output identical in pipes, logs, and tests. A row is the two-space indent, the label padded to the longest label, two spaces, then versions separated by two spaces; continuation lines are indented to the first version's column. A single version is never split.

### The remote half degrades, it never fails the command

`list` always asks for the release list, through the same per-process memoized fetch used by `install`. On any error (network, status, decode, or timeout) it prints the Installed section, writes `warning: could not fetch the available releases from go.dev: <reason>` to stderr, and exits 0, because the installed list is complete and correct without it. With nothing installed and no network, both the empty-installed message and the warning appear.

### A dedicated, shorter timeout for the release list

The release list is fetched with a 30-second deadline covering connection, headers, and body, applied to every use of the list (so `install`, `install latest`, and project mode benefit too). Archive downloads keep the long client timeout they need. This resolves issue #20. There is no on-disk cache: a roughly 2 MB download per `list` is acceptable for an interactive command, and a cache would add state to invalidate. It can be added later without changing the output.

### Callers that parse `list`

The smoke script reads `list` output with `grep -qx` on `* go<version>` lines. Installed lines keep their shape, but the `(latest)` suffix breaks exact-line matches for the newest version, and every call now downloads the feed. The smoke script is updated to match on the line prefix and to assert the sections.

## Risks / Trade-offs

- Every `list` makes a network call and downloads about 2.2 MB. → Bounded by the 30-second deadline, degraded gracefully, and the `list` that matters offline still prints Installed.
- Output changes shape for anyone parsing it. → The change lands before the first release, and Installed lines keep their format.
- The feed's shape could change. → A missing `stable` flag leaves nothing available, shown as the empty-state message rather than a wrong list, and a decode failure degrades like any other fetch failure.
- 80 columns may be narrower than the user's terminal. → Predictable output outweighs using the full width.
