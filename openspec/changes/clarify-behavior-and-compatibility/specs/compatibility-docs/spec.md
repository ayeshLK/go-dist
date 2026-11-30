# Spec Delta

## Purpose

States, in the README and a stability policy, the behaviors users and scripts depend on and the promises go-dist makes before 1.0, so nobody has to read the source to learn them.

## ADDED Requirements

### Requirement: Missing-version behavior is documented
The README SHALL state, in one line each, that `go-dist exec` installs a missing version unless `--no-install` is given, that `go-dist use` never installs one, and the exit status of each refusal. It SHALL say that these refusals print no `fix` hint and that `go-dist status --json` carries the `fix` fields.

#### Scenario: Reader checks what exec does with a missing version
- **WHEN** a reader looks for the behavior of `exec` with a version that is not installed
- **THEN** the README says it is installed first, and that with `--no-install` the command exits 125

#### Scenario: Reader checks what use does with a missing version
- **WHEN** a reader looks for the behavior of `use` with a version that is not installed
- **THEN** the README says it fails with exit status 3 and that `go-dist install` comes first

#### Scenario: Documented behavior drifts from the tool
- **WHEN** `exec` or `use` handles a missing version differently from what the README says
- **THEN** a test fails before release

### Requirement: Supported platforms are documented
The README SHALL state the supported operating systems and architectures (Linux and macOS, amd64 and arm64) and SHALL state that Windows is not supported and is not planned.

#### Scenario: Windows user reads the README
- **WHEN** a reader looks for Windows support
- **THEN** the README says it is not supported and not planned

### Requirement: Supported shells are documented
The README SHALL name the shells go-dist supports (bash, zsh, sh, fish) and SHALL say what a user of any other shell does, which is to set `PATH` by hand.

#### Scenario: Reader uses an unlisted shell
- **WHEN** a reader looks for nushell, PowerShell, or dash
- **THEN** the README says they are not supported by the installer or `go-dist init`, and says what to do instead

#### Scenario: Shell list drifts from the tool
- **WHEN** the shells `go-dist init` accepts differ from the shells the README names
- **THEN** a test fails before release

### Requirement: Pre-1.0 stability policy
A stability policy, at `docs/stability.md` and linked from the README, SHALL state what users can rely on within a minor version (commands and flags, exit statuses, the JSON `schema` number, MCP tool names), how a breaking change is signalled, and that defaults may change before 1.0 only with a changelog entry.

#### Scenario: Breaking change is released
- **WHEN** a release changes a command, flag, exit status, JSON field, or MCP tool name that the policy lists as stable
- **THEN** the minor number rises and the changelog entry is marked as breaking

#### Scenario: Default changes before 1.0
- **WHEN** a release changes a default, such as `go_dist_go` becoming opt-in
- **THEN** the changelog entry for that release says so

#### Scenario: Reader looks for the policy
- **WHEN** a reader follows the README's compatibility section
- **THEN** it links to `docs/stability.md`, and the link resolves
