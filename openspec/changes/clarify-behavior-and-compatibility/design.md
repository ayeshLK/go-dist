# Design

## Context

See proposal.md for motivation. The facts to document already live in code and `go-dist help`: `exec` installs unless `--no-install` (exit 125), `use` fails with exit 3, `go-dist init` supports bash, zsh, sh and fish (`supportedShells` in `shellinit.go`), and releases cover Linux and macOS on amd64 and arm64. `readme_test.go` and `site_test.go` already guard README and site claims against the tool. CONTRIBUTING.md already holds the pre-1.0 version-bump rules.

## Goals / Non-Goals

**Goals:**
- One-line answers in the README, detail in `docs/stability.md`, mirrored on the site.
- Claims that can't drift: each is checked against the tool by a test.

**Non-Goals:**
- Any CLI, JSON, or MCP behavior change, including a `fix` hint on `use`/`exec` failures.
- Windows support.

## Decisions

- **README section plus a separate stability file.** The README stays short with four one-liners; the policy needs room and is linked, as the issue suggests. Alternative: put the policy in README only. Rejected: it would crowd the landing page.
- **Stability promise scoped to a minor version.** Commands, flags, exit statuses, the JSON `schema` number and MCP tool names are stable within a minor; a break bumps the minor and is marked **BREAKING** in the changelog. Defaults may change pre-1.0 with a changelog note. This matches the existing release-please setup (`bump-minor-pre-major`), so no release config changes. CONTRIBUTING.md points to the policy instead of repeating it.
- **Windows: "not supported, not planned."** Accurate today and easy to relax later.
- **No `fix` hint added.** Documenting "no hint, check the exit status" keeps this a docs change. A hint would be a separate behavior change.
- **Drift checks reuse the shell list in code.** The README test compares the shells it names with `supportedShells`, and the site test compares the site's list with the README's.

## Risks / Trade-offs

- [A policy is a commitment] → keep it to what the tool already does and what release-please already enforces.
- [Text-matching tests are brittle] → assert on stable anchors (heading, link target, shell names, exit numbers), not whole sentences.
- [The installer edits only zsh, bash and fish profiles while `init` supports sh too] → the README says which is which rather than implying one list.
