# Design

## Context

`store.install` fetches `go.dev/dl/?mode=json&include=all`, selects the archive for the platform with `selectArtifact`, downloads it, verifies the SHA-256, extracts it, and (since the activate-on-install change) makes it the default. The `release` struct keeps only `Version` and `Files`. The feed also carries a `stable` boolean per release: prereleases are marked `stable: false` and are interleaved by date with stable ones, and one stable entry has the odd version `go1`. See [the proposal](proposal.md) for the motivation and the delta spec for required behavior.

## Goals / Non-Goals

**Goals:** a one-command path to the current stable Go; the user always sees which version was resolved; resolution is correct even if the feed's ordering changes.

**Non-Goals:** `use latest`, minor aliases like `install 1.26`, listing remote versions, and choosing prereleases.

## Decisions

### Latest means the newest stable release for this platform

The `release` struct gains `Stable bool` (decoded from `stable`). `resolveLatest(releases, goos, goarch)` considers only releases with `Stable` set and an archive for the platform (the same test `selectArtifact` applies), so a stable release without a matching archive is skipped rather than chosen. A prerelease is never a candidate, however new. If the feed lacks the `stable` field entirely, nothing qualifies and the command fails with "no stable release available" rather than guessing, so a feed change fails closed.

### Compare versions numerically, not by list position

go.dev lists newest first today, but that is a convention. The resolver parses each candidate as up to three numeric components after the `go` prefix (`go1.27.4` is 1.27.4, `go1.21` is 1.21.0, `go1` is 1.0.0) and skips any version string that does not fit. It compares the three parsed integers in order (major, then minor, then patch), never the version strings as text: as text `1.9.2` would beat `1.27.4`, as numbers it does not. A tie, where two entries parse to the same triple (such as `go1.21` and `go1.21.0`), is broken deterministically in favor of the form with more components, so `1.21.0` wins over `1.21`; the feed does not list both today. The original version string (`1.27.4`, `1.21`) is what gets installed, so directory names match the upstream names.

### `latest` is resolved in the command layer, announced, then installed normally

`installCommand` recognizes the exact, case-sensitive argument `latest` before any version cleaning (`Latest` falls through as an ordinary, unavailable version) (`cleanVersion("latest")` would otherwise treat it as a real version). It resolves through the store, prints `Resolved latest to Go <version>` to stdout, and then calls the existing install path with the resolved version, so activation, the previous-default message, the already-installed warning (which names the resolved version), and PATH guidance are all unchanged and not reimplemented. `use` is untouched, so `use latest` fails with the existing not-installed error.

### Fetch the release list once per run

Resolving and installing both need the list, so the store memoizes the decoded list for the process. This avoids downloading the roughly megabyte-sized feed twice and keeps the resolved version and the downloaded archive consistent: the version is fixed at announcement time, even if a newer release appears moments later.

## Risks / Trade-offs

- A newest stable release could appear between announcement and download. → The version is fixed at announcement, and the download is verified against the same list.
- go.dev could change the feed shape. → Missing `stable` or unparseable versions leave no candidate, which is an explicit error and never a wrong install.
- The smoke test downloads whatever is newest, so it is not pinned, and a third toolchain adds a roughly 70 MB download per job. → The `install latest` step is opt-in (`SMOKE_LATEST=1`) and enabled only in the `linux-amd64` CI job, not in the other three platforms or in release verification. It asserts only the shape of the output and that the toolchain runs, and it captures the version resolved by the first run so a release published mid-run cannot fail the re-run check.
- The metadata fetch inherits the HTTP client's 10-minute timeout, so a hung feed makes `install latest` stall. → Out of scope; tracked as issue #20.
- Running `install latest` when the newest version is already installed warns and does not make it the default, consistent with the install contract. → The README states this next to the `latest` docs.
