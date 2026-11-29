## Context

See proposal.md. go-dist is a dependency-free, short-lived CLI; each command is a function that takes `out` and `errOut` writers, and `agent-ready-cli` added the data a tool needs (`buildStatus`, the `list` JSON, `parseVersion`, `execEnvironment`, `provision`). The lock notice defaults to standard error. Standard output belongs to the protocol in `mcp` mode, so nothing in the tool paths may print to it.

## Goals / Non-Goals

**Goals:**
- An MCP client can discover and call go-dist's tools over stdio with typed results.
- The agent can add a version and run `go` under it with no way to change the default unless the user opts in.
- No new dependency and no new network surface.

**Non-Goals:**
- Resources, prompts, sampling, roots, or HTTP transports.
- Auto-installing inside `go_dist_go`: installing is its own tool so the client can ask the user separately.
- Sandboxing what `go` runs. `go test`, `go run`, and `go generate` execute project code; the client's permission model is the control.

## Decisions

### A small protocol implementation in the binary

`mcp.go` implements newline-delimited JSON-RPC 2.0 for exactly the methods needed: `initialize`, `ping`, `tools/list`, `tools/call`, the `initialized` and `cancelled` notifications, and `progress` notifications out. It keeps go-dist at zero dependencies, so the signed release and the vulnerability scan are unchanged. The cost is owning conformance, which is limited by the small surface and by a test that drives the server through a full session as a client would. The supported protocol versions are an ordered list in one place (`2025-06-18`, `2025-03-26`, `2024-11-05` at the time of writing, to be verified against the published specification when implementing); negotiation answers with the client's version when supported, else the newest supported. Alternative: the official Go SDK, rejected because it would be go-dist's first dependency (and tree) in a tool whose pitch is verified, minimal installs, and its Go floor must fit 1.23.

### Reading, dispatching, writing

One goroutine reads lines (bounded at 10 MiB; a longer line is a parse error and is skipped to its end) and dispatches. `initialize`, `ping`, and `tools/list` are answered inline. Each `tools/call` runs in its own goroutine under a cancellable context kept in a map by request id, so `notifications/cancelled` can stop it, and a semaphore limits concurrent calls (eight). Every write to the output goes through one mutex, so messages never interleave. On end of input the server waits for running calls and exits 0. The server never uses `os.Stdout` outside the single output writer; logging goes to standard error.

### Tools are a table

A table gives each tool its name, description, input schema (`additionalProperties: false`), read-only flag, whether it is on by default, and a handler. The list, the enabled set, and the dispatch all come from it, so a tool cannot be listed without a handler and a test can walk it. Arguments are decoded with unknown fields rejected. `--enable use,uninstall` names tools from the table's opt-in set; an unknown name is a usage error (status 2).

### Results

A tool returns structured content plus the same JSON as a text content block (clients that only read text still work). A tool failure, including a non-zero exit status of `go`, is a result with `isError: true` and the same structure, so the model sees it; only malformed or unknown requests are protocol errors.

### The tools

- **`go_dist_status`** (`for?`, `dir?`) and **`go_dist_list`** (`offline?`) use the read-only store and the existing builders, so they create nothing and sweep nothing; `list`'s builder is split out of `listCommandOpts` so the CLI and the tool share it. `dir` must be absolute; the default is the server's directory.
- **`go_dist_install`** (`version`) validates with `parseVersion`, then `provision`, never `install`, so the default cannot move. `provision` gains an optional progress callback called at its stages (downloading, verifying, extracting, linking), which the tool turns into progress notifications when the request has a token; its context is the call's, so a cancellation stops the download and cleans up as an interrupt does.
- **`go_dist_go`** (`version`, `args[]`, `dir?`, `timeout_seconds?`) requires the version to be installed (otherwise a tool error telling the client to call `go_dist_install`), builds the environment with `execEnvironment`, and starts the version's `go` directly with `exec.CommandContext`, standard input empty (never the protocol's), standard output and standard error captured into separate buffers capped at 1 MiB each (with a truncated flag), in its own process group so a cancellation or timeout stops `go` and everything it started (SIGTERM, then SIGKILL after five seconds). The timeout defaults to 600 seconds and is capped at 3600. While it runs, a progress notification with the elapsed time goes out every ten seconds when a token is present. The result is the exit status, the signal if any, the two outputs, `truncated`, and `timed_out`.
- **`go_dist_use`** and **`go_dist_uninstall`** (`version`) call `store.use` and `store.uninstall` with the same validation, behind `--enable`.

### Documentation

A help page for `mcp` (usage, the tools and which are on, `--enable`, the stdout rule, the safety note); the top-level list; and `AGENTS.md` and the README with a client configuration snippet (`"command": "go-dist", "args": ["mcp"]`). A drift test checks that the tool names in `AGENTS.md` are exactly the ones the server lists.

## Risks / Trade-offs

- [Protocol drift as the specification evolves] → One list of supported versions, a session-level conformance test, and the version list is re-verified against the specification when implementing and in each release review.
- [`go_dist_go` executes project code] → Stated on the tool description, the help page, and in `AGENTS.md`; the client's permission prompt is the control, and `go_dist_install` is a separate, separately permitted tool.
- [A stuck or runaway command] → Timeout, output cap, process-group kill, and cancellation; a test uses a stub `go` that sleeps and one that floods output.
- [Anything printing to standard output corrupts the stream] → Tool code writes only to the captured buffers and standard error, and a test asserts every line of standard output over a full session is one JSON-RPC message.
- [Concurrent installs] → The existing lock serializes the commit; two `go_dist_install` calls for the same version are the case `install` already handles.

## Migration Plan

None. A new subcommand; nothing stored changes, and no existing behavior moves.
