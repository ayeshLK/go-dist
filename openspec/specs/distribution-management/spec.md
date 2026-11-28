# distribution-management Specification

## Purpose

Lets users manage multiple installed Go distributions from one CLI and choose a machine-wide default, while preserving Go's native project-level toolchain selection.

## Requirements

### Requirement: Install Go distributions
The CLI SHALL allow users to install a specified official Go distribution for the current machine.

#### Scenario: Install a supported version
- **WHEN** a user requests installation of a supported Go version
- **THEN** the CLI installs that version and makes it available to the user's managed distributions

#### Scenario: Reject an unavailable version
- **WHEN** a user requests a version that is not available for the current platform
- **THEN** the CLI reports that the version cannot be installed and does not change the active default

### Requirement: List installed distributions
The CLI SHALL list the Go distributions it manages and identify the machine-wide default.

#### Scenario: List installed versions
- **WHEN** a user requests the installed distribution list
- **THEN** the CLI displays each managed version and marks the machine-wide default

#### Scenario: No managed versions are installed
- **WHEN** a user requests the list and no managed distributions are installed
- **THEN** the CLI reports that no managed Go distributions are installed

### Requirement: Select the machine-wide default
The CLI SHALL allow users to select an installed Go distribution as the machine-wide default used by ordinary `go` commands.

#### Scenario: Select an installed version
- **WHEN** a user selects an installed Go version as the default
- **THEN** subsequent ordinary `go` commands outside project-specific selection use that version

#### Scenario: Select a version that is not installed
- **WHEN** a user selects a version that is not installed through the CLI
- **THEN** the CLI reports that the version is not installed and leaves the current default unchanged

### Requirement: Preserve native project toolchain selection
The CLI SHALL set the machine-wide default without overriding Go's native project-level toolchain selection.

#### Scenario: Project selects a toolchain
- **GIVEN** a Go project whose `go.mod` or `go.work` selects a toolchain version
- **WHEN** the user runs a Go command from that project after selecting a machine-wide default
- **THEN** Go's native toolchain selection determines the toolchain used for that project

#### Scenario: No project toolchain selection applies
- **GIVEN** no project-level toolchain selection applies
- **WHEN** the user runs an ordinary `go` command after selecting a machine-wide default
- **THEN** the selected machine-wide default is used

### Requirement: Support Linux and macOS
The CLI SHALL support installing and activating Go distributions on Linux and macOS systems.

#### Scenario: Manage distributions on Linux or macOS
- **GIVEN** the CLI is running on a supported Linux or macOS system
- **WHEN** the user installs or selects a Go distribution
- **THEN** the CLI performs the requested operation using a distribution compatible with the current system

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
