## Context

See proposal.md. `installedNames` in `list.go` returns every non-hidden directory under `versions/` that holds a `bin/go`, sorted newest first with non-version names last. Its callers are `list` (to print), `uninstall` (to choose the fallback default, which already skips non-version names), and `status`. `parseVersion` (from `harden-cli-inputs`) already decides what `install`, `use`, `uninstall`, and `exec` accept.

## Goals / Non-Goals

**Goals:**
- What go-dist shows is what go-dist can manage.
- One rule for "is this an installed version", used for arguments and for the directory listing.

**Non-Goals:**
- Deleting stray directories, or warning about them on every command. They are the user's.
- Letting `uninstall` accept an on-disk name that is not a version (the alternative considered below).

## Decisions

### Filter where the versions are read

`installedNames` skips a directory unless `isVersionName(name)` holds, in addition to its existing checks (a directory, not hidden, with `bin/go`). `isVersionName` is `parseVersion(name)` succeeding, so a name qualifies when it has the form of a version `install` accepts. The check is syntactic: it is about how a directory is named, not about its contents, which go-dist has never verified (a hand-made `versions/1.99.0` holding a `bin/go` still passes, and `use` would link it). What it removes is the one case no command can address by name. Putting the filter in the reader makes `list`, `status`, and the fallback default agree without each caller repeating it, and `sortNewestFirst` no longer needs its "names that are not versions go last" branch (it stays harmless for the one caller that might still pass odd names, and its tests are kept).

### Why not let `uninstall` accept on-disk names

Letting `uninstall` and `use` act on any name that exists on disk would keep the old behavior, but it ties go-dist's command surface to whatever someone placed in `versions/`, and `use` would then link a toolchain go-dist never verified. A stray directory has no checksum, no provenance, and no version, so go-dist leaving it alone is the safer rule. The cost is that the user deletes it by hand, and the uninstall error already says the name is not a valid version.

### What a stray directory does not break

- The default can point only at an installed version, so a stray directory is never chosen as a fallback default (already true).
- `exec` does not read `installedNames`; it checks `isInstalled` with a direct stat after `parseVersion`, so a stray name is refused because the argument is invalid, before anything on disk is looked at.
- After `uninstall` removes the last real version, "no managed Go distributions remain" is decided from the filtered reader, so strays do not count as remaining.
- A stray directory does not stop go-dist from creating a real version of a different name.

## Risks / Trade-offs

- [A user relied on listing or removing a hand-made directory] → go-dist never created such directories; the only affected case is a deliberate manual one, and the error for it is explicit.
- [A real version whose name `parseVersion` rejects becomes invisible] → `parseVersion` rejects only what `install` rejects today, so no version `install` can install now is hidden; a test lists a table of real historical names. The one exception is the 2012 `go1`, which `parseVersion` deliberately rejects (a minor is required): a `versions/1` created by an older go-dist would be treated as stray, would not be listed, and could not be removed by go-dist. That is accepted as extremely unlikely and is an explicit, expected case in the tests.
- [Leading zeros] → the shared pattern still accepts `01.025.0`, which would be listed as its own version. Tightening it is a separate change to the shared pattern and is not part of this one.
- [`1.26`-style names (never installable) created by hand] → treated as stray, consistent with `install` refusing them.
- [The filter does not make a listed version trustworthy] → it never claimed to; a hand-made `versions/1.99.0` with a `bin/go` is listed and usable, because go-dist has never verified directory contents, only how it came to be named.

## Migration Plan

None. Nothing stored changes; a stray directory simply stops appearing.
