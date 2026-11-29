# Design

## Context

`replaceSymlink` makes a link switch atomic by creating `<link>.tmp-<pid>` beside the link and renaming it over it. It has three callers: `use` (for `active` in the root and `bin/go`) and `ensureVersionedCommand` (for `bin/go<version>`). A kill between the symlink and the rename leaves the temporary link; only a later run with the same pid removes it, because the function starts with `os.Remove` of its own temp name. The sweep (see the archived `safe-state` change) removes pid-named entries under `tmp/` and legacy names by age, and cannot see these. See [the proposal](proposal.md).

## Goals / Non-Goals

**Goals:** stale temporary links are removed automatically, a live command's links never are, and nothing else in `bin/` or the root is ever removed.

**Non-Goals:** changing where temporary links are created, sweeping from `use` or `list`, and changing link layout.

## Decisions

### Keep creating the temporary link beside the real one

Creating it under `tmp/` would let the existing sweep cover it, but the final rename would then cross directories and fail with `EXDEV` if `bin/` (or the root) is a symlink to another filesystem. A rename within one directory is always atomic and on one filesystem, which the atomic-activation design relies on. The cost is one more rule in the sweep, which is cheaper than a possible broken `use`.

### A strict match, using the same liveness rule

The sweep adds a link rule. It lists the config root and `bin/` and removes an entry only if all of these hold:

- It is a symlink (checked with `Lstat`, so a dangling one still matches). A regular file or directory with a matching name is never removed.
- Its name is `<base>.tmp-<pid>` where `<pid>` is all digits and `<base>` is exactly `active` (root only), `go`, or `go` followed by a digit (the versioned commands, for example `go1.26.2`) (`bin/` only). The digit rule keeps it off unrelated names that merely start with `go`.
- The pid no longer exists, by the same check and the same injectable function the `tmp/` rule uses (`EPERM` counts as alive).

`ownerPid` cannot be reused: it parses `<kind>-<pid>-<random>` and these names are `<base>.tmp-<pid>`, so the link rule has its own small parse of the suffix after the last `.tmp-`.

### Same timing, no lock

The rule runs inside the existing sweep, so it runs first in `install`, `uninstall`, and project-mode `install`, takes no lock, and ignores every error. It cannot race with a live switch: a live command's temp name carries its own, living pid, and the sweep skips it. A reused pid only makes the sweep skip a stale link, and `replaceSymlink` removes its own stale name when that pid next switches.

A killed `use` is the usual producer, and `use` does not sweep, so its leftover waits for the next `install` or `uninstall`. That is acceptable because the leftover is harmless until then.

## Risks / Trade-offs

- A bad match could delete a user's file in `bin/`. → Symlinks only, exact base names, digits-only suffix, dead owner required, and tests for each non-match.
- Cleanup of a killed `use` is eventual, not immediate. → Accepted; the leftover has no effect on behavior.
- A reused pid keeps a stale link until that pid exits. → Harmless clutter, removed once the pid is free.
