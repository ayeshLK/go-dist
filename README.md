<div align="center">

# go-dist

**A version manager for Go distributions.**

[![Latest release](https://img.shields.io/github/v/release/ayeshLK/go-dist)](https://github.com/ayeshLK/go-dist/releases/latest) [![CI](https://github.com/ayeshLK/go-dist/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/ayeshLK/go-dist/actions/workflows/ci.yml) [![License: Apache 2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

[Website](https://ayeshlk.github.io/go-dist/) · [Install](#install) · [Quick start](#quick-start) · [Per-project versions](#per-project-versions) · [For agents](#for-agents) · [Compatibility](#behavior-and-compatibility) · [Troubleshooting](#troubleshooting) · [Uninstall](#uninstall) · [Security](SECURITY.md) · [Contributing](CONTRIBUTING.md)

</div>

`go-dist` installs official Go releases in a directory you own and lets you pick the one your terminal runs.

```sh
$ go-dist install 1.26.2
Installed Go 1.26.2 in ~/.go-dist/versions
Using Go 1.26.2 as the machine-wide default
$ go version
go version go1.26.2 darwin/arm64
$ go-dist install 1.25.0
Installed Go 1.25.0 in ~/.go-dist/versions
Using Go 1.25.0 as the machine-wide default (was 1.26.2)
$ go version
go version go1.25.0 darwin/arm64
$ go-dist use 1.26.2
Using Go 1.26.2 as the machine-wide default
$ go version
go version go1.26.2 darwin/arm64
```

- **No `sudo`, no system changes.** Everything lives in `~/.go-dist`; existing Go installations are left alone.
- **Verified.** Downloads are checked against the official SHA-256, and releases of go-dist itself are signed ([details](SECURITY.md)).
- **Plays well with `go.mod`.** `go-dist install` inside a project installs the toolchain its `go` and `toolchain` lines ask for.

## Install

```sh
curl -fsSL https://github.com/ayeshLK/go-dist/releases/latest/download/install.sh | bash
```

Needs `bash`, `curl`, and [`cosign`](https://docs.sigstore.dev/cosign/system_config/installation/). The script picks your platform (Linux or macOS, amd64 or arm64), verifies the signature and checksum, and installs `go-dist` into `~/.local/bin` (`GODIST_INSTALL_DIR` changes it).

It also adds one marked block to your shell's startup file, so `go-dist use` takes effect in the terminal you are in:

| Shell | File |
|---|---|
| zsh | `~/.zshrc` |
| bash on Linux | `~/.bashrc` |
| bash on macOS | the first of `~/.bash_profile`, `~/.bash_login`, `~/.profile` that exists, else `~/.bash_profile` |
| fish | `~/.config/fish/conf.d/go-dist.fish` |

Open a new terminal, or run `source ~/.zshrc` (your file). Set `GODIST_NO_MODIFY_PROFILE=1` to leave every profile alone, or `GODIST_PROFILE=<file>` to use another file.

**Update** by running the same command again.

A piped script runs before you can read it. To verify and read it first, see [Verify by hand](SECURITY.md#verify-by-hand). To build from source instead, run `go build -o go-dist .`.

## Quick start

```sh
go-dist install latest      # newest stable Go, made the default
go-dist list                # what is installed, and what you can install
go-dist use 1.25.0          # switch the default
go-dist uninstall 1.25.0    # remove a version
go-dist help use            # every command has a page
```

`go-dist help` is the full reference: each command's behavior and edge cases, and the environment variables go-dist reads (`GODIST_HOME` moves the go-dist home from `~/.go-dist`).

## Per-project versions

Since Go 1.21, Go picks a project's toolchain from the `go` and `toolchain` lines in `go.mod` (or `go.work`) and runs a newer one it finds as a `go<version>` command on `PATH`. `go-dist` supplies those toolchains without changing your default:

```sh
cd my-project
go-dist install
```

```text
This project requires Go 1.26.2 (toolchain line go1.26.2 in /path/my-project/go.mod), compared with Go 1.25.0 (go-dist default)
Installed Go 1.26.2 in ~/.go-dist/versions
The machine-wide default is unchanged (Go 1.25.0); Go selects Go 1.26.2 for this project automatically
```

Those lines are minimums, not pins, and Go never downgrades. To run exactly one toolchain whatever a project says, set `GOTOOLCHAIN=go1.26.2`; `GOTOOLCHAIN=local` stops switching altogether. `go-dist help install` explains how it reads a project.

## For agents

go-dist is built for AI agents and scripts as much as for people: run any Go version without touching the default, read the state as JSON, or plug it in over MCP.

| You are... | Use | You get |
|---|---|---|
| a script or agent with a shell | `go-dist exec 1.25.0 -- go test ./...` | that version for one command, with the default and your shell untouched |
| diagnosing a missing or wrong `go` | `go-dist status --for exec --json` | installed versions, the default, and a `fix` for each problem |
| an MCP client | `go-dist mcp` | status, list, and install tools over stdio, with no network port; `--enable go` adds a restricted `go` tool |

```sh
go-dist exec 1.25.0 -- go test ./...
go-dist status --for exec --json
go-dist mcp
```

Distinct exit statuses and a `schema` number in every JSON object keep results predictable. [AGENTS.md](AGENTS.md) has the details.

> **`go_dist_go` is off until you run `go-dist mcp --enable go`, and it is not a sandbox.** It accepts only `go build`, `test`, `vet`, `list`, `fmt`, `doc`, and a few read-only commands, with a fixed set of flags, inside one directory (`--execution-root`, default the server's working directory). It refuses `go run`, `go generate`, `go get`, and every flag that runs a program. But `go test` and `go build` run the project's code with the server's whole environment, including tokens and cloud credentials, so an agent that can write files can run code through it. Don't auto-approve it in your MCP client. [AGENTS.md](AGENTS.md) has the details.

## Behavior and compatibility

- **A missing version.** `go-dist exec 1.25.0 -- ...` installs it first, verified like `go-dist install`; with `--no-install` it exits 125 instead. `go-dist use 1.25.0` never installs: it exits 3, so run `go-dist install` first. Neither prints a `fix` hint; `go-dist status --json` carries the `fix` fields.
- **Platforms.** Linux and macOS, on amd64 and arm64. Windows is not supported and not planned.
- **Shells.** The installer edits the startup file of zsh, bash, and fish (the table above). `go-dist init` also supports `sh`, meaning POSIX shells such as dash and ksh: it puts the managed `go` on `PATH` but defines no `go-dist` function, so `use`, `install`, and `uninstall` do not refresh a terminal that is already open. Other shells, such as nushell and PowerShell, are not supported; put `~/.go-dist/bin` on `PATH` yourself.
- **Before 1.0.** go-dist is 0.x. Within a minor version, commands and flags, exit statuses, the JSON `schema` number, and MCP tool names keep working; a break raises the minor number and is listed under **BREAKING CHANGES** in the [changelog](CHANGELOG.md). Defaults can change with a changelog note. The [stability policy](docs/stability.md) has the details.

## Troubleshooting

Something not working? The [troubleshooting guide](docs/troubleshooting.md) covers a missing or wrong `go`, IDEs, `cron` and scripts, moving the go-dist home, and using several terminals or a container at once.

## Uninstall

```sh
curl -fsSL https://github.com/ayeshLK/go-dist/releases/latest/download/uninstall.sh | bash
```

This removes the `go-dist` executable and the block it added to your profile. Your go-dist home, with every installed Go, stays. To remove that too (this cannot be undone, and it refuses anything go-dist did not create):

```sh
curl -fsSL https://github.com/ayeshLK/go-dist/releases/latest/download/uninstall.sh | GODIST_PURGE=1 bash
```

## License

Apache License 2.0. See [LICENSE](LICENSE).
