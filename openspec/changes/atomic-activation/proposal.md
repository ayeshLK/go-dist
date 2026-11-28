# Proposal

## Why

Switching the default is three separate link updates (`active`, `bin/go`, `bin/go<version>`), so a failure partway leaves a default that is neither the old version nor the new one. That is why the install and uninstall behavior carries "the default may be partly changed" wording and why `uninstall` has a repair path for a default whose `go` command disagrees with `active`. Making the switch a single atomic step means that state can no longer arise (issue #14, first of two changes).

## What Changes

- `bin/go` becomes a link to `../active/bin/go`, written once. Switching the default is then one atomic rename of the `active` link, so the default is always either the old version or the new one.
- All links become relative to the directory that holds them (`active -> versions/X`, `bin/goX -> ../versions/X/bin/go`), so the config directory can be moved, which breaks `go` today.
- `go-dist use` makes sure the version's `go<version>` command exists, makes sure `bin/go` has the expected target, and swaps `active` last. A failure before the swap leaves the old default untouched. A `bin/go` left pointing straight at a version by an earlier layout is rewritten in an order that never breaks `go`, and the all-or-nothing guarantee holds from every state the new layout produces and from a consistent earlier layout.
- The `install` and `uninstall` error wording drops "the default may be partly changed": a failed activation leaves the default unchanged and says how to retry.
- With the new layout `active` and `bin/go` cannot disagree, so no new state needs repairing. `uninstall` keeps its repair of such a state, now only for a machine whose links were left by an earlier layout, and a scenario says so. Removing the last version removes both `active` and `bin/go`.
- No release has shipped, so no migration is needed beyond `use` rewriting an old-layout `bin/go`.
- Out of scope: the advisory lock, staging under a separate directory, and the stale-entry sweep, which are the second change for issue #14.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `distribution-management`: The install, select-default, and uninstall requirements change: activation failures leave the default unchanged, switching is all-or-nothing, and the repair scenario now describes an earlier layout.

## Impact

- `store.go` (`use`), `uninstall.go` (the last-version cleanup and the error wording), error messages, unit tests, the README's description of the `bin/go` link, and the smoke script.
- The on-disk layout changes: `bin/go` goes from a link to the version to a link through `active`, and all links become relative. Go resolves its root through the chain, which was verified with the local Go.
