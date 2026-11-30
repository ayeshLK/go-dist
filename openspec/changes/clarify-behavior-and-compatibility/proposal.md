# Proposal

## Why

Issue #100: four basic questions are answered only by the source or `go-dist help`, not by the README or the site. Does `exec`/`use` install a missing version? Is Windows supported? Which shells work? What can users rely on before 1.0? Agents and CI scripts depend on the first and last, and 0.6.0 already changed a default (`go_dist_go` is now opt-in), so the absence of a stated policy is a real gap.

## What Changes

- Add a short "Behavior and compatibility" section to the README with a one-line answer to each question:
  - `exec` installs a missing version (exit 125 if `--no-install` forbids it); `use` never installs (exit 3); neither prints a `fix` hint, which only `status --json` carries.
  - Windows is not supported and not planned.
  - Supported shells are bash, zsh, sh and fish; in others the user sets `PATH` by hand.
  - A pre-1.0 stability policy, linked to `docs/stability.md`.
- Add `docs/stability.md`: what is stable within a minor version (commands and flags, exit statuses, the JSON `schema`, MCP tool names), how a break is signalled (minor bump plus a "Breaking" changelog entry), and which defaults may still change with a changelog note (example: `go_dist_go` opt-in in 0.6.0).
- State the supported platforms and shells on the site home page and link to the README section and the stability policy.
- Guard the new text with README and site tests so it cannot drift from the tool.

No CLI behavior, flag, exit status, or JSON field changes.

## Capabilities

### New Capabilities
- `compatibility-docs`: the README's behavior-and-compatibility answers and the pre-1.0 stability policy, and the rule that they match what the released tool does.

### Modified Capabilities
- `project-site`: the home page SHALL state supported platforms and shells and link to the compatibility section and the stability policy.

## Impact

- Docs: `README.md`, new `docs/stability.md`, `CONTRIBUTING.md` (point to the policy), `site/index.html`.
- Tests: `readme_test.go`, `site_test.go`.
- Specs: new `compatibility-docs`; delta on `project-site`.
- Out of scope: Windows support, a `fix` hint on `use`/`exec` failures, any behavior change.
