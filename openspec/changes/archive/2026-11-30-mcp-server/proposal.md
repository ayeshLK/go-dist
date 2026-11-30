## Why

`agent-ready-cli` made go-dist usable by an agent that has a shell: `exec`, `status --json`, distinct exit statuses. An agent client that speaks the Model Context Protocol (MCP) can do better than shelling out: it can discover go-dist's tools and their parameter schemas, receive typed results, and let the user allow the read-only tools while still asking before anything that changes state. A client with MCP but no shell cannot use go-dist at all today. go-dist's own safety argument also carries over: the agent should be able to add a Go version and run `go` under it without ever changing the machine-wide default.

## What Changes

- Add `go-dist mcp`: an MCP server over standard input and output (stdio only, no network listener), implemented in the go-dist binary with no new dependency, serving both the handshake era (`2024-11-05` to `2025-11-25`) and the stateless era (`2026-07-28`) so that older, dual-era, and modern-only clients can all connect.
- Tools, on by default: `go_dist_status` and `go_dist_list` (read-only, returning the same data as `status --json` and `list --json`), `go_dist_install` (adds a version without changing the default), and `go_dist_go` (runs the chosen version's `go` binary directly, without a shell, with the given arguments, captured, bounded, cancellable, with progress for long runs; it is arbitrary code execution as the user, and is described as such).
- Tools off by default and enabled with `--enable use,uninstall`: `go_dist_use` and `go_dist_uninstall`, because they change shared state.
- Standard output carries only protocol messages; everything else goes to standard error. The child process of `go_dist_go` never receives the protocol's standard input, and when the server ends for any reason it stops every command it started.
- Document it: a help page for `mcp`, the top-level command list, and an MCP section in `AGENTS.md` and the README with a client configuration example.

## Capabilities

### New Capabilities
- `mcp-server`: how go-dist serves its tools to an MCP client: transport, handshake, the tool set and its defaults, tool results and errors, bounds, cancellation, and progress.

### Modified Capabilities
- `cli-help`: the top-level help lists the `mcp` command.

## Impact

- New `mcp.go` (protocol loop) and `mcptools.go` (the tools), calling the same functions the CLI uses; a small change in `main.go` and `help.go`.
- `AGENTS.md`, `README.md`, and the drift tests.
- No change to any existing command's behavior, output, or exit status. No new dependency, so the signed release and vulnerability scan are unaffected.
