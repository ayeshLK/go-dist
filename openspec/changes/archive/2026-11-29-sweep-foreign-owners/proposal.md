## Why

Review finding 1 of issue #64: the startup sweep treats a process id it cannot see as dead (`kill(pid, 0)` returns `ESRCH`), and the comment in `sweep.go` claims that mistake is "the safe direction". It is the unsafe one. When the go-dist home is shared with a container, devcontainer, or virtual machine (a bind-mounted `$HOME` is common), a command running there has a pid that does not exist here, so its live `tmp/extract-*`, downloads, and temporary links are removed by a sweep that runs without the lock. The other install then fails. Atomic commits keep the installed state intact, but the failure is real.

## What Changes

- The sweep removes a scratch entry only when its owning process appears to be gone **and** nothing inside the entry has changed for ten minutes. A live command in another namespace keeps writing and so keeps its files; a killed command's files go after the quiet period. The same rule applies to leftover temporary links, judged by their own creation time.
- Correct the comment on `processAlive`: not seeing a process is not evidence that it is gone.
- Document the behavior in the README troubleshooting and in `go-dist help install`: the quiet period, that it relies on the machines sharing the home having roughly agreeing clocks, and that every go-dist using a shared home must be upgraded for it to be safe.

## Capabilities

### New Capabilities

### Modified Capabilities
- `distribution-management`: the requirement that commands are safe to interrupt and to run concurrently changes how leftovers from killed commands are recognized, adding a quiet period and the case of another process namespace.

## Impact

- `sweep.go` and its tests; `README.md` and `help.go` text.
- Leftovers from a killed command are removed up to ten minutes later than before (still at the next `install`, `provision`, or `uninstall` after that), instead of immediately.
- Scratch names, the layout of `tmp/`, and the lock are unchanged.
