## 0. Branch

- [x] 0.1 Create or switch to a dedicated feature branch before editing files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. README and help text

- [x] 1.1 Change the README tag line to "A version manager for Go distributions.", drop "the way `nvm` does for Node" and "It never replaces a system Go installation." from the intro, and drop "like "nvm use"" from the `use` page in `help.go`. Confirm no `nvm` or "never replaces" text remains outside `openspec/changes/archive` (`grep -rniE 'nvm|never replaces' --exclude-dir=.git --exclude-dir=archive .`).
- [x] 1.2 Move the five Troubleshooting entries, wording unchanged, to `docs/troubleshooting.md` under a title and one intro line. Replace the README section with a short pointer under the same `## Troubleshooting` heading that names the topics, and check that the nav link and every relative link in both files resolve.
- [x] 1.3 Rewrite the README For agents section: a one-line pitch, a three-row table (a script or agent with a shell, diagnosing a missing `go`, an MCP client) with the use and what you get, the commands still in fenced blocks, and the link to `AGENTS.md`. Keep it to about ten lines.

## 2. Verification

- [x] 2.1 Run `go test ./...` (this covers `readme_test.go` and `help_test.go`) and `make check`, and render the README and the new document to read them once as a user would.
- [x] 2.2 Push the feature branch and open a pull request targeting `master` with a `docs:` title. Verify all CI jobs pass and record the PR URL in the handoff (https://github.com/ayeshLK/go-dist/pull/87).
