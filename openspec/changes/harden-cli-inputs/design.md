## Context

See proposal.md. Three things decide today whether a version argument is acceptable: `cleanVersion` in `main.go` (a blacklist of `/`, `\`, and `..`), an extra `HasPrefix(v, ".")` in `uninstall`, and the strict `goVersionRE` behind `parseGoVersionOrdered` in `project.go`, which only list and project code use. `install` calls `newStoreContext` before it parses its flags, so a usage error has already created the home. `use` prints `args[1]` after `store.use` cleans it internally.

## Goals / Non-Goals

**Goals:**
- One parser, one error, used by every command that takes a version.
- No filesystem or network effect from a bad argument.

**Non-Goals:**
- Accepting new version syntaxes (`1.26` as "latest 1.26.x", `go1.26`-style aliases). That is a separate feature (issue #12).
- Changing how project toolchain lines are parsed; `project.go` keeps using the same regular expression.

## Decisions

### `parseVersion` replaces `cleanVersion`

A new `parseVersion(s string) (string, error)` trims whitespace, removes one leading `go`, and requires the result to match the existing `goVersionRE` (the same shape `parseGoVersionOrdered` already enforces), returning the cleaned string. `cleanVersion` and the leading-dot special case in `uninstall` are deleted, so there is one source of truth and a hidden or path-like name cannot pass. The regular expression is the safer choice over the old blacklist because it allows only what real versions look like.

Alternative: keep `cleanVersion` and add the dot check everywhere. Rejected: it leaves two rules and keeps `install .hidden` reaching the network on any name the blacklist forgets.

### The hint for a missing patch component

From Go 1.21 on, a release always has a patch (`1.21.0`), so `1.26` can never be downloaded. `parseVersion` itself stays purely syntactic; `install` and `use` ask a small helper whether the parsed version is a 1.21-or-later version with no patch and, if so, return the hint error. Versions before 1.21 (`1.20`) are real releases and pass through. The hint says what to type, not what the newest patch is, because that needs the network.

### Validate before creating

`install` parses its flags and checks arity and the version before calling `newStoreContext`, like `use` and `uninstall` already do. A test runs every command with bad arguments against an empty `HOME` and asserts nothing was created.

### Cleaned version in output

`store.use` returns the cleaned version, and `main` prints that. `install` and `uninstall` already print cleaned values; a test pins all three with a `go` prefix and with spaces.

### Small items

- Remove the duplicated comment in `store.go`.
- Replace `errors.Is(err, context.Canceled) && err == context.Canceled` with the `==` comparison that was meant, because wrapped cancellations must keep their current handling; a test pins both a bare and a wrapped cancellation.
- Replace `tar.TypeRegA` after a test shows a tar entry written with it extracts as a regular file; Go's reader reports such entries as `TypeReg`, so the case is dead.
- In `ci.yml`, restrict `push` to `master`; pull requests keep running every check once. The release workflow is unchanged.

## Risks / Trade-offs

- [A stricter parser rejects an input that used to work] → Only syntactically impossible versions were ever accepted by accident (they failed later at the network or at "not installed"). Existing tests for valid and prerelease versions pin the accepted forms.
- [Restricting `push` to `master` stops CI on a branch with no pull request] → Intended; a pull request is the review path, and release branches open pull requests too.

## Migration Plan

None. Nothing stored changes.
