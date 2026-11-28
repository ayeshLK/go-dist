# Design

## Context

`use` replaces three symlinks one after another: `active` to `versions/X`, `bin/go` to `versions/X/bin/go`, and `bin/go<X>` to the same file. `install` and `uninstall` both activate through it. A failure between the steps leaves, for example, `active` naming the new version while `bin/go` still runs the old one; `list` and `go` then disagree. The specs and errors admit this ("may be partly changed"), and `uninstall` contains a repair path for it. See [the proposal](proposal.md) for the motivation and the delta spec for required behavior.

## Goals / Non-Goals

**Goals:** switching the default is one atomic step; the new layout cannot produce a mixed default; the misleading "partly changed" wording is removed.

**Non-Goals:** locking against concurrent commands, staging directories and the sweep (the second change for issue #14), and exposing tools other than `go` through `bin/`.

## Decisions

### Layout: one link carries the default

```
active  -> <root>/versions/X          the only link a switch replaces
bin/go  -> ../active/bin/go           written once, never changes on a switch
bin/goX -> <root>/versions/X/bin/go   per version, independent of the default
```

`bin/go` is relative, so the config directory stays valid if it is moved. Verified with the local Go: `go version`, `go env GOROOT` (which reports the real path, since Go resolves symlinks when it finds its root), and `go run` all work through `bin/go -> ../active/bin/go -> versions/X`, and replacing `active` with `rename(2)` switches what `bin/go` runs without touching `bin/go`.

### `use` order: prepare, then swap last

For a version `X` that is installed: ensure `bin/goX` points at it (idempotent, harmless if left behind by a later failure); ensure `bin/go` is the link `../active/bin/go`, replacing a `bin/go` that points elsewhere (an old-layout link straight at a version resolves to the same version as `active` at that moment, so the replacement changes nothing observable); then replace `active` with one `rename(2)`. Everything before the swap is harmless on failure, and the swap either happens or does not, so the default is always the old or the new version. The existing `replaceSymlink` (create a temporary link, then rename it over the target) is the swap; `os.Rename` replaces the link itself, unlike a shell `mv` onto a link to a directory.

### Error wording

`install` activation failure: `Go X was installed but could not be set as the default: <cause>; run 'go-dist use X' to retry`, with the default unchanged. `uninstall` fallback failure: `could not make Go Y the default, so Go X was not removed: <cause>; run 'go-dist uninstall X' to retry`. "May be partly changed" is dropped because it can no longer be true.

### `uninstall` changes

The repair of a default whose `bin/go` points at the removed version while `active` names another installed version is **kept**. The new layout cannot produce that state, but a machine that ran a development build can still have it, and the repair is one small branch that re-runs the activation (which also rewrites `bin/go` to the new layout). Its scenario is reworded to say the state comes from an earlier layout; a MODIFIED requirement has to carry every existing scenario anyway, and the behavior is still correct. Removing a default with a fallback is a single activation of the fallback, then removal. Removing the last version removes `active` and `bin/go` by name (`bin/go` would otherwise dangle). `bin/go<X>` and any `active` that names `X` are removed as before. A directory removal still renames to a hidden name first.

### Existing installs

A machine used with a development build has `bin/go` pointing directly at a version. The next `use`, `install`, or `uninstall` that activates rewrites it. Until then it keeps working, because it still points at a real version. No release has shipped, so nothing else needs migrating.

## Risks / Trade-offs

- A symlink chain adds one hop to every `go` invocation. → Negligible, and verified to work with Go's root discovery, `go run`, and `GOROOT` reporting.
- A tool that resolves `bin/go` itself would see the `active` indirection. → `go` resolves to the real toolchain path, as shown by `go env GOROOT`; the README states the layout.
- An old-layout `bin/go` left in place by a crash between old-style steps. → Any later activation rewrites it, and it still points at a real version meanwhile.
