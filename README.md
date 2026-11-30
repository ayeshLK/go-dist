<div align="center">

# go-dist

**Install Go versions and switch between them in your terminal.**

[![Latest release](https://img.shields.io/github/v/release/ayeshLK/go-dist)](https://github.com/ayeshLK/go-dist/releases/latest) [![CI](https://github.com/ayeshLK/go-dist/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/ayeshLK/go-dist/actions/workflows/ci.yml) [![License: Apache 2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

[Install](#install) · [Quick start](#quick-start) · [Per-project versions](#per-project-versions) · [For agents](#for-agents) · [Troubleshooting](#troubleshooting) · [Uninstall](#uninstall) · [Security](SECURITY.md) · [Contributing](CONTRIBUTING.md)

</div>

`go-dist` installs official Go releases in a directory you own and lets you pick the one your terminal runs, the way `nvm` does for Node. It never replaces a system Go installation.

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

**Update** by running the same command again. **Pin a release** with `GODIST_VERSION`:

```sh
curl -fsSL https://github.com/ayeshLK/go-dist/releases/download/v0.2.0/install.sh | GODIST_VERSION=v0.2.0 bash
```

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

An agent or script that builds and tests Go code should not change the default. Run a command under a version instead, and read the state as JSON:

```sh
go-dist exec 1.25.0 -- go test ./...
go-dist status --for exec --json
```

`go-dist` exits with distinct statuses and prints JSON with a schema number. A client that speaks the Model Context Protocol can run it as a server instead (over stdio, with no network port):

```sh
go-dist mcp
```

[AGENTS.md](AGENTS.md) has the details, including the tools and why `go_dist_go` needs care.

## Troubleshooting

- **`command not found: go`, or the wrong `go`.** Your shell is not set up yet. `go-dist` tells you which `go` wins and prints the exact commands. To set it up by hand, put `eval "$(go-dist init)"` in `~/.zshrc`, `~/.bashrc`, or `~/.bash_profile` (fish: `go-dist init fish | source` in `~/.config/fish/conf.d/go-dist.fish`), then open a new terminal.
- **IDEs, `cron`, and scripts.** They do not read your startup file. Put `~/.go-dist/bin` first on their `PATH`.
- **Another place for the go-dist home.** Set `GODIST_HOME` to an absolute path. A directory that is not empty and not created by go-dist is refused.
- **Two terminals at once.** Fine. Commands take turns, and an interrupted install (Ctrl-C) cleans up after itself. Scratch left by a killed command is removed by the next `install` or `uninstall` once it has been untouched for ten minutes.
- **Sharing the home with a container or VM.** A bind-mounted `~/.go-dist` works: a command running on the other side keeps its scratch files as long as it keeps writing to them. This assumes the two clocks roughly agree (a VM resuming after sleep can lag), and every go-dist using the shared home must be upgraded; an older one still cleans up immediately and can remove a live install's files.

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
