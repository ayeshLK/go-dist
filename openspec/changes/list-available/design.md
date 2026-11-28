# Design

## Context

`store.list` reads the directories under `versions/`, prints `* goX` or `  goX` per directory, and never touches the network. It sorts by directory name as text, so `1.9.2` follows `1.27.4`, and it prints any entry, including dot-prefixed `.install-*` staging directories left by an interrupted install (issue #14). The release list `install` already fetches (`go.dev/dl/?mode=json&include=all`, about 2.2 MB, 371 releases) has a `stable` flag per release; for one platform the stable set is 156 versions in 12 minor lines (darwin/arm64) to 286 versions in 26 minor lines (linux/amd64), so the longest output is roughly 60 lines. About 5 stable releases per platform (18 on linux/amd64) are older `go1.N` releases with a minor but **no patch** component, such as `go1.20`; they live in the same minor groups as their patch releases. The request shares the HTTP client's 10-minute timeout with archive downloads (issue #20). See [the proposal](proposal.md) for the motivation and the delta spec for required behavior.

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

Installed lines keep today's shape (`*` or two spaces, then `go<version>`) so the default is still found by its marker. Available rows use bare version tokens under a `go<major>.<minor>` label, with the label column padded to the longest label across all groups so every row's versions start in the same column.

A release with no patch component keeps its full token as written: `go1.20` appears as `1.20`, last in its group, because Go orders `1.20` below `1.20.1`:

```
  go1.20   1.20.14  1.20.13  ...  1.20.2  1.20.1  1.20
```

A release with no minor component at all (the feed's `go1`, which has no stable archive today) would form its own group labelled `go1`, by the same rule.

### The Installed section

Entries are the directories under `versions/` that do not start with a dot and whose `bin/go` exists. They are ordered by Go's own version ordering (the comparison built for project mode), newest first, with names that do not parse listed after the parsed ones alphabetically. An installed prerelease appears here whether or not the feed lists it. A version that is installed but no longer in the feed still appears here, because the section reads the disk, not the feed. Offline there is no `(latest)` marker anywhere, because it is derived from the feed.

### The Available section

From the release list, keep releases that are stable, have an archive for the current OS and architecture (the same test `install` applies), and are not installed. Group by minor line, newest group first, patches newest first within a group. The newest stable release for the platform, as `install latest` would resolve it, gets ` (latest)` after its version wherever it appears, in Installed or Available. If every stable release for the platform is installed the section says so; if the feed has no stable release with an archive for the platform at all (for example a feed without the `stable` flag) it says that none are available. The two cases are different messages.

### Wrapping without terminal detection

Rows wrap at a fixed 80 columns, because `go-dist` has no dependencies and a fixed width keeps output identical in pipes, logs, and tests. A row is the two-space indent, the label padded to the longest label, two spaces, then versions separated by two spaces; continuation lines are indented to the first version's column. A single version is never split.

### The remote half degrades, it never fails the command

`list` always asks for the release list, through the same per-process memoized fetch used by `install`. On any error (network, status, a malformed body that fails to decode, or timeout) it prints the Installed section, writes `warning: could not fetch the available releases from go.dev: <reason>` to stderr, and exits 0, because the installed list is complete and correct without it. With nothing installed and no network, both the empty-installed message and the warning appear.

### `--offline` skips the fetch

`go-dist list --offline` makes no network request and prints only the Installed section: same header, same lines, with no Available section, no `(latest)` marker (it comes from the feed), and no warning, because skipping the network on purpose is not a failure. It exits 0. The name states why the flag exists. The flag is not called `--installed` because it describes the circumstance and the contract (no network), not the output, and it leaves room for `list` to gain other sections later without the flag's meaning drifting. Arguments are parsed with the standard flag set, so an unknown option or a positional argument is a usage error (`usage: go-dist list [--offline]`).

The default path still degrades rather than fails, and its warning points at the escape hatch: `warning: could not fetch the available releases from go.dev: <reason> (use --offline to skip this)`. A dead network also fails at the connection limits below, rather than waiting for the full deadline.

### Timeouts: fail fast on a dead network, but do not break slow links

Two kinds of limit, both applying only to the release-list request. First, transport limits on the default client (connection 10 seconds, TLS handshake 10 seconds, response headers 15 seconds), set on a clone of the default transport so proxy settings still apply. They make a blackholed or captive-portal network fail within seconds for every command, which is what issue #20 complains about, without limiting a slow but working body. Second, a total deadline that depends on the caller: 30 seconds for `list`, so an interactive command degrades promptly, and 2 minutes for `install`, `install latest`, and project mode, which previously tolerated up to 10 minutes and must not regress on slow links (a 2.3 MB body needs only about 19 KB/s to fit, against about 76 KB/s for 30 seconds). Archive downloads keep the long client timeout they need. This resolves issue #20. The feed took about 2 to 5 seconds in practice. There is no on-disk cache: a roughly 2 MB download per `list` is acceptable for an interactive command, and a cache would add state to invalidate. It can be added later without changing the output.

### Callers that parse `list`

The smoke script reads `list` output with `grep -qx` on `* go<version>` lines. Without `--offline`, every call would download the feed across four platform jobs, and the `(latest)` suffix would break exact-line matches for the newest version. The smoke script therefore uses `list --offline` for its installed-version assertions, whose lines keep today's exact shape, and makes one full `list` call to assert the section headers and that installed versions are not repeated under Available.

## Risks / Trade-offs

- A plain `list` makes a network call and downloads about 2.2 MB. → `list --offline` skips it; otherwise a dead network fails within about 10 to 15 seconds, the total is bounded at 30 seconds, and Installed still prints with a warning that names the flag.
- Slow but working links could fail `install` under a short total deadline. → Only `list` gets the 30-second total; the install paths get 2 minutes and fast-failing transport limits.
- Output changes shape for anyone parsing it. → The change lands before the first release, and Installed lines keep their format.
- The feed's shape could change. → A missing `stable` flag leaves nothing available, shown as the empty-state message rather than a wrong list, and a decode failure degrades like any other fetch failure.
- A patch-less release such as `1.20` looks like its own group label. → It is always the last token in the row, under the `go1.20` label, and sorts last by Go's ordering.
- 80 columns may be narrower than the user's terminal. → Predictable output outweighs using the full width.
