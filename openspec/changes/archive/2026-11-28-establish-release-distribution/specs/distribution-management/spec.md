# Spec Delta

## ADDED Requirements

### Requirement: Report the CLI version
The CLI SHALL provide a `version` command that prints only the version of the `go-dist` executable itself, as `go-dist <version>`, takes no arguments, and does not read or modify managed distributions or configuration.

#### Scenario: Release build
- **WHEN** a user runs `go-dist version` on a binary built for release version 0.1.0
- **THEN** the CLI prints `go-dist 0.1.0` and exits successfully

#### Scenario: Unreleased build
- **WHEN** a user runs `go-dist version` on a binary built without a release version
- **THEN** the CLI prints `go-dist 0.0.0-dev` and exits successfully

#### Scenario: No side effects
- **WHEN** a user runs `go-dist version` with no existing go-dist configuration directory
- **THEN** the CLI does not create that directory and the active default is unchanged

#### Scenario: Unexpected arguments
- **WHEN** a user runs `go-dist version` with any extra argument
- **THEN** the CLI reports the correct usage and exits with an error
