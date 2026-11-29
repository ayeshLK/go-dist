## Purpose

Defines how scripts and agents read go-dist's results: a JSON form of the reporting commands and a documented set of exit statuses, so that a caller does not have to parse prose or guess what a failure means.

## ADDED Requirements

### Requirement: A JSON form of the reporting commands
`go-dist list`, `go-dist version`, and `go-dist status` SHALL accept `--json`, and then print exactly one JSON object to standard output, containing a numeric `schema` field, and nothing else there. Human text, warnings, and errors SHALL go to standard error, so standard output stays parseable.

#### Scenario: Version
- **WHEN** a user runs `go-dist version --json`
- **THEN** standard output is one JSON object with `schema` and `version` fields

#### Scenario: List
- **GIVEN** Go 1.25.0 is installed and is the default
- **WHEN** a user runs `go-dist list --offline --json`
- **THEN** standard output is one JSON object with `schema`, `default`, and `installed` fields that name 1.25.0

#### Scenario: Warnings stay out of standard output
- **GIVEN** the release list cannot be fetched
- **WHEN** a user runs `go-dist list --json`
- **THEN** standard output is still one valid JSON object that says the available releases are unknown, the failure is on standard error, and the command succeeds

#### Scenario: Status
- **WHEN** a user runs `go-dist status --json`
- **THEN** standard output is one JSON object with `schema`, `ok`, the managed state, the shell's `go`, and the project, including a `fix` for each problem

### Requirement: Distinct exit statuses
go-dist commands SHALL exit with these statuses: 0 on success, 1 for a failure not covered below, 2 for a usage error or an invalid argument, 3 when a requested version is not installed, 4 when a needed network resource is unavailable, 5 when `go-dist status` found a problem, and 130 or 143 when interrupted by SIGINT or SIGTERM. `go-dist exec` additionally uses 125, 126, and 127 as its own requirement states, and otherwise the command's status.

#### Scenario: Usage error
- **WHEN** a user runs `go-dist use` with no version or `go-dist install --bogus`
- **THEN** the exit status is 2

#### Scenario: Invalid version
- **WHEN** a user runs `go-dist use ../x`
- **THEN** the exit status is 2

#### Scenario: Version not installed
- **WHEN** a user runs `go-dist use 1.2.3` for a version that is not installed
- **THEN** the exit status is 3

#### Scenario: Network unavailable
- **GIVEN** the release list or a download cannot be reached
- **WHEN** a user runs `go-dist install latest`
- **THEN** the exit status is 4

#### Scenario: Unchanged statuses
- **WHEN** a command succeeds, or is interrupted by SIGINT or SIGTERM
- **THEN** the exit status is 0, 130, or 143 as before

### Requirement: The statuses are documented
The exit statuses and the JSON `schema` number SHALL be documented in `go-dist help` and in `AGENTS.md`, and a change to either SHALL come with a new `schema` number or an entry in the changelog.

#### Scenario: Help lists the statuses
- **WHEN** a user reads the top-level help
- **THEN** it lists each exit status and its meaning
