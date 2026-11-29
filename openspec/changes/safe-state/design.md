# Design

## Context

Today `install` checks whether the version is installed, then downloads to `<root>/download-*`, extracts to `versions/.install-*`, renames into `versions/<v>`, and activates. `uninstall` renames to `versions/.uninstall-*` and deletes. Cleanup relies on `defer`, and `main` has no signal handling, so Ctrl-C and SIGTERM skip every `defer`. The archive download uses `client.Get` with no context. Nothing serializes commands; the check-then-act window is the whole download. See [the proposal](proposal.md) for the motivation and the delta spec for required behavior.

## Goals / Non-Goals

**Goals:** an interrupt leaves nothing behind; a killed process's leftovers are removed; concurrent state-changing commands do not interleave and fail clearly or wait.

**Non-Goals:** a per-version download lock, Windows, remote or network-filesystem locking guarantees, and caching downloads across runs.

## Decisions

### All scratch lives under `<root>/tmp/`

Scratch entries are named `<kind>-<pid>-<random>`: `download-`, `extract-`, and `removed-<version>-`. `<root>/tmp/` is on the same filesystem as `versions/`, so the final rename into `versions/` stays atomic, and `versions/` holds only versions. The directory is created on demand. Staging is split from committing: `stage` downloads and extracts into `tmp/` with no lock and returns the staged toolchain directory; `commit` renames it into `versions/<v>` under the lock.

### Signals cancel through a context

`main` installs a handler for SIGINT and SIGTERM that cancels a context and records which signal arrived. The store carries that context: the archive request is built with it (so the body read stops), the extraction loop checks it between entries, and lock waiting checks it. The command then returns an error, so the existing `defer` cleanup runs. `main` prints `go-dist: interrupted` and exits 130 for SIGINT and 143 for SIGTERM. A second signal exits immediately without waiting for cleanup. The signal source is injectable (a channel passed to the handler) so tests never signal the real process.

**Cancellation stops at the commit point.** The context is honored while staging (download, extraction) and while waiting for the lock. Once the lock is held the critical section (rename into `versions/`, activation, link changes) ignores the context and runs to completion, so the command reports its real outcome. If a signal arrived meanwhile, the command prints what finished and then exits with the signal's code, instead of reporting `interrupted` for work that completed or leaving a half-applied state.

**`uninstall`'s final delete is abandoned, not awaited.** `RemoveAll` is not context-aware, so the delete checks the context between top-level entries (and abandons the remainder when cancelled). The leftover already lives in `tmp/removed-*`, so the command says it left it for the next go-dist command to remove, and the sweep removes it. This keeps the first Ctrl-C responsive.

### The sweep removes only what is provably stale

Run at the start of `install`, `uninstall`, and project-mode `install`, before anything else, best effort (errors are ignored). Two rules, applied to different entries so that a live command's files can never be removed:

- An entry named with a pid (everything under `<root>/tmp/`) is stale **only** when that pid no longer exists (`kill(pid, 0)` returns `ESRCH`; `EPERM` counts as alive). Age is never used for these, so a clock that jumps forward cannot make a running command's files look old. A reused pid can only make the sweep skip a stale entry, which the next run with a different pid state removes. `kill(pid, 0)` also treats a zombie as alive and cannot see processes in another PID namespace (containers sharing a config directory); both only make the sweep skip an entry, which is the safe direction.
- Legacy leftovers from earlier builds (`<root>/download-*`, `versions/.install-*`, `versions/.uninstall-*`) carry no pid, so they are removed when their modification time is more than 24 hours old.

The sweep takes no lock: it removes entries owned by dead processes or by nobody, and removal tolerates an entry that is already gone.

### An advisory lock around short critical sections

`<root>/lock` is created on demand (mode `0600`; `<root>/tmp/` is `0700`) by opening it with `os.OpenFile` and calling `syscall.Flock` on its descriptor. `os.OpenFile` sets close-on-exec, so the descriptor is never inherited by child processes (project mode runs `go env GOVERSION`); an inherited descriptor would keep the lock held after the parent exits, so the file must not be opened with a raw `syscall.Open` lacking `O_CLOEXEC`. `syscall` exists on both supported platforms and needs no dependency. The kernel releases it if the holder dies, so it cannot go stale. It is acquired by polling `LOCK_NB` every 100 ms rather than blocking, so waiting can honor the context and the timeout.

- After 2 seconds of waiting it prints `waiting for another go-dist command…`.
- After 60 seconds it fails: `timed out after 60s waiting for another go-dist command (lock <path>)`.
- A cancelled context stops the wait.

**The lock is taken once per command, by the outermost step.** `flock` conflicts between two separately opened descriptors even within one process, so a nested acquire would wait on itself until the 60-second timeout. Internal steps that today call each other (`install` activating through `use`, `uninstall` activating its fallback through `use`, `ensureVersionedCommand`, link and removal helpers) therefore run in a "lock already held" form (unexported `...Locked` variants or a store-level held-lock handle) and never acquire it. Only the command entry points acquire it.

What takes the lock, and only for the stated step:

| Command | Under the lock |
|---|---|
| `install`, project mode | re-check "installed?", rename the staged toolchain into `versions/`, activate (or create `go<v>`) |
| `use` | the whole command |
| `uninstall` | validation, default handling, link removal, and the rename of the directory into `tmp/` |
| `list`, `version` | never |

`uninstall`'s final delete of the renamed directory runs after the lock is released, since it can be slow.

### Same-version races resolve under the lock

Two `install X` commands both stage. The first to take the lock commits. The second re-checks, finds X installed, discards its staged copy, and returns the existing already-installed outcome, so the user sees the normal warning rather than a rename failure. Both still downloaded; avoiding that would need a per-version lock, which is out of scope.

### `uninstall` leftovers

The renamed-away directory goes to `tmp/removed-<v>-<pid>-<rand>`. If the delete fails the error names that path, says it is safe to delete, and says a later go-dist command removes it automatically (the sweep).

## Risks / Trade-offs

- `flock` over a network filesystem can be unreliable. → The config directory is normally local; the lock only guards two go-dist processes, and the downside of a bad lock is the pre-existing race.
- A reused pid keeps a stale entry alive until that pid also exits. → Harmless: it is a leftover file, and it is removed once the pid is free.
- A clock that jumps could make files look old. → Age is applied only to legacy entries that carry no pid, never to a live command's pid-named scratch.
- Polling adds up to 100 ms latency when contended. → Irrelevant against a 60-second budget.
- A second Ctrl-C exits without cleaning. → The sweep removes what it leaves.
