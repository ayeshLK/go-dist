## Context

See proposal.md. Everything here is prose, so the decisions are about layout. Two tests read the docs: `readme_test.go` requires that the README name `GODIST_HOME` (and that every `GODIST_` name it uses is documented in `go-dist help` or the installer scripts), and that every `go-dist <command>` at the start of a line in the For agents fenced blocks has a help page.

## Decisions

- **The README keeps a Troubleshooting heading.** The nav bar links to `#troubleshooting`; keeping a short section under that heading avoids a dead anchor and makes the pointer visible where readers look for it. The pointer names the topics so it is not a bare "see here".
- **Troubleshooting text moves verbatim.** Only a title and one intro line are added. Rewording belongs to a different change, and moving it unchanged keeps the diff reviewable.
- **`GODIST_HOME` stays named in the README** through the sentence about `go-dist help` in Quick start, so the drift test still passes without relaxing it. The troubleshooting entry about the home also names it; the new document is not checked by the test.
- **For agents: table for the prose, fences for the commands.** The table is the scannable part; the commands also appear in fenced blocks, because commands inside a table are not scanned by `agentCommands`, and the drift check is worth keeping.
- **`docs/` is a new directory** for guides that would crowd the README. Existing top-level files (`AGENTS.md`, `SECURITY.md`, `CONTRIBUTING.md`) stay where they are.
- **The `nvm` mention in `help.go`** is removed rather than reworded: "takes effect right away" says what the reader needs.

## Risks / Trade-offs

- A reader who arrives from an old link to a README anchor finds a pointer instead of the entries. Acceptable: one more click, and the anchor still exists.
- The table's commands get no automated check beyond the fenced copies. The fenced blocks repeat the same commands to keep that check meaningful.
