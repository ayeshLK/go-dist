## Why

The README leads with a tag line that describes an action ("Install Go versions and switch between them in your terminal") rather than what go-dist is, compares it to `nvm`, and spends a sentence on what it does not do. Its troubleshooting list sits in the middle of a page people read to decide whether to install. And the For agents section, which is now a headline feature (`exec`, `status --json`, `mcp`), reads as a footnote.

## What Changes

- **Tag line and intro.** The tag line becomes "A version manager for Go distributions." The README intro and the `go-dist help use` page no longer compare go-dist to `nvm`, and the intro no longer says it never replaces a system Go installation.
- **Troubleshooting moves out.** The five troubleshooting entries move, with their wording unchanged, to `docs/troubleshooting.md`. The README keeps a `## Troubleshooting` heading (so the existing nav link still works) with a short pointer to it.
- **For agents is descriptive.** A one-line pitch and a three-row table (a script or agent with a shell, diagnosing a missing `go`, an MCP client) replace the two-sentence stub. The commands stay in fenced blocks so the README drift tests keep checking that they have help pages.
- The GitHub repository description ("...like nvm for Go") is not a file; changing it is a separate, optional `gh repo edit`.
- No change to go-dist's behavior; the only code edit is one sentence of help text.

## Capabilities

### New Capabilities

### Modified Capabilities

## Impact

- `README.md`, a new `docs/troubleshooting.md`, and one line in `help.go`.
- `readme_test.go` and `help_test.go` must keep passing: the README must still name `GODIST_HOME`, and every `go-dist <command>` in the For agents fenced blocks must have a help page.
- No runtime behavior and no spec change (`skip_specs`): no spec describes the README layout or the `nvm` comparison.
