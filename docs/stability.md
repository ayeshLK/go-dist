# Stability before 1.0

go-dist is below 1.0.0, so nothing is frozen forever. This page says what you can rely on while it is, and how a break is announced.

## What is stable within a minor version

Between releases that differ only in the patch number (0.6.0 to 0.6.1), and from one minor version to the next unless the release is marked as breaking, these keep working as documented:

- **Commands and flags**: `install`, `use`, `list`, `uninstall`, `status`, `exec`, `init`, `mcp`, `version`, `help`, with the flags `go-dist help` documents (for example `exec --no-install` and `status --for exec --json`).
- **Exit statuses**: the table in [AGENTS.md](../AGENTS.md#exit-statuses), including `exec`'s use of 125 for failures that originate in go-dist.
- **JSON output**: the `schema` number in `list`, `version`, and `status`. Fields are only added within a schema number; removing or changing one means a new number and a changelog entry.
- **MCP tool names**: `go_dist_status`, `go_dist_list`, `go_dist_install`, `go_dist_go`, `go_dist_use`, and `go_dist_uninstall`, with the arguments their descriptions document.

Human-readable output (the wording of messages, the layout of `list`) is not part of this promise. Scripts should read the exit status and the JSON.

## How a breaking change is signalled

A change that makes something above stop working is a **breaking change**. While go-dist is below 1.0.0 it raises the minor number (0.6.0 to 0.7.0), and the release's changelog entry lists it under **BREAKING CHANGES**. A patch release never contains one.

The heading comes from the commit message, not from anyone remembering to write it: a `!` after the commit type (`feat!: ...`) or a `BREAKING CHANGE:` footer. Release Please reads that when it builds the changelog. See [Versions and releases](../CONTRIBUTING.md#versions-and-releases).

## Defaults

A default can change before 1.0, and the changelog says so. The line between a default change and a breaking one is whether a call that worked before now fails.

- 0.6.0 made `go_dist_go` opt-in through `--enable go` and refused commands and flags outside its allowlist. Calls that worked before were refused, so it was a breaking change and the changelog listed it as one.
- A default that only adds behavior, or changes something no documented call depended on, needs a changelog note and is not breaking.

## What is not promised

- Anything the documentation does not describe, including the layout of the go-dist home beyond what [troubleshooting](troubleshooting.md) names.
- Behavior on platforms and shells outside the lists in the README's [Behavior and compatibility](../README.md#behavior-and-compatibility).

1.0.0 happens only when the maintainer declares it. After it, a breaking change raises the major number.
