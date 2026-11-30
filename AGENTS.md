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

## MCP server

If your client speaks the Model Context Protocol, run go-dist as an MCP server instead of shelling out. It serves the tools over standard input and output (no network port) and speaks both the handshake protocol versions (2024-11-05 to 2025-11-25) and the stateless 2026-07-28 one. Configure the client with the command `go-dist` and the arguments `["mcp"]`:

```json
{ "mcpServers": { "go-dist": { "command": "go-dist", "args": ["mcp"] } } }
```

Tools on by default:

| Tool | What it does |
|---|---|
| `go_dist_status` | Read-only report, like `go-dist status --json`. It starts `go env GOVERSION` from `PATH` but changes nothing in go-dist's state. |
| `go_dist_list` | Installed versions and, unless `offline`, the releases available (reaches go.dev). |
| `go_dist_install` | Installs a version without changing the default. Progress is reported when you send a progress token. |

Tools that are off until the person who starts the server enables them with `--enable`:

| Tool | Enabled with | What it does |
|---|---|---|
| `go_dist_go` | `--enable go` | Runs the chosen version's `go` with an allowlisted set of commands, inside the execution root. It never installs a missing version: call `go_dist_install` first. |
| `go_dist_use` | `--enable use` | Changes the machine-wide default. |
| `go_dist_uninstall` | `--enable uninstall` | Deletes a version. |

`go-dist mcp --enable use,uninstall` offers the last two; they change shared state. Prefer `go_dist_go`, which changes none. The client config for the go tool names the project:

```json
{ "mcpServers": { "go-dist": { "command": "go-dist", "args": ["mcp", "--enable", "go", "--execution-root", "/path/to/project"] } } }
```

### What `go_dist_go` accepts

- **Commands:** `version`, `env`, `list`, `build`, `vet`, `test`, `fmt`, `doc`, and `mod verify`, `mod graph`, `mod why`. Anything else (`run`, `generate`, `tool`, `install`, `get`, `clean`, `work`, `bug`, `mod tidy`, `mod download`) is refused with an error that names it and lists what is allowed, so you can correct the call.
- **Flags:** a fixed list per command (`test` takes `-run`, `-v`, `-count`, `-race`, `-short`, `-timeout`, `-tags`, and a few more). Every flag that runs a program or writes outside the project (`-exec`, `-toolexec`, `-vettool`, `-ldflags`, `-gcflags`, `-C`, `-overlay`, `-modfile`, `-o`, `-args`, the profile flags, every `-test.*` flag, and `--`) is refused.
- **Packages:** local patterns only (`.`, `./...`, `./pkg`), inside the execution root once symbolic links are resolved. A module version, an absolute path, `..`, or a URL is refused. `env` takes only named variables (`GOVERSION`, `GOROOT`, `GOPATH`, `GOOS`, `GOARCH`, `GOMOD`, `GOWORK`, `GOTOOLCHAIN`, `GOCACHE`, `GOMODCACHE`); a bare `go env` is refused because it prints credentials.
- **Where:** `dir` must be inside the execution root: `--execution-root`, or the server's working directory when that is omitted. If the working directory is `/` or your home directory, the server refuses to start with `--enable go` and tells you to pass `--execution-root`. The MCP `roots` capability is not used: only whoever starts the server sets the root.

What to know before approving it:

- **`go_dist_go` is not a sandbox.** The agent cannot choose what runs beyond the project's own code, but `go test` and `go build` run that code, and it inherits the server's whole environment (tokens, `SSH_AUTH_SOCK`, cloud credentials). An agent that can write files can write a test and run it through `go_dist_go`, so for such an agent it is code execution as you. Do not auto-approve it. `go build` and `go fmt` write inside the root. Scrubbing the environment (a minimal pass-through with `--pass-env`) and sandboxing are not done yet.
- A failing command is returned as a result marked as an error, with its exit status and output (each stream is capped at 1 MiB; pass a `timeout_seconds` that fits your client's request timeout, default 600, maximum 3600).
- Bad arguments are error results you can read and correct; only unparseable input, unknown methods, and unknown tool names are protocol errors.
- Standard output carries only protocol messages. When the input closes, or the server gets SIGINT or SIGTERM, it stops every command it started. If the server is killed with SIGKILL, Linux stops the `go` process it started, but processes `go` itself started (a test binary, for example) can keep running; macOS has no equivalent, so even `go` can be left running there.
- The server refuses `go_dist_uninstall` of a version one of its own `go_dist_go` calls is running. Uninstalling a version another process is running is unsupported.
