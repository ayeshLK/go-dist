# Using go-dist from an agent

go-dist installs official Go releases and lets a process run under any of them. This page is for an AI agent or a script that builds and tests Go code and does not read a shell profile. `go-dist help` is the full reference.

## Run a command under a Go version

```sh
go-dist exec 1.25.0 -- go test ./...
go-dist exec --no-install 1.26.2 -- make test
```

`exec` puts that version first on `PATH`, sets `GOROOT`, and sets `GOTOOLCHAIN=local`, then becomes the command. It changes no default and no shell, so several agents or git worktrees can use different versions at once. A missing version is installed first, verified like `go-dist install`; add `--no-install` for sandboxed or offline runs. Prefer `exec` over `go-dist use`, which changes the machine-wide default for everyone.

Limits:

- `GOTOOLCHAIN=local` is what keeps your version, so a project whose `go` line needs a newer Go fails with Go's own "requires go >= ..." error. Name a version the project accepts.
- Do not run `go-dist uninstall` on a version while a command is running under it with `exec`.

## Find out why `go` is missing or wrong

```sh
go-dist status --for exec --json
```

It is read-only. It reports the installed versions and the default, which `go` a command from this environment would run, and what the current project requires, with a `fix` for each problem. `--for exec` leaves out the shell's `PATH` and the `go<version>` command, which `exec` does not need.

- With no default set, there is no managed `go` to expect, so the shell is never a problem and exit 0 does not mean `go` works; read `shell.go` (null means none on `PATH`).
- `project.installed` says the required toolchain is present; `project.satisfied` also says Go would find it (its `go<version>` command exists). `exec` needs only `installed`.
- At exit 5 the report is on standard output and a one-line note is on standard error; the report is the result, not a failure to diagnose.

## Exit statuses

| Status | Meaning |
|---|---|
| 0 | success |
| 1 | any other failure, including a checksum mismatch and other HTTP client errors |
| 2 | usage error or invalid argument |
| 3 | the version is not installed |
| 4 | the network is unreachable, or the server answered 5xx, 408, or 429 (may succeed on retry) |
| 5 | `status` found a problem |
| 6 | no such release, or none for this platform, or the server answered 404 or 410 (will not succeed on retry) |
| 130, 143 | interrupted by SIGINT, SIGTERM |

`go-dist exec` is different: every failure that originates in go-dist (bad arguments, an invalid or missing version, a failed download) exits **125**, with the cause on standard error. Any other status is the command's own: 126 means it could not be run and 127 that it was not found. So a command that itself exits 2 is never mistaken for a go-dist failure.

## JSON

`go-dist list --json`, `go-dist version --json`, and `go-dist status --json` print one JSON object on standard output and nothing else there; warnings and errors go to standard error. The object carries `"schema": 1`. Fields are only added within a schema number; removing or changing one means a new number and a changelog entry. `list` reports `available_status` (`ok`, `offline`, or `unreachable`) so you know whether to retry.
