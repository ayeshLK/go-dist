## Context

See proposal.md for motivation. Today `runContext` in `main.go` treats `""`, `-h`, `--help`, and `help` as one flat `printHelp` and ignores anything after `help`; every other command parses its own arguments, so `use --help` is read as a version. Help text is a single raw string. The README carries the reference that the CLI does not. The `SECURITY.md` hand-verification instructions currently point at the README.

## Goals / Non-Goals

**Goals:**
- One place per command for its documentation, in the CLI, testable.
- A README short enough to read in a minute that never contradicts the CLI.

**Non-Goals:**
- A `docs/` folder, a man page, shell completion, or a generated site. go-dist is small; the CLI is the reference.
- Changing what any command does.
- Translating or restyling error messages.

## Decisions

### Help lives in a table in its own file

A new `help.go` holds, for each command, a record with a one-line summary (used by the top-level list) and a page body. The top-level help and every page are built from that table, so a command cannot be listed without a page, and a test iterates the table. Alternatives: separate text per call site (drifts, and the "every command has a page" test would need a second list), or `flag.FlagSet` usage output (only describes flags, and `install`, `list`, `use` have different parsing).

### Help is intercepted before commands parse their arguments

`runContext` checks, before dispatch, whether the first argument is `help` or whether any later argument is exactly `--help` or `-h`, and answers from the table. A `--help` or `-h` after `--`-less arguments is help, not data, because a version or shell name never looks like that. This also fixes `use --help`. The interception runs before the operating-system check and before any store is opened, so help works anywhere, creates nothing, and cannot take the lock. Alternative: let each command handle its own flag, which would repeat the check eight times and leave the old `use --help` behavior in any command that forgets.

### Page shape

Every page has the same four parts in the same order: `Usage:`, a short description paragraph, `Notes:` for the edge cases a reader needs (what happens when the version is not installed, offline behavior, which version becomes the default after an uninstall, what init does and does not touch), and `Example:`. Pages are plain text, wrapped at 80 columns, no color, because the output is also read in logs and pipes.

### What moves out of the README, and where it goes

| README content | Destination |
|---|---|
| Per-command behavior (list, use, install, uninstall, project install) | the command's help page |
| `GODIST_HOME`, relocation | top-level help, environment section |
| By-hand release verification | `SECURITY.md`, which already points to it |
| Extraction hardening, atomic switch | `SECURITY.md` (one paragraph each), not the README |
| `GOTOOLCHAIN` table and "How Go decides" | three or four lines in the README's per-project section and the `install` page |
| Link layout, lock and interruption details | the `install` and `use` pages where a user could be affected; otherwise dropped |

Nothing user-visible is lost: whatever a user needs in order to act is either in the README or one `go-dist help` away.

### The README never states more than help does

A test reads the README, extracts the commands in its fenced quick start and the `GODIST_*` names it mentions, and checks the commands against the help table and the names against the top-level help or, for the installer and uninstaller variables (`GODIST_PROFILE`, `GODIST_PURGE`, and so on), the scripts that document them. It does not parse prose; the README keeps the commands in code fences and the variable names in code spans so that this is reliable. The test fails when the README names a command or variable the CLI does not document.

### Hook and structure of the README

The README follows the `komposyn-lg` shape (centered title, tagline, badges, a navigation row) with the nvm-style transcript as the first content, using the real output of `install` and `use` copied from a run in an isolated home, not typed by hand. Badges: latest release, CI, and license. There is no demo GIF, because a transcript cannot go stale in a way a recording can.

### Repository metadata

The description and topics are set once with `gh repo edit`, after the README merges, and are not part of the repository's files. Topics: `golang`, `go`, `version-manager`, `cli`, `toolchain`.

## Risks / Trade-offs

- [A README test that reads Markdown is brittle] → It only reads fenced blocks under the quick-start heading and inline code spans of the form `GODIST_*`, and its failure message names the line.
- [`--help` anywhere is treated as help, so a future command that takes `--help` as data would be shadowed] → No go-dist command takes arbitrary strings after a flag-like token; the spec states the behavior and a test pins it.
- [Moving verification text to `SECURITY.md` breaks links from old README anchors and from the signed installer's printed hints] → Search the repository for anchors and for the strings the scripts print before the move, and update them in the same change.
- [A short README hides that go-dist verifies signatures] → The "why" bullets and the install section both state it in one line each, and link to `SECURITY.md`.

## Migration Plan

No data or behavior migrates. The help work ships first inside the same pull request as the README so the README never describes help that does not exist. If the README needs to be reverted, restoring the previous file is enough; the help pages stay.
