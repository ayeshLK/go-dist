# machine-readable-output Specification

## Purpose

Defines how scripts and agents read go-dist's results: a JSON form of the reporting commands and a documented set of exit statuses, so that a caller does not have to parse prose or guess what a failure means.

## Requirements

### Requirement: A JSON form of the reporting commands
`go-dist list`, `go-dist version`, and `go-dist status` SHALL accept `--json`, and then print exactly one JSON object to standard output, containing a numeric `schema` field, and nothing else there. Human text, warnings, and errors SHALL go to standard error, so standard output stays parseable.

#### Scenario: Version
- **WHEN** a user runs `go-dist version --json`
- **THEN** standard output is one JSON object with `schema` and `version` fields

#### Scenario: List
- **GIVEN** Go 1.25.0 is installed and is the default
- **WHEN** a user runs `go-dist list --offline --json`
- **THEN** standard output is one JSON object with `schema`, `default`, and `installed` fields that name 1.25.0, and `available_status` is `offline`

#### Scenario: Warnings stay out of standard output
- **GIVEN** the release list cannot be fetched
- **WHEN** a user runs `go-dist list --json`
- **THEN** standard output is still one valid JSON object whose `available` is null and whose `available_status` is `unreachable`, the failure is on standard error, and the command succeeds

#### Scenario: Releases listed
- **GIVEN** the release list can be fetched
- **WHEN** a user runs `go-dist list --json`
- **THEN** `available_status` is `ok` and `available` lists the installable stable releases

#### Scenario: Status
- **WHEN** a user runs `go-dist status --json`
- **THEN** standard output is one JSON object with `schema`, `ok`, `shell_ok`, `project_ok`, the managed state, the shell's `go`, and the project, including a `fix` for each problem

#### Scenario: A result is not an error
- **WHEN** `go-dist status --json` exits with status 5
- **THEN** the full report is still on standard output, because a found problem is a result, not an error

### Requirement: Distinct exit statuses
go-dist commands other than `exec` SHALL exit with a status that says what kind of outcome occurred, from a fixed table. `go-dist exec` follows its own rule: go-dist's failures exit 125 and the command's outcome is passed through.

#### Scenario: The table
- **WHEN** a command other than `exec` finishes
- **THEN** its status is 0 for success; 1 for a failure not listed here, including a checksum mismatch and other HTTP client errors; 2 for a usage error or an invalid argument; 3 when a requested version is not installed; 4 when a network resource is unreachable or the server answered 5xx, 408, or 429, which may succeed on retry; 5 when `go-dist status` found a problem; 6 when the requested release does not exist, has no archive for this platform, or the server answered 404 or 410, which will not succeed on retry; and 130 or 143 when interrupted by SIGINT or SIGTERM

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

#### Scenario: No such release
- **GIVEN** the release list loads and has no Go 1.99.0 for this platform
- **WHEN** a user runs `go-dist install 1.99.0`
- **THEN** the exit status is 6, not 4

#### Scenario: HTTP status classes
- **WHEN** a release-list or download request is answered with 503, then with 404, then with 403
- **THEN** the exit statuses are 4, 6, and 1 respectively

#### Scenario: Checksum mismatch
- **GIVEN** a downloaded archive does not match its published checksum
- **WHEN** a user runs `go-dist install 1.25.0`
- **THEN** the install fails with exit status 1 and nothing is installed

#### Scenario: Exec uses its own rule
- **WHEN** `go-dist exec` fails inside go-dist, for any of the causes above, or the command it runs exits with 2, 3, 4, 5, or 6
- **THEN** go-dist's failures exit 125 and the command's status is passed through unchanged

#### Scenario: Unchanged statuses
- **WHEN** a command succeeds, or is interrupted by SIGINT or SIGTERM
- **THEN** the exit status is 0, 130, or 143 as before

### Requirement: The statuses are documented
The exit statuses and the JSON `schema` number SHALL be documented in `go-dist help` and in `AGENTS.md`, and a change to either SHALL come with a new `schema` number or an entry in the changelog.

#### Scenario: Help lists the statuses
- **WHEN** a user reads the top-level help
- **THEN** it lists each exit status and its meaning
