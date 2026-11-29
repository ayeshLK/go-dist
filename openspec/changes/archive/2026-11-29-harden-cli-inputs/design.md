## Context

See proposal.md. Three things decide today whether a version argument is acceptable: `cleanVersion` in `main.go` (a blacklist of `/`, `\`, and `..`), an extra `HasPrefix(v, ".")` in `uninstall`, and the strict `goVersionRE` behind `parseGoVersionOrdered` in `project.go`, which only list and project code use. `install` calls `newStoreContext` before it parses its flags, so a usage error has already created the home. `use` prints `args[1]` after `store.use` cleans it internally.

## Goals / Non-Goals

**Goals:**
- One parser, one error, used by every command that takes a version.
- No filesystem or network effect from a bad argument.

**Non-Goals:**
- Accepting new version syntaxes (`1.26` as "latest 1.26.x", `go1.26`-style aliases). That is a separate feature (issue #12).
- Changing what project toolchain lines mean; `project.go` keeps one shared pattern, tightened only as described below.

## Decisions

### `parseVersion` replaces `cleanVersion`

A new `parseVersion(s string) (string, error)` trims whitespace, removes one leading `go`, and requires the result to match the shared version pattern and to carry a minor (so `1` and `1rc1` are rejected), returning the cleaned string. The shared pattern in `project.go` is tightened in the same change: every number is bounded to six digits (so a 5,000-digit argument is invalid instead of reaching the file system as an over-long name, and the `strconv.Atoi` range error `parseGoVersionOrdered` ignores can no longer occur), and a patch may be combined with a prerelease, because the release list contains `go1.9.2rc2`, which the old pattern rejects. `list`, `install`, and project parsing share the same pattern, so they benefit too. `cleanVersion` and the leading-dot special case in `uninstall` are deleted, so there is one source of truth and a hidden or path-like name cannot pass. The regular expression is the safer choice over the old blacklist because it allows only what real versions look like.

Alternative: keep `cleanVersion` and add the dot check everywhere. Rejected: it leaves two rules and keeps `install .hidden` reaching the network on any name the blacklist forgets.

### Ordering once a patch and a prerelease coexist

`compareGoVersions` orders by major, minor, patch, then `strings.Compare` on the prerelease kind, so an empty kind (a release) sorts before `rc`. That is right for a language version with no patch (`1.21 < 1.21rc1`, as Go orders them) but wrong once a patch is present: `1.9.2` would sort below `1.9.2rc2`. Accepting `1.9.2rc2` makes that case reachable (it feeds `list` ordering, `nextDefault`, and the project comparisons), so the kind comparison depends on whether a patch is present: with a patch, a release sorts after its prereleases (`1.9.2rc2 < 1.9.2`); without one it keeps today's order.

### The hint for a missing patch component

From Go 1.21 on, a release always has a patch (`1.21.0`), so `1.26` can never be downloaded. `parseVersion` itself stays purely syntactic; `install`, `use`, and `uninstall` ask a small helper whether the parsed version is a 1.21-or-later version with no patch and no prerelease and, if so, return the hint error. Release candidates such as `1.27rc1` have no patch and are real releases, and versions before 1.21 (`1.20`) are real releases, so both pass through. `uninstall` reports the same invalid-version error with the hint, not a "not installed" warning: no directory can exist under a name that is never a release, so there is nothing to converge on. The hint says what to type, not what the newest patch is, because that needs the network.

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

- [A stricter parser rejects an input that used to work] → Inputs the old checks let through (`1`, `1rc1`, `.hidden`, over-long numbers) failed later at the network or the file system. On the official release list the one real release the old pattern rejected, `go1.9.2rc2`, is accepted by the tightened pattern, so it can still be installed, selected, and uninstalled. Tests pin the accepted forms, including that release.
- [`use` and `uninstall` act on names that exist on disk, which the release grammar might not cover] → Every name on the official release list matches the pattern except `go1`, the 2012 original, which is deliberately invalid because a minor is required (`1` is not worth a special case); a test checks a hand-picked table of real historical names (`1.0`, `1.9.2rc2`, `1.20rc3`, `1.21.0`, `1.27rc1`) and pins `1` as invalid.
- [Restricting `push` to `master` stops CI on a branch with no pull request] → Intended; a pull request is the review path, and release branches open pull requests too.

## Migration Plan

None. Nothing stored changes.
