# Proposal

## Why

`go-dist list` shows only what is installed. To find out what else can be installed, a user has to leave the tool and read go.dev, then guess an exact version for `go-dist install`. The release feed `install` already uses lists every version, so `list` can answer both questions: what I have, and what I can get.

## What Changes

- `go-dist list` shows two separated sections: **Installed** (the managed versions, with the machine-wide default marked) and **Available**, the stable releases for this platform that are not installed, grouped by minor line (`go1.27`, `go1.26`, …) with every release, newest first (including older patch-less releases such as `1.20`, last in their group), wrapped to 80 columns.
- The newest stable release is marked `(latest)`, matching what `go-dist install latest` would pick.
- Only stable releases that have an archive for the current OS and architecture appear, so everything listed can be installed. Prereleases are not listed as available, though an installed prerelease still appears under Installed.
- The remote half is fetched by default. If go.dev cannot be reached or is too slow, `list` still prints the Installed section, notes the problem on stderr, and exits successfully.
- `go-dist list --offline` skips the network entirely and prints only the Installed section, for working without a connection and for scripts that want a fast, stable output. The degraded warning mentions the flag.
- The release-list request no longer inherits the 10-minute limit meant for archive downloads: transport limits (connection, TLS, response headers) make a dead network fail within seconds for every command, `list` gives up after 30 seconds in total, and `install` paths allow 2 minutes so slow links keep working. This resolves issue #20.
- Installed versions are ordered numerically, newest first, so `1.9.2` no longer sorts after `1.27.4`, and half-finished staging directories (dot-prefixed) are not listed as versions.
- **BREAKING** (before the first release, so no user is affected): the output gains section headers, and `list` now needs the network for its second half.
- Out of scope: marking the versions the current project needs, a local cache of the release list, color, and machine-readable output.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `distribution-management`: The "List installed distributions" requirement is renamed and rewritten to cover available releases, ordering, filtering, and the offline behavior.

## Impact

- `store.go` (listing and the release-list timeout), `main.go` (the `list` command and its `--offline` flag), unit tests, README, help text, and the smoke script, which parses `list` output.
- `go-dist list` output changes; `go-dist install`, `use`, and `version` are unchanged apart from the shorter release-list timeout.
