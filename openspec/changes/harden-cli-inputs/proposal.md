## Why

Review findings on issue #64 show the CLI treats its arguments inconsistently. `go-dist use go1.25.0` reports "Using Go go1.25.0", while `install` reports the cleaned version. `go-dist install --bogus` and `go-dist install a b` create `~/.go-dist` before failing, although `list`, `use`, and `uninstall` validate first. Versions are validated in three places with three rules: `install .hidden` is accepted and goes to the network ("Go .hidden is unavailable") while `uninstall .hidden` is rejected as invalid, and `install 1.26` says "unavailable" with no hint that a full version such as 1.26.2 is needed.

## What Changes

- One version parser, used by `install`, `use`, and `uninstall`: it accepts an optional `go` prefix and surrounding whitespace, accepts exactly the shapes of real Go versions (major and minor, optional patch, optional prerelease, each number bounded), and rejects everything else as an invalid version before any network or filesystem access. For Go 1.21 and later a version with neither a patch nor a prerelease gets a hint to use a full version and to run `go-dist list`.
- `install`, `use`, and `uninstall` report the cleaned version (`1.25.0`), whichever way it was typed.
- Every command validates its arguments before it creates the go-dist home, so `install --bogus` and `install a b` create nothing.
- Fix four small review items at the same time: the duplicated "The verified download stays installed" comment in `store.go`, the redundant `err == context.Canceled` test in `main.go`, the deprecated `tar.TypeRegA` in `extract.go`, and CI running every check twice on pull request branches (restrict `push` to `master`).

## Capabilities

### New Capabilities

### Modified Capabilities
- `distribution-management`: adds requirements for uniform version validation, reporting the cleaned version, and validating arguments before anything is created.

## Impact

- `main.go`, `store.go`, `uninstall.go`, `project.go` (the version parser), `extract.go`, `.github/workflows/ci.yml`, and their tests.
- Error text for a malformed version becomes uniform; `install .hidden` and similar inputs now fail locally instead of reaching the network.
- No change to the layout of the go-dist home or to any successful command's effect.
