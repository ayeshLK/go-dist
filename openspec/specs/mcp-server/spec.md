# mcp-server Specification

## Purpose
Defines how go-dist serves its tools to a client that speaks the Model Context Protocol, so that an agent can discover them, receive typed results, add a Go version, and run `go` under it without changing the machine-wide default, while the user keeps control of anything that changes shared state.

## Requirements

### Requirement: An MCP server over standard input and output
`go-dist mcp` SHALL serve the Model Context Protocol over standard input and output, one JSON-RPC 2.0 message per line, and SHALL write nothing else to standard output: diagnostics go to standard error. It SHALL open no network listener. When its input closes, or it receives SIGINT or SIGTERM, it SHALL stop every call still running and every process they started, and then exit (status 0 when its input closed).

#### Scenario: Only protocol messages on standard output
- **WHEN** a client runs a session that lists and calls tools
- **THEN** every line on standard output is one JSON-RPC message and nothing else appears there

#### Scenario: End of input
- **GIVEN** a `go_dist_go` call is running a command that has started a child process
- **WHEN** the client closes the server's standard input
- **THEN** the command and its child are stopped, and the server exits with status 0 and leaves nothing running

#### Scenario: A termination signal
- **GIVEN** a `go_dist_go` call is running a command that has started a child process
- **WHEN** the server receives SIGTERM or SIGINT
- **THEN** the command and its child are stopped and the server exits

#### Scenario: The server is killed
- **WHEN** the server is killed without a chance to clean up
- **THEN** on Linux the kernel stops the `go` process the server started, though processes `go` itself started (a test binary, for example) are reparented and can survive; on other systems even that is not guaranteed; both limits are documented

#### Scenario: Ids are echoed exactly
- **WHEN** a client sends requests with a string id and with an integer id too large for a float
- **THEN** each response carries the identical id, and a request with a null id is rejected as invalid

#### Scenario: A batch
- **WHEN** the client sends a JSON array instead of a single message
- **THEN** the server answers with an invalid-request error and keeps serving

#### Scenario: Malformed input does not end the session
- **WHEN** the client sends a line that is not valid JSON, then a valid request
- **THEN** the server answers the first with a parse error and still answers the second

#### Scenario: Unknown methods and arguments
- **WHEN** the client calls an unknown method, or `mcp` is given an unknown flag
- **THEN** a method error response is returned for the first, and a usage error with exit status 2 for the second

### Requirement: Both protocol eras are served
The server SHALL serve the handshake era (`2024-11-05`, `2025-03-26`, `2025-06-18`, `2025-11-25`) and the stateless era (`2026-07-28`) from one process, choosing the era from how the client opens: an `initialize` request selects the handshake era, and a request that carries the protocol version in `params._meta` is served statelessly with no handshake. It SHALL declare only the `tools` capability.

#### Scenario: A handshake-era client
- **WHEN** a client sends `initialize` with a protocol version the server supports
- **THEN** the response names that version, declares the `tools` capability, and gives `go-dist` and its version as the server

#### Scenario: A newer version than the handshake era knows
- **WHEN** a client sends `initialize` requesting `2026-07-28` or an unknown version
- **THEN** the response names the newest handshake-era version the server supports, and the client may continue or disconnect

#### Scenario: A stateless-era client discovers the server
- **WHEN** a client sends `server/discover` with `io.modelcontextprotocol/protocolVersion` set to `2026-07-28` in `_meta`
- **THEN** the result has `resultType` `complete`, the supported versions, the `tools` capability, the server's name and version in `_meta`, `ttlMs`, and `cacheScope`

#### Scenario: A stateless request without a handshake
- **WHEN** a client sends `tools/list` with the required `_meta` fields and no earlier `initialize`
- **THEN** the tools are listed

#### Scenario: Missing metadata
- **WHEN** a request in the stateless era lacks a required `_meta` field
- **THEN** the server answers with an invalid-params error

#### Scenario: An unsupported stateless version
- **WHEN** a request's `_meta` names a protocol version the server does not support
- **THEN** the server answers with error `-32022` whose data lists the supported versions and the requested one

#### Scenario: A handshake-era request before initialization
- **WHEN** a client sends `tools/list` without `_meta` and before `initialize`
- **THEN** the server answers with an error and does not list tools

#### Scenario: Both eras on one process
- **WHEN** one client opens with `initialize` and another process-wide request arrives with `_meta`
- **THEN** each is served by the rules of its own era and neither breaks the other

### Requirement: Results follow the session's protocol version
The server SHALL send tool annotations only where the session's version defines them (from `2025-03-26`), structured content only from `2025-06-18`, and in the stateless era also `resultType` on every result and `ttlMs` and `cacheScope` on `tools/list`, always mirroring a result as a text content block.

#### Scenario: The oldest supported version
- **WHEN** a client negotiates `2024-11-05` and lists and calls tools
- **THEN** results arrive as text content blocks and the response carries no fields that version does not define

#### Scenario: A mid-era version
- **WHEN** a client negotiates `2025-03-26`
- **THEN** tools carry annotations and results carry no structured content

#### Scenario: The stateless era
- **WHEN** a client calls `tools/list` and `tools/call` with the stateless `_meta`
- **THEN** every result carries `resultType` `complete`, the list carries `ttlMs` and `cacheScope`, and results carry structured content and annotations

### Requirement: Tools are discoverable
`tools/list` SHALL return every enabled tool with its name, a description, and a JSON Schema for its input, and SHALL describe each tool's effects honestly: read-only or not, destructive or not, and whether it reaches outside the machine. The tools on by default are `go_dist_status`, `go_dist_list`, and `go_dist_install`; `go_dist_go`, `go_dist_use`, and `go_dist_uninstall` SHALL be listed and callable only when enabled with `--enable`.

#### Scenario: Default tools
- **WHEN** a client lists tools from `go-dist mcp`
- **THEN** exactly the three default tools are listed, `go_dist_status` and `go_dist_list` marked read-only, and `go_dist_install` not

#### Scenario: Honest annotations
- **WHEN** a client lists the default tools in a session whose version has annotations
- **THEN** `go_dist_status` is read-only, and `go_dist_list` and `go_dist_install` are not destructive and reach the network

#### Scenario: Enabling the go tool
- **WHEN** a client lists tools from `go-dist mcp --enable go`
- **THEN** `go_dist_go` is also listed, not read-only, marked destructive and open-world, and its description names the commands it accepts and says that it runs the project's own code and tests with the user's permissions and the server's whole environment, credentials included, including code the agent has written there

#### Scenario: Enabling the shared-state tools
- **WHEN** a client lists tools from `go-dist mcp --enable use,uninstall`
- **THEN** `go_dist_use` and `go_dist_uninstall` are also listed

#### Scenario: A tool that is not enabled
- **WHEN** a client calls `go_dist_go`, `go_dist_use`, or `go_dist_uninstall` on a server started without enabling it
- **THEN** the call is rejected as an unknown tool, nothing runs, and the default is unchanged

### Requirement: Read-only tools report state
`go_dist_status` and `go_dist_list` SHALL return the same data as `go-dist status --json` and `go-dist list --json`, as structured content, and SHALL create nothing, including the go-dist home, and sweep nothing.

#### Scenario: Status
- **WHEN** a client calls `go_dist_status` with `for` set to `exec`
- **THEN** the result's structured content has the fields of `go-dist status --json`, with the shell not counted as a problem, and it is not an error even when problems are reported

#### Scenario: List offline
- **WHEN** a client calls `go_dist_list` with `offline` true
- **THEN** the result has `available_status` `offline` and no network request is made

#### Scenario: No home exists
- **GIVEN** no go-dist home exists
- **WHEN** a client calls `go_dist_status` or `go_dist_list`
- **THEN** the results report no versions and no go-dist home is created

### Requirement: Installing a version never changes the default
`go_dist_install` SHALL install the requested version with the same verification as `go-dist install`, without changing the machine-wide default, and return the version, whether it was downloaded, and that the default is unchanged. It SHALL validate the version as the CLI does, report progress when the client supplies a progress token, and stop when the client cancels.

#### Scenario: Installing a missing version
- **GIVEN** Go 1.25.0 is not installed and the default is 1.26.2
- **WHEN** a client calls `go_dist_install` with version `1.25.0`
- **THEN** 1.25.0 is installed, the default is still 1.26.2, and the result says it was downloaded

#### Scenario: Already installed
- **WHEN** a client calls `go_dist_install` for a version that is installed
- **THEN** nothing is downloaded and the result says so

#### Scenario: An invalid version
- **WHEN** a client calls `go_dist_install` with `../x`
- **THEN** the call fails as a tool error naming the invalid version, and nothing is created

### Requirement: Run go under a chosen version
`go_dist_go`, when enabled, SHALL run the `go` binary of the given installed version directly, without a shell, with the accepted arguments, in the given absolute directory inside the execution root (default: the root), with that version's `bin` first on `PATH`, `GOROOT` set to it, and `GOTOOLCHAIN=local`. It SHALL give the command no standard input, return its output, exit status, truncation, and timeout, and SHALL NOT install a missing version.

#### Scenario: Running a go command
- **GIVEN** Go 1.25.0 is installed and the server was started with `--enable go`
- **WHEN** a client calls `go_dist_go` with version `1.25.0` and arguments `["version"]`
- **THEN** the result reports exit status 0 and standard output naming Go 1.25.0, and the default is unchanged

#### Scenario: The command fails
- **WHEN** the go command exits with a non-zero status
- **THEN** the result carries that status and the captured output and is marked as an error, and the server stays up

#### Scenario: A version that is not installed
- **WHEN** a client calls `go_dist_go` for a version that is not installed
- **THEN** the call fails as a tool error that says to call `go_dist_install` first, and nothing is downloaded

#### Scenario: The protocol's input is not the command's
- **WHEN** a command run by `go_dist_go` reads its standard input
- **THEN** it reads nothing, and the protocol stream is not consumed

#### Scenario: Output and time are bounded
- **WHEN** a command writes more than the output limit or runs longer than the timeout
- **THEN** the captured output is truncated and flagged, or the command is stopped and the result reports that it timed out

#### Scenario: No shell is involved
- **WHEN** a client passes shell syntax or a program name as arguments
- **THEN** they are refused as arguments `go_dist_go` does not accept, or, where accepted, passed to `go` as plain arguments, and no shell interprets them

#### Scenario: The environment and directory are the user's
- **WHEN** a command runs
- **THEN** it inherits the server's whole environment, because go-dist does not narrow it and says so, and it runs in a directory the person who started the server allowed

#### Scenario: A bad directory
- **WHEN** the directory is relative or does not exist
- **THEN** the call fails as a tool error and nothing runs

### Requirement: Shared-state tools are opt-in
`go_dist_use` and `go_dist_uninstall`, when enabled, SHALL behave as `go-dist use` and `go-dist uninstall` for the given version, with the same validation, and SHALL report the outcome as structured content.

#### Scenario: Use
- **GIVEN** the server was started with `--enable use`
- **WHEN** a client calls `go_dist_use` with an installed version
- **THEN** that version becomes the default and the result names it

#### Scenario: A version in use by this server
- **GIVEN** a `go_dist_go` call is running with version 1.25.0
- **WHEN** a client calls `go_dist_uninstall` for 1.25.0
- **THEN** the call fails as a tool error saying the version is in use by a running call, and nothing is removed

#### Scenario: A stray directory
- **WHEN** a client calls `go_dist_uninstall` with a name that is not a version
- **THEN** the call fails as a tool error and the directory is left alone

### Requirement: Cancellation, progress, and errors
The server SHALL stop a tool call and the processes it started when the client cancels it, send progress notifications when the request carries a progress token, and report tool failures, including bad arguments, as results marked as errors, reserving protocol errors for unparseable input, unknown methods, and unknown tools.

#### Scenario: Cancelling a running command
- **WHEN** a client cancels a running `go_dist_go` request
- **THEN** the go process is stopped, no response is sent for the cancelled request, and the server keeps serving other requests

#### Scenario: Progress
- **WHEN** a client calls `go_dist_install` with a progress token
- **THEN** progress notifications naming that token are sent while it runs

#### Scenario: A mistyped argument
- **WHEN** a client calls `go_dist_install` with `version` as a number, or with an unknown extra argument
- **THEN** the call returns a result marked as an error that names the problem, and it is not a protocol error

#### Scenario: Concurrent calls
- **WHEN** a client sends several tool calls without waiting for the earlier ones
- **THEN** each is answered with its own request id and none blocks the protocol loop

### Requirement: go_dist_go accepts only an allowlisted set of arguments
`go_dist_go` SHALL run only the commands `version`, `env`, `list`, `build`, `vet`, `test`, `fmt`, `doc`, and `mod` with `verify`, `graph`, or `why`, each with only the flags allowed for that command, and package arguments that are local patterns inside the execution root. It SHALL refuse any other argument, with no flag implied or defaulted, before anything runs. The set is fixed by go-dist: no argument, file, or environment variable widens it.

#### Scenario: An allowed command
- **WHEN** a client calls `go_dist_go` with arguments `["test", "./...", "-race", "-run", "TestFoo"]`
- **THEN** the arguments are accepted and `go` runs them unchanged

#### Scenario: A command that is not allowed
- **WHEN** the first argument is `run`, `generate`, `tool`, `install`, `get`, `clean`, `work`, or `bug`, or is `mod` followed by anything but `verify`, `graph`, or `why` (so `mod tidy` and `mod download` are refused)
- **THEN** the call fails as a tool error naming the refused command and the allowed ones, and nothing runs

#### Scenario: No command
- **WHEN** the arguments are empty
- **THEN** the call fails as a tool error and nothing runs

#### Scenario: A flag that runs a program or writes elsewhere
- **WHEN** the arguments include `-exec`, `-toolexec`, `-vettool`, `-ldflags`, `-gcflags`, `-C`, `-overlay`, `-modfile`, `-o`, `-args`, a profile flag, any `-test.*` flag, or the `--` terminator, in either the `-flag value` or the `-flag=value` form
- **THEN** the call fails as a tool error naming the refused flag, and nothing runs

#### Scenario: A flag that is not on the list
- **WHEN** the arguments include a flag that is not allowed for that command
- **THEN** the call fails as a tool error naming it, and nothing runs

#### Scenario: Reading named variables from the Go environment
- **WHEN** a client calls `go_dist_go` with `["env"]`, `["env", "-json"]`, `["env", "-w", "GOFLAGS=-toolexec=x"]`, `["env", "-u", "GOFLAGS"]`, or the name of a variable that is not on the fixed list
- **THEN** the call fails as a tool error and nothing runs, while `["env", "GOVERSION"]` is accepted

#### Scenario: A package that is not local
- **WHEN** a package argument names a module version (`example.com/x@v1`), an absolute path, a parent directory (`../x`), or a URL
- **THEN** the call fails as a tool error naming the argument, and nothing runs, while `.`, `./...`, and `./pkg/...` are accepted

#### Scenario: A package directory that leaves the root
- **WHEN** a local package argument is a symbolic link to a directory outside the execution root, or does not exist
- **THEN** the call fails as a tool error naming the argument, and nothing runs

### Requirement: go_dist_go runs only inside the execution root
`go_dist_go` SHALL run only in the execution root or a directory inside it, where the root is the absolute directory given to `--execution-root` or, when that is omitted, the server's working directory. A directory is inside the root when, after symbolic links are resolved, it is the root or below it. Only the person who starts the server sets the root: a tool argument cannot.

#### Scenario: No directory given
- **WHEN** a client calls `go_dist_go` without `dir`
- **THEN** the command runs in the execution root

#### Scenario: A directory inside the root
- **WHEN** `dir` is an existing directory inside the execution root
- **THEN** the command runs there

#### Scenario: A directory outside the root
- **WHEN** `dir` is outside the execution root, or reaches outside it by `..` or by a symbolic link
- **THEN** the call fails as a tool error saying the directory is outside the execution root, and nothing runs

#### Scenario: The root is omitted
- **GIVEN** the server was started with `--enable go` and no `--execution-root`
- **WHEN** its working directory is a directory other than `/` or the user's home directory
- **THEN** that directory is the execution root

#### Scenario: The working directory is too broad
- **WHEN** the server is started with `--enable go`, no `--execution-root`, and its working directory is `/` or the user's home directory
- **THEN** it exits with a usage error that says to pass `--execution-root`, and serves nothing

#### Scenario: An invalid root
- **WHEN** `--execution-root` is relative, does not exist, is not a directory, or is `/` or the user's home directory
- **THEN** the server exits with a usage error and serves nothing

#### Scenario: A root without the tool
- **WHEN** `--execution-root` is given without `--enable go`
- **THEN** the server exits with a usage error and serves nothing
