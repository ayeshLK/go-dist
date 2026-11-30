# Design

## Context

`go_dist_go` (`toolGo` in `mcptools.go`) decodes `version`, `args`, `dir`, and `timeout_seconds`, checks the version is installed, and passes `args` unchanged to `runGo`. `dir` goes through `requireDir`, which accepts any existing absolute directory. The tool is `defaultOn` in the tool table. `--enable` is parsed against `mcpOptInTools` (`use`, `uninstall`) in `mcpcmd.go`. See proposal.md for why.

Two facts shape the design:

- The only parties a rogue agent cannot influence are the ones that configure the server: the MCP client's server arguments, which is where `--enable` already lives. A tool argument, a file in the repository, or a user config file are all reachable by the agent or by whoever wrote the repository.
- `go test` compiles and runs the package, so an agent that can write a `_test.go` file can run any code through it. No argument check can stop that. The design has to limit what `go_dist_go` adds beyond that, and say plainly that it cannot do more.

## Goals / Non-Goals

**Goals:**
- A call to `go_dist_go` cannot choose a program to run other than the project's own code and tests, cannot choose a module to fetch or a program to run, cannot change the Go environment or shared caches persistently, and cannot leave the execution root.
- The limits live where the agent cannot change them.
- A refusal is a readable tool error, so a well-behaved agent can correct itself.

**Non-Goals:**
- Stopping code the agent has written in the project from running through `test`, or limiting what that code can read.
- Scrubbing the inherited environment (follow-up: a minimal pass-through with `--pass-env`), narrowing the allowed set (`--go-allow`), sandboxing the process, and any change to `go-dist exec`.

## Decisions

### An allowlist, checked before anything runs

A pure function takes the argument list and returns nil or an error that names the refused item and lists what is allowed. `toolGo` calls it once the arguments, version, and directory have been validated and before anything is run. Everything not listed is refused. Rejected: a denylist of dangerous flags, because the Go tool has too many ways to run a program (`-ldflags=-extld=...`, `-toolexec`, `-exec`, `-vettool`, `-overlay`, `-modfile`, environment-setting subcommands) and a new one in a later Go release would be allowed by default.

The check is a pure function so one table-driven test can pin every accepted and refused shape, and so it can be reasoned about without running `go`.

### Each command has its own flags

A table maps each allowed command (`mod` is keyed with its second word) to the flags it accepts, and which of them take a value. Both `-flag value` and `-flag=value` are accepted, and a single or double leading dash is accepted as Go does. A flag that is not in the command's table is refused, and so are the flags the spec names, even if a future table entry would include them: that list is a second, explicit refusal list that a test pins. It includes every `-test.*` flag (`go test` hands unknown flags to the test binary, where `-test.coverprofile=/x` and `-test.outputdir` write anywhere) and the `--` terminator, after which flags are no longer parsed.

Starting set (kept small on purpose; adding a flag is cheap, removing one is not):

| Command | Flags |
|---|---|
| `test` | `-run`, `-v`, `-count`, `-race`, `-short`, `-timeout`, `-tags`, `-json`, `-cover`, `-failfast`, `-shuffle`, `-parallel`, `-vet`, `-bench`, `-benchtime`, `-skip` |
| `build` | `-v`, `-race`, `-tags`, `-trimpath` |
| `vet` | `-tags`, `-json` |
| `list` | `-json`, `-m`, `-f`, `-tags`, `-deps`, `-test` |
| `env` | no flags; only variable names from a fixed list (`GOVERSION`, `GOROOT`, `GOPATH`, `GOOS`, `GOARCH`, `GOMOD`, `GOWORK`, `GOTOOLCHAIN`, `GOCACHE`, `GOMODCACHE`). A bare `go env` and `-json` print every variable, including a `GOPROXY` URL that can carry a credential, so they are refused |
| `fmt` | `-n`, `-x` |
| `doc` | `-all`, `-short` |
| `version`, `mod verify`, `mod graph` | none |
| `mod why` | `-m` |

`list -f` takes a Go template that only reads fields, so it stays. The table in the code is the source of truth, and the spec states the categories, not each flag.

### Package arguments must be local patterns

A positional argument for a command that takes packages is accepted only if it is `.` or starts with `./`, has no `..` element, no `@`, no URL scheme, and is not absolute. Its base directory (the argument without a trailing `/...`) must also exist and, with symbolic links resolved, lie inside the resolved execution root, so `./linkdir` pointing outside the root is refused. A symbolic link met while Go walks a `...` pattern is not followed by Go, so the base directory is the only place to check.

Each command declares which kind of positional argument it accepts: packages (`build`, `vet`, `test`, `list`, `fmt`), variable names from the fixed list (`env`), and for `doc` and `mod why` a package or symbol reference: a standard-library or local package path, or a symbol such as `fmt.Println`, never an `@version` or a module path that is neither (`mod why` and `doc` can name standard-library packages, which are not local). `list -m` takes no argument. The kinds live in the same table as the flags.

### Opt-in through the existing mechanism

`go_dist_go` becomes `defaultOn: false` and `mcpOptInTools` gains `"go": "go_dist_go"`. `--enable go` works with no new parsing, the "unknown tool" error for an unlisted tool already exists, and the usage string becomes `go-dist mcp [--enable go,use,uninstall] [--execution-root DIR]`.

### `--execution-root` is a server argument, resolved once at startup

The flag is parsed with `--enable`. At startup, when `go_dist_go` is enabled, the root is `--execution-root` or the working directory, made absolute and symlink-resolved once. Startup fails with a usage error when `--execution-root` is given without `--enable go`, when it is not an existing absolute directory, and when the resulting root is `/` or the user's home directory.

Falling back to the working directory keeps `--enable go` working in clients that start servers in the project directory. The broad-root check exists because some clients start servers in `/` or the home directory, where the fallback would silently limit nothing. Rejected: requiring the flag always (more defensible, but every config then needs a path and project-scoped client configs stop being portable); a project file or tool argument to set the root (both are agent- or repository-controlled).

### The directory check resolves symbolic links

For every call, `dir` (or the root when omitted) goes through `requireDir`, then is resolved with `filepath.EvalSymlinks` and compared to the resolved root by path elements, not by string prefix (so `/work/app2` is not inside `/work/app`). It is the resolved path that is passed to the command. The check and the run happen close together, but a directory can still be swapped for a link between them; the root is a guardrail against an agent's mistakes and misuse of the tool, not a sandbox, and the docs say so.

### The guarantee is stated narrowly

The tool description, README, agent reference, and help text say what is refused and what is not: the agent cannot choose what runs beyond the project's own code, that code inherits the server's whole environment including credentials, and an agent that can write files can run code through `test`. The tool keeps its destructive and open-world annotations. The README guard test keeps requiring a `go_dist_go` warning, now worded around that guarantee.

### Tests go through the real check

The test stub currently dispatches on `$1` with verbs that are not allowed (`exit`, `sleep`, `flood`, `spawn`, and so on). Rather than adding a test-only switch that disables the check, the stub is changed to dispatch on `test -run <mode>` (and `-count <n>` for an exit status), so every runner test also exercises the real check and a regression in it fails them. Argument shapes the stub cannot express (`-ldflags`, `@version`, and so on) are covered by the table-driven test of the check itself.

## Risks / Trade-offs

- **An agent with file-write can run code through `test`, and that code reads the server's whole environment (tokens, cloud credentials, `SSH_AUTH_SOCK`)** → Stated in the spec, tool description, and docs, with the follow-up named: environment scrubbing with a minimal pass-through and a repeatable `--pass-env NAME`, and sandboxing. The tool stays destructive-annotated so clients prompt.
- **`build` and `fmt` write inside the root** → `go build` of one `main` package writes an executable into the working directory (and can overwrite a file of that name), and `go fmt` rewrites sources. Both stay inside the root, which is within the stated model, and the tool description says so.
- **`go test` and `go build` run the project's dependencies' code, fetching the modules the project's own `go.mod` already names** → An agent cannot name a new module through this tool: `get`, `mod tidy`, and `mod download` are refused, and a flag or argument cannot name one. An agent that can write an import and edit `go.mod` can still add a dependency, which is the file-write case above.
- **A future Go release adds a flag or verb that runs programs** → Both lists are allowlists, so a new flag is refused until someone adds it.
- **A common workflow is refused** (for example `go run`, `go generate`) → The error names the allowed commands; the agent can use its own shell tool, which has its own permission prompt.
- **The execution root is a symlink or the project sits under a broad root such as `/Users`** → Only `/` and the home directory are refused; a root that is merely broad is the person's choice.
- **Breaking change for clients using `go_dist_go` today** → Release notes and the commit use `feat!`; the migration is `--enable go`.

## Migration Plan

Ship in one release. A client that uses `go_dist_go` adds `go` to `--enable` and, where its working directory is `/` or the home directory, an `--execution-root`. A refused call returns an error that names the allowed commands. There is no data to migrate. Rollback is reverting the release.
