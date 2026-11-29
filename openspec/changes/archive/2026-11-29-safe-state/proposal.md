# Proposal

## Why

Interrupting `go-dist install` (Ctrl-C, SIGTERM, a killed terminal) leaves its scratch files behind: the process has no signal handling, so no cleanup runs. Measured: a SIGTERM during a download left a 22 MB partial archive in the config root, unhidden and never removed; extraction and `uninstall` leave hidden directories in `versions/`. Separately, nothing coordinates concurrent commands: two installs of one version both download and the loser fails with a cryptic rename error, and a `use` or `uninstall` can interleave with an install's activation. This is the second change for issue #14, after atomic activation.

## What Changes

- Commands handle SIGINT and SIGTERM: they cancel the download and extraction, clean up their scratch files, report `interrupted`, and exit with status 130 or 143.
- All scratch files move under `<root>/tmp/`, named with the owning process id: the downloaded archive, the extraction directory, and the directory `uninstall` renames away before deleting. `versions/` then holds only versions.
- Before `install`, `uninstall`, and project-mode `install` do anything, they remove stale scratch files: those whose owning process no longer exists, and legacy leftovers older than a day. A running command's files are never touched. This covers kills the signal handler cannot catch.
- Commands that change the installed state take an advisory lock (`<root>/lock`) around the short critical section only, never across the download. A command that finds the lock held prints `waiting for another go-dist command…` after 2 seconds, gives up after 60 seconds with a clear error, and stays interruptible. The lock is released by the kernel if its holder dies.
- Two `install` commands for the same version still both download, but the loser finds the version installed under the lock and reports it as already installed instead of failing. `use` and `uninstall`'s state changes also take the lock. `list` and `version` never wait.
- When deleting a removed version's files fails, the leftover now sits in `tmp/` and the error says a later command removes it automatically.
- Out of scope: a per-version download lock (two parallel installs of one version still download twice), Windows, and changing how releases are listed or chosen.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `distribution-management`: Adds a requirement for interruption and concurrency safety, and modifies the uninstall requirement's leftover scenario.

## Impact

- `store.go` (staging, commit under lock, context plumbing), `uninstall.go` (renames into `tmp/`, locking), `main.go` (signal handling and exit codes), a new lock and sweep file, unit tests including in-process concurrency, README, and the smoke script.
- On-disk: a new `<root>/tmp/` directory and `<root>/lock` file. Old `download-*` and `.install-*` leftovers from earlier builds are swept after a day.
