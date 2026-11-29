## Why

The README is the project's front door and it is 3,200 words of reference with a one-sentence intro, no demonstration of the tool, no navigation, and 50 lines of install and verification before a reader sees go-dist do anything. The GitHub repository has no description or topics, so it is hard to find. At the same time `go-dist help` is a single flat block: `go-dist help use` just reprints it, and `go-dist use --help` treats `--help` as a version name and fails with "Go --help is not installed". go-dist is a small tool, so the README can be short, but only if the command reference lives in the CLI, where the developer already is.

## What Changes

- Rewrite `README.md` as one short page (target about 120 lines, with no `docs/` folder): centered title, tagline, release, CI, and license badges, a navigation row, a terminal transcript in the style of nvm (`install`, `use`, `go version`), a few "why go-dist" bullets, install, a four-line quick start, per-project versions in a few lines, troubleshooting (`command not found: go`, IDEs and non-interactive programs, `GODIST_HOME`, opt-outs), short verify, update, and uninstall sections, and links to Contributing, Security, and License. Remove the stale statement that the one-liners only work after the first release.
- Move the by-hand release verification commands and the internals that matter for trust (extraction hardening, atomic default switch) to `SECURITY.md`, and flip the links that point from `SECURITY.md` to the README. Drop the remaining internals (link layout, locking details) from the README; they stay discoverable through `go-dist help`.
- Make `go-dist help` the command reference: `go-dist help <command>` and `go-dist <command> --help` print a page for that command (usage, what it does, edge cases, example); top-level help lists the environment variables go-dist reads and drops the stale "add its bin directory to PATH when prompted" line in favor of `go-dist init`. An unknown help topic is a usage error.
- Set the repository description and topics with `gh`.
- Add tests that keep the README and the CLI from drifting: every command in the README quick start exists, and every command has a help page.

## Capabilities

### New Capabilities
- `cli-help`: how go-dist describes itself on the command line: top-level help, per-command help pages, the environment variables it documents, and the handling of `--help` and unknown topics.

### Modified Capabilities

## Impact

- `main.go` (help dispatch and text) and a new help source file with its tests.
- `README.md`, `SECURITY.md`.
- Repository metadata on GitHub (description, topics), set once with `gh`.
- No change to any command's behavior other than `--help` and `help <topic>`; one flag-shaped argument that used to be read as a version (`use --help`) is now help.
