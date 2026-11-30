# compatibility-docs Specification

## Purpose
States, in the README and a stability policy, the behaviors users and scripts depend on and the promises go-dist makes before 1.0, so nobody has to read the source to learn them.

## Requirements

### Requirement: Missing-version behavior is documented
The README SHALL state, in one line each, that `go-dist exec` installs a missing version unless `--no-install` is given, that `go-dist use` never installs one, and the exit status of each refusal. It SHALL say that these refusals print no `fix` hint and that `go-dist status --json` carries the `fix` fields.

#### Scenario: Reader checks what exec does with a missing version
- **WHEN** a reader looks for the behavior of `exec` with a version that is not installed
- **THEN** the README says it is installed first, and that with `--no-install` the command exits 125

#### Scenario: Reader checks what use does with a missing version
- **WHEN** a reader looks for the behavior of `use` with a version that is not installed
- **THEN** the README says it fails with exit status 3 and that `go-dist install` comes first

#### Scenario: Documented behavior drifts from the tool
- **WHEN** `exec` or `use` handles a missing version differently from what the README says, including printing a `fix` hint where the README says none is printed
- **THEN** a test fails before release

### Requirement: Supported platforms are documented
The README SHALL state the supported operating systems and architectures (Linux and macOS, amd64 and arm64) and SHALL state that Windows is not supported and is not planned.

#### Scenario: Windows user reads the README
- **WHEN** a reader looks for Windows support
- **THEN** the README says it is not supported and not planned

### Requirement: Supported shells are documented
The README SHALL name the shells `go-dist init` supports (bash, zsh, sh, fish) and the shells the installer edits a startup file for (zsh, bash, fish), and SHALL keep the two lists visibly separate. It SHALL say that `sh` (POSIX shells such as dash and ksh) gets the `PATH` step without the `go-dist` shell function, so `use`, `install`, and `uninstall` do not refresh a terminal that is already open. It SHALL say what a user of any other shell does, which is to set `PATH` by hand.

#### Scenario: Reader uses a POSIX shell such as dash
- **WHEN** a reader looks for dash or ksh
- **THEN** the README says `sh` is supported with the `PATH` step only, without the `go-dist` function, and that the installer does not edit its startup file

#### Scenario: Reader uses an unlisted shell
- **WHEN** a reader looks for nushell or PowerShell
- **THEN** the README says they are not supported by the installer or `go-dist init`, and says what to do instead

#### Scenario: Shell list drifts from the tool
- **WHEN** the shells `go-dist init` accepts differ from the shells the README names for it
- **THEN** a test fails before release

### Requirement: Pre-1.0 stability policy
A stability policy, at `docs/stability.md` and linked from the README, SHALL state what users can rely on within a minor version (commands and flags, exit statuses, the JSON `schema` number, MCP tool names), and that a default change which makes a previously working invocation fail is a breaking change even when framed as a default.

#### Scenario: Reader looks for the policy
- **WHEN** a reader follows the README's compatibility section
- **THEN** it links to `docs/stability.md`, and the link resolves

#### Scenario: Default change makes an invocation fail
- **WHEN** a release changes a default so that a call that worked before is refused, as 0.6.0 did when `go_dist_go` became opt-in
- **THEN** the policy classes it as breaking and the release is marked as breaking

#### Scenario: Default change that breaks nothing
- **WHEN** a release changes a default and every previously working invocation still works
- **THEN** the changelog entry says so, and the release is not marked as breaking

### Requirement: Breaking changes are marked by commit convention
The stability policy and CONTRIBUTING.md SHALL state that a breaking change is marked by a `!` after the commit type or a `BREAKING CHANGE:` footer in a commit message, because Release Please turns that into a **BREAKING** changelog entry, and that the marker belongs in a commit message, not only in the pull request description.

#### Scenario: Contributor makes a breaking change
- **WHEN** a contributor changes a stable surface
- **THEN** CONTRIBUTING.md tells them to mark the commit with `!` or a `BREAKING CHANGE:` footer

### Requirement: Missing breaking markers are caught before release
The release steps in CONTRIBUTING.md SHALL have the maintainer compare the release pull request's changelog with the changes since the last release before publishing, to catch a breaking change that lacks the marker.

#### Scenario: Marker is missing
- **WHEN** a change to a stable surface merges without the marker
- **THEN** the maintainer's pre-publication comparison of the release pull request with the merged changes flags it before the release
