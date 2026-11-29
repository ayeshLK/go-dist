## Context

See proposal.md. `sweep` (`sweep.go`) lists `tmp/` and removes entries whose name carries a pid for which `processAlive` is false; it does the same for `active.tmp-<pid>`, `go.tmp-<pid>`, and `go<version>.tmp-<pid>` links. It deliberately never used age for pid-carrying entries, so that a clock jump could not make a running command's files look old, and it used only a pid test to stay simple. Two facts break that: a pid from another PID namespace is invisible (`ESRCH`), and a pid can be reused.

## Goals / Non-Goals

**Goals:**
- Never remove files a live command, in any namespace, is still writing.
- Keep cleanup after `kill -9` or a power cut automatic.

**Non-Goals:**
- Making a home shared across machines (network file systems with several hosts) fully safe; the lock already assumes one kernel, and that stays documented.
- Changing scratch naming or adding host identity to names.

## Decisions

### Dead pid and quiet for ten minutes

An entry is swept only when `!alive(pid)` and its newest modification time, over the entry and everything inside it, is more than ten minutes before now. Both conditions are required, so a forward clock jump alone can never remove a live local command's files (its pid is alive), and a live foreign command is protected by its own writes: downloads and extractions touch files continuously, and the quiet period is long compared with the gaps between phases of one command.

Alternatives: a hostname or boot id in the scratch name (breaks the `<kind>-<pid>-<random>` parse from the end and needs a legacy path); documenting that sharing is unsupported (cheap, but a bind-mounted home is common). A longer period (an hour) was rejected as slowing cleanup without more safety; a shorter one risks a command that waits on the lock after downloading.

### The newest modification time of the tree

A directory's own modification time changes only when direct children are added, so `tmp/extract-*` can look idle while files are being written deep inside. The sweep walks the entry (without following links) and takes the newest modification time found, stopping early once it finds one inside the quiet period. For a temporary link it uses the link's own time (`Lstat`).

### The comment

`processAlive` documents that an invisible process is not known to be dead, and that the quiet period is what protects it. The false "safe direction" sentence is removed.

### Time source

The sweep already takes `now` from the store for tests; the quiet-period check uses it.

## Risks / Trade-offs

- [A killed command's leftovers survive up to ten minutes] → They live under `tmp/`, are never listed as installed versions, and the next command after the period removes them; disk use is bounded by one interrupted download.
- [A foreign command idle for more than ten minutes (waiting on the lock) loses its files] → The commands hold scratch only briefly outside downloads and extraction; the lock wait is bounded by another command's short step. If it still happens the command fails cleanly and a rerun succeeds.
- [Walking a large extraction tree is slow] → It stops at the first recent file, and a stale tree is about to be removed anyway.

## Migration Plan

None. The first sweep after upgrading applies the new rule to whatever is in `tmp/`.
