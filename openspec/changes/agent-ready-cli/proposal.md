## Why

An agent that builds and tests Go code is a different user from a person in a terminal. It runs commands in a non-interactive shell that may never read the profile go-dist sets up, often several at once (one per git worktree), and it has to read results and branch on exit codes. go-dist today serves a person: its output is prose, every failure exits 1, `go-dist use` changes one machine-wide default that parallel agents would fight over, and nothing tells an agent how to use it. The goal is for an agent to run a build or test under a chosen Go version, and to diagnose a missing or wrong `go`, without scraping text or changing shared state.

## What Changes

- Add `go-dist exec <version> -- <command> [args…]`: run one command with the chosen Go's `bin` first on `PATH`, its `GOROOT`, and `GOTOOLCHAIN=local` (so the project's own toolchain line cannot swap it), installing the version first when it is missing (`--no-install` refuses instead). It changes no default and passes the command's exit status through. Its own failures use exit status 125.
- Add `go-dist status`: a read-only report of the managed default and installed versions, which `go` this shell would run and whether it is the managed one, and what the current project requires and whether that is satisfied, with a concrete fix for each problem.
- Add `--json` to `list`, `version`, and `status`: one JSON object on standard output with a `schema` number; errors stay plain text on standard error.
- Document and use distinct exit statuses: 1 failure, 2 usage or invalid argument, 3 not installed, 4 the network or release list unavailable, 5 `status` found a problem; 130 and 143 for signals as today.
- Teach agents how to use it: an `AGENTS.md`, a README section, help pages for the new commands, and a drift test that keeps them honest.
- Out of scope: an MCP server (a later change that wraps these commands), and `use` for agents (the guidance is to prefer `exec`).

## Capabilities

### New Capabilities
- `scoped-execution`: running a command under a chosen Go version without changing the default or the shell.
- `status-report`: the read-only diagnostic of the managed state, the shell, and the project.
- `machine-readable-output`: the `--json` contract and the documented exit statuses.

### Modified Capabilities
- `cli-help`: the top-level help lists the new commands and the exit statuses, and every new command has a page.

## Impact

- New files for `exec`, `status`, and the JSON and exit-status handling; changes in `main.go`, `list.go`, `help.go`.
- `AGENTS.md`, `README.md`, and the README drift test.
- Existing commands keep their text output and behavior; only the exit status of some failures changes from 1 to a more specific value, which is a compatible refinement for anything that tested for non-zero.
