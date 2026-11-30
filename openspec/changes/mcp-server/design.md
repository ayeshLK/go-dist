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

`mcp.go` implements newline-delimited JSON-RPC 2.0 for exactly the methods needed: `initialize`, `ping`, `tools/list`, `tools/call`, the `initialized` and `cancelled` notifications, and `progress` notifications out. It keeps go-dist at zero dependencies, so the signed release and the vulnerability scan are unchanged. The cost is owning conformance, which is limited by the small surface and by a test that drives the server through a full session as a client would. Two protocol eras are served by one process, which is what the specification itself describes for a dual-era server ("selects its behavior from how the client opens"). The handshake era (`2024-11-05`, `2025-03-26`, `2025-06-18`, `2025-11-25`) is entered by `initialize`, negotiates the client's version when supported (else the newest handshake version), and requires `initialize` before tools. The stateless era (`2026-07-28`, the latest at the time of writing) has no `initialize`, `initialized`, or `ping`: every request carries `params._meta` with `io.modelcontextprotocol/protocolVersion` and `io.modelcontextprotocol/clientCapabilities` (and `clientInfo`, which is a SHOULD), the server answers `server/discover` (which it MUST implement) with `resultType`, `supportedVersions`, `capabilities`, `ttlMs`, `cacheScope`, and `_meta["io.modelcontextprotocol/serverInfo"]`, a missing required field is invalid-params (`-32602`), and an unsupported version is error `-32022` with `data.supported` and `data.requested`. The server tells the eras apart per request by the presence of the version key in `_meta`; a request without it is a handshake-era request and is subject to the pre-initialize rule. `ping` is answered with an empty result in either era (removed in the stateless era, harmless to keep). The supported versions are one ordered list in code, and `supportedVersions` and `data.supported` list the stateless version and every handshake version, as the specification's own example does (`["2026-07-28", "2025-11-25"]`); this ordering is the one detail not confirmed from the specification text and is kept easy to change. What is sent depends on the session's version: tool `annotations` from `2025-03-26`, `structuredContent` from `2025-06-18`, and in the stateless era `resultType: "complete"` on every result and `ttlMs` (3,600,000, since the tool set is fixed for the process) and `cacheScope` (`public`) on `tools/list`; every result is also mirrored as a text content block, the fallback an older client reads. `notifications/cancelled` (`requestId`) and progress (`_meta.progressToken`, `notifications/progress`) are the same in both eras; the server sends no other unsolicited messages and does not use `input_required`. Alternative: the official Go SDK, rejected because it would be go-dist's first dependency (and tree) in a tool whose pitch is verified, minimal installs, and its Go floor must fit 1.23. A JSON array (a JSON-RPC batch, which only `2025-03-26` allowed) is answered with an invalid-request error, not supported. Ids are held as raw JSON and echoed byte for byte, so string ids and large integers survive; a null id is invalid. Alternative: the official Go SDK, rejected because it would be go-dist's first dependency (and tree) in a tool whose pitch is verified, minimal installs, and its Go floor must fit 1.23.

### Reading, dispatching, writing

One goroutine reads lines (bounded at 10 MiB; a longer line is a parse error and is skipped to its end) and dispatches. `initialize`, `ping`, and `tools/list` are answered inline. Each `tools/call` runs in its own goroutine under a cancellable context kept in a map by request id, so `notifications/cancelled` can stop it, and a semaphore limits concurrent calls (eight). Every write to the output goes through one mutex, so messages never interleave. The server's signal context (the one `execute` already owns) is the parent of every call's context. When input ends, or on the first SIGINT or SIGTERM, the server cancels every in-flight call, which stops each command's process group (SIGTERM, then SIGKILL after five seconds), and then exits (0 when input closed): nobody remains to read a result, and the stdio shutdown sequence is stdin closed, then SIGTERM, then SIGKILL. Because each command runs in its own process group, a SIGKILL of the server would otherwise orphan it, so on Linux the child is started with `Pdeathsig`, which stops the `go` process itself but not what `go` started (those processes are reparented and can run on, such as a test binary under `go test`); macOS has no equivalent at all. Both limits are documented, and a process-group watchdog was not added because it would need a second process per server. The server never uses `os.Stdout` outside the single output writer; logging goes to standard error.

### Tools are a table

A table gives each tool its name, description, input schema (`additionalProperties: false`), read-only flag, whether it is on by default, and a handler. The list, the enabled set, and the dispatch all come from it, so a tool cannot be listed without a handler and a test can walk it. Arguments are decoded with unknown fields rejected. `--enable use,uninstall` names tools from the table's opt-in set; an unknown name is a usage error (status 2).

### Results

A tool returns structured content (when the version has it) plus the same JSON as a text content block (clients that only read text still work). A tool failure is a result with `isError: true` so the model sees it and can correct itself: a non-zero exit status of `go`, and also a missing, unknown, or mistyped argument, which names the problem. Protocol errors are for unparseable input, unknown methods, and unknown tool names.

### The tools

- **`go_dist_status`** (`for?`, `dir?`) and **`go_dist_list`** (`offline?`) use the read-only store and the existing builders, so they create nothing and sweep nothing; `list`'s builder is split out of `listCommandOpts` so the CLI and the tool share it. `dir` must be absolute; the default is the server's directory.
- **`go_dist_install`** (`version`) validates with `parseVersion`, then `provision`, never `install`, so the default cannot move. `provision` gains an optional progress callback called at its stages (downloading, verifying, extracting, linking), which the tool turns into progress notifications when the request has a token; its context is the call's, so a cancellation stops the download and cleans up as an interrupt does.
- **`go_dist_go`** (`version`, `args[]`, `dir?`, `timeout_seconds?`) requires the version to be installed (otherwise a tool error telling the client to call `go_dist_install`), builds the environment with `execEnvironment`, and starts the version's `go` directly with `exec.CommandContext`, standard input empty (never the protocol's), standard output and standard error captured into separate buffers capped at 1 MiB each (with a truncated flag), in its own process group so a cancellation or timeout stops `go` and everything it started (SIGTERM, then SIGKILL after five seconds). The timeout defaults to 600 seconds and is capped at 3600. While it runs, a progress notification with the elapsed time goes out every ten seconds when a token is present. The result is the exit status, the signal if any, the two outputs, `truncated`, and `timed_out`.
- **`go_dist_use`** and **`go_dist_uninstall`** (`version`) call `store.use` and `store.uninstall` with the same validation, behind `--enable`. The server keeps a set of versions with a `go_dist_go` call in flight, and `go_dist_uninstall` of one of them is a tool error ("in use by a running call"): the server knows its own children, so this removes the race `agent-ready-cli` could only document. Another process can still do it, which stays documented as unsupported.

### How the tools are presented to the person who approves them

`go_dist_go` is arbitrary code execution as the user: `go run`, `go test -exec`, `go build -toolexec`, `go vet -vettool`, `go generate`, and `go env -w` start arbitrary programs or change the user's Go environment persistently. Filtering arguments would be theatre, so the tool is described accurately instead: its annotations say not read-only, destructive, and open-world (it can reach the network and write anywhere the user can), and its description says so and recommends against auto-approval. `go_dist_status` is read-only; `go_dist_list` and `go_dist_install` are not destructive and are open-world. The documentation (the help page, `AGENTS.md`, and the descriptions) states that the command inherits the server's whole environment (tokens, `SSH_AUTH_SOCK`, cloud credentials), that `dir` may be any absolute path because the `roots` capability is deliberately not implemented, and that these are the client's trust decisions. The `go_dist_go` description tells the model to pass a `timeout_seconds` that fits its client's request timeout, because clients commonly time out sooner than 600 seconds and progress notifications only help clients that reset on them. The `go_dist_status` description says it changes nothing in go-dist's state but runs `go env GOVERSION` from `PATH`.

### Documentation

A help page for `mcp` (usage, the tools and which are on, `--enable`, the stdout rule, the safety note); the top-level list; and `AGENTS.md` and the README with a client configuration snippet (`"command": "go-dist", "args": ["mcp"]`). A drift test checks that the tool names in `AGENTS.md` are exactly the ones the server lists.

## Risks / Trade-offs

- [Protocol drift as the specification evolves] → One list of supported versions, a session-level conformance test, and the version list is re-verified against the specification when implementing and in each release review.
- [`go_dist_go` executes project code] → Stated on the tool description, the help page, and in `AGENTS.md`; the client's permission prompt is the control, and `go_dist_install` is a separate, separately permitted tool.
- [Orphaned commands when the server ends] → Cancelling every call on end of input and on SIGINT/SIGTERM, process-group kills, and `Pdeathsig` on Linux for the `go` process (not its descendants after a SIGKILL of the server); a test per path (stdin closed, SIGTERM) checks that a sleeping command and its child are gone, and a Linux-only test checks that the `go` process dies when the server is killed.
- [Result fields a client's protocol version does not define] → Gated by the negotiated version with a text mirror always sent, and a test negotiates the oldest version.
- [A stuck or runaway command] → Timeout, output cap, process-group kill, and cancellation; a test uses a stub `go` that sleeps and one that floods output.
- [Anything printing to standard output corrupts the stream] → Tool code writes only to the captured buffers and standard error, and a test asserts every line of standard output over a full session is one JSON-RPC message.
- [Concurrent installs] → The existing lock serializes the commit; two `go_dist_install` calls for the same version are the case `install` already handles.

## Migration Plan

None. A new subcommand; nothing stored changes, and no existing behavior moves.
