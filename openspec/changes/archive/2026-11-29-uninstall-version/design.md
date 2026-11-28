# Design

## Context

A version `X` lives in `versions/X/`. `use` and `install` also write `bin/goX`, and when `X` is the default, `active` and `bin/go`, all symlinks into `versions/X`. `list` reads `versions/` (skipping hidden names). Project mode creates only `bin/goX`. Issue #14 tracks interrupted installs leaving staging directories. See [the proposal](proposal.md) for the motivation and the delta spec for required behavior.

## Goals / Non-Goals

**Goals:** remove a version completely and safely; never leave a dangling `go`; behave predictably when the version is the default.

**Non-Goals:** removing several versions at once, bulk pruning, a confirmation prompt, reporting space freed, and warning about projects that still need the version (`go-dist` cannot see them; Go falls back to its own download or fails under `GOTOOLCHAIN=path`).

## Decisions

### One version, no flags, no prompt

`go-dist uninstall <version>` takes exactly one argument; anything else is a usage error (`usage: go-dist uninstall <version>`), reported before anything is touched. There is no confirmation prompt: the user typed the exact version, the CLI has no interactive prompts elsewhere, and the toolchain can be fetched again. `latest` is not a keyword here, so it is treated as a name that is not installed.

### What counts as a valid target

The name goes through the existing version cleaning (no path separators, no `..`), and a name that starts with a dot is also rejected, because cleaning alone would accept `.install-123` or `.uninstall-123` and `uninstall` must never remove staging or leftover directories. The name does not have to be a Go version: a directory `list` shows, such as `weird` (it has a `bin/go`), can be removed, because otherwise the only way to remove something `list` shows would be by hand. Such a name is never chosen as a fallback default.

The target must be a real directory directly under `versions/`, not a symlink. A directory containing `bin/go` is an installed version, the same test `list` and `install` use. A directory without `bin/go` is an **incomplete installation** (left by a failed rename or edited by hand): `list` does not show it and `install` would fail on it, so `uninstall` is the supported way out, removes it, and says so (`Removed incomplete Go X`). A name with no directory at all is the not-installed case.

### Not installed is a warning

`warning: Go X is not installed; nothing to remove` on stderr, exit 0, nothing changed. This mirrors `install` of an installed version, so cleanup scripts converge on the desired state; the warning still surfaces typos.

### Links: remove what points at the removed version

After a successful uninstall nothing may point into the removed directory. The command removes `bin/goX` and any of `active` and `bin/go` whose target is inside `versions/X`, comparing link targets rather than assuming `use` ran cleanly. Links of other versions are never touched, with one repair: if that leaves `active` naming a different installed version `Y` but `bin/go` missing or pointing elsewhere (for example `active` was `1.26.2` while `bin/go` pointed at the removed `1.25.0`), the command activates `Y` again with the same code `use` runs, so `active`, `bin/go`, and `bin/goY` agree and `go` works. Without that, removing the stray link would leave a default with no `go` command.

### Default handling: switch first, then remove

When the removed version is the default (`active` names it), the new default is chosen and activated **before** anything is deleted, using the same `use` code, so `go` is never left dangling and a failure to activate leaves everything as it was:

1. Candidates are the other installed versions that parse as Go versions (names that are not versions are never defaults). Take the newest **stable** one by Go's version ordering (numeric, so `1.9.2` is older than `1.27.4`); if there is none, the newest prerelease; if there is none, no fallback.
2. With a fallback: activate it, then continue. If activation fails, stop with an error and remove nothing. Activation updates three links one after another (issue #14), so a failure midway can leave the default partly switched; the error says so and that re-running `uninstall`, or `go-dist use`, repairs it.
3. With no fallback: remove `active` and `bin/go`, which restores the machine to its state before `go-dist` installed any Go; a `go` on the user's `PATH`, if any, is used again.

This ordering replaces the earlier idea of removing first and repairing the default afterwards, which could leave a window with no working `go`.

### Interruption-safe removal

After the links are handled, `versions/X` is renamed to a hidden name (`.uninstall-<X>-<pid>`) and then deleted. `list` skips hidden names, so an interruption between the rename and the delete leaves an invisible leftover rather than a half-deleted toolchain that looks installed. If the delete itself fails, the command exits with an error that names the leftover path and says it is safe to delete by hand; the default is valid in every state. Leftover directories are the same kind of debris issue #14 proposes sweeping; this change does not add the sweep, and the README says leftovers are safe to delete.

### Output

Non-default: `Removed Go X`; an incomplete installation: `Removed incomplete Go X`. Default with a fallback: `Removed Go X` then `Using Go Y as the machine-wide default (was X)`, the same line `install` and `use` print. Last version: `Removed Go X` then `No managed Go distributions remain; no default is set`. Messages go to stdout, the not-installed warning to stderr.

## Risks / Trade-offs

- Switching the default silently could surprise someone who removed a version without thinking about it. → The output always names the new default, and `go-dist use` restores any choice; the user chose this behavior over refusing.
- A failure after the switch (rename or delete) leaves the default switched while the old version may still be present. → The default is valid in every state, the error says what failed, and re-running `uninstall` finishes the job.
- Removing the version a project's `toolchain` line needs sends Go to its own download, or makes it fail under `GOTOOLCHAIN=path`. → Out of scope; `go-dist install` in the project restores it, and the README says so under `uninstall` so a confused report is avoided.
- Hidden `.uninstall-*` leftovers accumulate when a delete fails, until a sweep exists. → The failure message and the README say they are safe to delete.
