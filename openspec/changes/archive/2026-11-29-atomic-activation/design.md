# Design

## Context

`use` replaces three symlinks one after another: `active` to `versions/X`, `bin/go` to `versions/X/bin/go`, and `bin/go<X>` to the same file. `install` and `uninstall` both activate through it. A failure between the steps leaves, for example, `active` naming the new version while `bin/go` still runs the old one; `list` and `go` then disagree. The specs and errors admit this ("may be partly changed"), and `uninstall` contains a repair path for it. See [the proposal](proposal.md) for the motivation and the delta spec for required behavior.

## Goals / Non-Goals

**Goals:** switching the default is one atomic step; the new layout cannot produce a mixed default; the misleading "partly changed" wording is removed.

**Non-Goals:** locking against concurrent commands, staging directories and the sweep (the second change for issue #14), and exposing tools other than `go` through `bin/`.

## Decisions

### Layout: one link carries the default

```
active  -> versions/X                 the only link a switch replaces
bin/go  -> ../active/bin/go           written once, never changes on a switch
bin/goX -> ../versions/X/bin/go       per version, independent of the default
```

All three links are relative to the directory that holds them, so the whole config directory stays valid if it is moved or reached through a different path (today all of them are absolute, so moving it breaks `go`). `bin/go` follows `active`; `bin/goX` deliberately does not, so a project's `toolchain` line can always find exactly version X. Verified with the local Go: `go version`, `go env GOROOT` (which reports the real path, since Go resolves symlinks when it finds its root), and `go run` all work through `bin/go -> ../active/bin/go -> versions/X`, and replacing `active` with `rename(2)` switches what `bin/go` runs without touching `bin/go`.

### `use` order: prepare, then swap last

For a version `X` that is installed: ensure `bin/goX` is the relative link to it (idempotent, harmless if left behind by a later failure); ensure `bin/go` is the link `../active/bin/go`; then replace `active` with one `rename(2)`. The existing `replaceSymlink` (create a temporary link, then rename it over the target) is the swap; `os.Rename` replaces the link itself, unlike a shell `mv` onto a link to a directory. From any state the current layout produces, everything before the swap is harmless on failure and the swap either happens or does not, so the default is always the old or the new version.

The `bin/go` step needs care when `bin/go` is **not** already the new link, which only an earlier layout can cause. Rewriting it first would change what `go` runs if the old link and `active` disagree, or break `go` outright if `active` is missing or dangling (a chain through a missing link does not resolve). So:

- `bin/go` missing: create the chain link first. `go` was already unavailable, so nothing can get worse.
- `bin/go` an old-layout link to a version, and `active` resolves to that same version: rewrite it first. It runs the same version before and after, so the rewrite is invisible.
- `bin/go` an old-layout link to a version, but `active` names a different version, is missing, or dangles: swap `active` first and rewrite `bin/go` afterwards, so a failure at the swap leaves `go` running what it ran before.

The guarantee is therefore: **all-or-nothing from every state the current layout can produce, and from a consistent earlier layout; an inconsistent earlier layout is repaired by the first successful activation.** If the deferred rewrite fails after a successful swap, the error says `active` now names X but its `go` command could not be updated, and that `go-dist use X` retries it. That exception exists only for machines that ran a development build.

### Error wording

`install` activation failure: `Go X was installed but could not be set as the default: <cause>; run 'go-dist use X' to retry`, with the default unchanged. `uninstall` fallback failure: `could not make Go Y the default, so Go X was not removed: <cause>; run 'go-dist uninstall X' to retry`. "May be partly changed" is dropped because it can no longer be true.

### `uninstall` changes

The repair of a default whose `bin/go` points at the removed version while `active` names another installed version is **kept**. The new layout cannot produce that state, but a machine that ran a development build can still have it, and the repair is one small branch that re-runs the activation (which also rewrites `bin/go` to the new layout). Its scenario is reworded to say the state comes from an earlier layout; a MODIFIED requirement has to carry every existing scenario anyway, and the behavior is still correct. Removing a default with a fallback is a single activation of the fallback, then removal. Removing the last version removes `active` and `bin/go` by name (`bin/go` would otherwise dangle). `bin/go<X>` and any `active` that names `X` are removed as before. A directory removal still renames to a hidden name first.

### Existing installs

A machine used with a development build has absolute links, and `bin/go` pointing directly at a version. The next command that **activates** a version (`use`, `install`, or `uninstall` of the default) rewrites them to the new layout. Commands that do not activate (`list`, `version`, project-mode `install`, and `uninstall` of a non-default version) leave `bin/go` alone, so it keeps its old target, and keeps working, until then. An absolute `bin/goX` that already points at the right version is rewritten to the relative form the next time something ensures it. No release has shipped, so nothing else needs migrating.

## Risks / Trade-offs

- A symlink chain adds one hop to every `go` invocation. → Negligible, and verified to work with Go's root discovery, `go run`, and `GOROOT` reporting.
- A tool that resolves `bin/go` itself would see the `active` indirection. → `go` resolves to the real toolchain path, as shown by `go env GOROOT`; the README states the layout.
- An old-layout `bin/go` left in place by a crash between old-style steps. → Any later activation rewrites it (in the order above so `go` never breaks), and it still points at a real version meanwhile.
- Relative links resolve against the directory holding them. → That is what makes the directory movable, and `pointsInto` already resolves relative targets.
