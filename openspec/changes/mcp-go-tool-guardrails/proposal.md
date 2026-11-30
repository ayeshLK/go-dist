# Proposal

## Why

`go_dist_go` is on by default and lets an MCP client run `go` with any arguments, in any absolute directory, with the server's whole environment. `go run example.com/x@v1`, `go env -w`, `go build -toolexec`, and `go generate` all start programs the agent chose, and a client that auto-approves the default tools gives an agent that reach without the user ever deciding on it. The tool is marked destructive and the docs warn about it, but a warning is not a control: nothing in go-dist limits what a misbehaving agent can do with it.

## What Changes

- **BREAKING:** `go_dist_go` is no longer on by default. It is listed and callable only when the server is started with `--enable go`, like `go_dist_use` and `go_dist_uninstall`. A client that relied on it must add `go` to `--enable`.
- `go_dist_go` accepts only a fixed set of `go` commands, flags, and package arguments, and refuses everything else as a tool error that names what was refused and what is allowed. The set is fixed in the code, so no argument, project file, or environment variable can widen it.
  - Allowed commands: `version`, `env` (named variables from a fixed list only), `list`, `build`, `vet`, `test`, `fmt`, `doc`, and `mod verify`, `mod graph`, `mod why`.
  - Refused commands include `run`, `generate`, `tool`, `install`, `get`, `clean`, `work`, `bug`, `mod tidy`, and `mod download`.
  - Each command has its own list of allowed flags. Flags that run a program or write outside the project (`-exec`, `-toolexec`, `-vettool`, `-ldflags`, `-gcflags`, `-C`, `-overlay`, `-modfile`, `-o`, the profile flags, `-args`, every `-test.*` flag, and the `--` terminator) are refused. Package arguments must be local patterns that stay inside the execution root, with no module version, absolute path, parent reference, URL, or symbolic link that leaves the root.
- `go_dist_go` runs only inside an execution root chosen by the person who starts the server: the `--execution-root <dir>` argument, or the server's working directory when it is omitted. A `dir` outside the root, after symlinks are resolved, is refused. When the root would be `/` or the user's home directory, the server refuses to start with `--enable go` and says to pass `--execution-root`.
- The tool description, the README, the agent reference, and `go-dist help` state the real guarantee: the agent cannot choose what runs beyond the project's own code and tests. They also state what remains: `go test` runs the project's code with the server's whole environment, credentials included, so an agent that can write files can run code through it, and the tool stays marked destructive and open-world.

## Capabilities

### New Capabilities
<!-- None. -->

### Modified Capabilities
- `mcp-server`: `go_dist_go` becomes opt-in, accepts only an allowlisted set of commands, flags, and package arguments, runs only inside the execution root, and the tool listing and the environment-and-directory scenario change to match.

## Impact

- **Code:** `mcptools.go` (`toolGo`, an argument check before the run, the directory check), `mcpcmd.go` (`mcpOptInTools`, a new `--execution-root` option and its startup checks), `help.go`.
- **Docs:** `README.md` and `AGENTS.md` (the default-tool lists and the `go_dist_go` warning), and the `go-dist mcp` help text. The site is unaffected, since it already lists only the default tools it names.
- **Tests:** `mcp_test.go`, `mcpcmd_test.go`, `mcptools_test.go`, and the README guard in `readme_test.go` that requires the `go_dist_go` warning.
- **Behavior outside the MCP server:** none. `go-dist exec` and the rest of the CLI are unchanged.
- **Out of scope, to follow:** scrubbing the environment the command inherits (a minimal pass-through with a repeatable `--pass-env`), a way to narrow the allowed set (`--go-allow`), sandboxing the process, and guardrails for `go-dist exec`.
