# Proposal

## Why

Switching the default replaces a symlink by writing `<link>.tmp-<pid>` next to it and renaming it into place: `active` in the config root, and `bin/go` and `bin/go<version>` in `bin/`. A kill (SIGKILL, power loss) between the write and the rename leaves that file behind. Nothing removes it except a later run that happens to have the same pid. It does not affect correctness, since `list` never sees it and the default is unchanged, but it clutters `bin/`, the directory users put on `PATH`. The sweep added for issue #14 only looks under `tmp/` and for legacy names, so it cannot reach these files. This is tracked in issue #39.

## What Changes

- The sweep also removes stale switch leftovers: symlinks named `active.tmp-<pid>` in the config root and `go.tmp-<pid>` or `go<version>.tmp-<pid>` in `bin/`, when the owning process no longer exists. It uses the same liveness rule as `tmp/` entries, so a running command's links are never touched.
- The match is strict (a symlink with exactly one of those names), so nothing else in `bin/` is ever removed.
- No change to when the sweep runs (`install`, `uninstall`, project-mode `install`; not `use` or `list`), so leftovers from a killed `use` are cleaned by the next of those commands.
- Out of scope: staging temp links under `tmp/` instead (a cross-directory rename could fail across filesystems), and sweeping from `use`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `distribution-management`: The requirement for interruption and concurrency safety gains scenarios for leftover links from a killed switch.

## Impact

- `sweep.go` (a link rule beside the existing two), `sweep_test.go`, and the README sentence on automatic cleanup. No new on-disk state and no change to link layout or commands.
