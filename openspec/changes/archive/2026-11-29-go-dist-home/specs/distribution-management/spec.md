# Spec Delta

## ADDED Requirements

### Requirement: State lives in the go-dist home
The CLI SHALL keep all of its state in the go-dist home: the absolute directory named by `GODIST_HOME` when it is set, otherwise `.go-dist` in the user's home directory. It SHALL mark the home it creates and SHALL never use an existing directory as its home unless that directory is empty or already marked.

#### Scenario: Default location
- **GIVEN** `GODIST_HOME` is not set
- **WHEN** a user installs a version
- **THEN** the managed versions, the default link, the managed `bin` directory, scratch files, and the lock are all under `~/.go-dist`, and nothing is created in the operating system's configuration directory

#### Scenario: Overridden location
- **GIVEN** `GODIST_HOME` is set to an absolute path
- **WHEN** a user installs a version
- **THEN** all of that state is under that path and nothing is created under `~/.go-dist`

#### Scenario: Empty override
- **GIVEN** `GODIST_HOME` is set to an empty value
- **WHEN** a user runs a command that needs the go-dist home
- **THEN** it behaves as if `GODIST_HOME` were not set

#### Scenario: Relative override
- **GIVEN** `GODIST_HOME` is set to a path that is not absolute
- **WHEN** a user runs a command that needs the go-dist home
- **THEN** the CLI exits with an error that names `GODIST_HOME`, and creates and changes nothing

#### Scenario: No usable home directory
- **GIVEN** `GODIST_HOME` is not set and the user's home directory is unset, empty, or not an absolute path
- **WHEN** a user runs a command that needs the go-dist home
- **THEN** the CLI exits with an error and creates and changes nothing

#### Scenario: Trailing slash
- **GIVEN** `GODIST_HOME` ends with a slash
- **WHEN** a user runs a command that needs the go-dist home
- **THEN** it behaves as if the slash were absent

#### Scenario: Created and marked when first needed
- **GIVEN** the go-dist home does not exist
- **WHEN** a user runs `go-dist install`
- **THEN** the go-dist home is created and marked as a go-dist home, while `go-dist version` and `go-dist --help` do not create it

#### Scenario: An empty directory is adopted
- **GIVEN** `GODIST_HOME` names an existing empty directory
- **WHEN** a user runs `go-dist install`
- **THEN** the directory is marked and used as the go-dist home

#### Scenario: Parallel first runs
- **GIVEN** the go-dist home does not exist
- **WHEN** two `go-dist install` commands for different versions are started at the same time
- **THEN** both succeed and the home carries exactly one marker

#### Scenario: Interrupted creation is recovered
- **GIVEN** a run was interrupted after creating the go-dist home but before marking it, leaving an empty directory
- **WHEN** a user runs `go-dist install`
- **THEN** the directory is marked and used, without any manual repair

#### Scenario: A directory that is not a go-dist home is not adopted
- **GIVEN** `GODIST_HOME` names an existing directory that is not empty and carries no go-dist marker
- **WHEN** a user runs a command that needs the go-dist home
- **THEN** the CLI exits with an error saying the directory is not empty and is not a go-dist home, and creates and changes nothing in it

## MODIFIED Requirements

### Requirement: Select the machine-wide default
The CLI SHALL allow users to select an installed Go distribution as the machine-wide default used by ordinary `go` commands.

#### Scenario: Select an installed version
- **WHEN** a user selects an installed Go version as the default
- **THEN** subsequent ordinary `go` commands outside project-specific selection use that version

#### Scenario: Select a version that is not installed
- **WHEN** a user selects a version that is not installed through the CLI
- **THEN** the CLI reports that the version is not installed and leaves the current default unchanged

#### Scenario: Switching the default is all-or-nothing
- **GIVEN** version 1.25.0 is the default and 1.26.2 is installed
- **WHEN** switching the default to 1.26.2 fails part of the way
- **THEN** the default is still 1.25.0, with ordinary `go` commands still running 1.25.0, and the CLI exits with an error

#### Scenario: Switching from an earlier layout keeps go working
- **GIVEN** the `go` command still points straight at 1.25.0, as an earlier layout left it, the default is missing or names a different version, and 1.26.2 is installed
- **WHEN** switching the default to 1.26.2 fails
- **THEN** the `go` command still runs 1.25.0

#### Scenario: A successful switch repairs an earlier layout
- **GIVEN** the `go` command points straight at 1.25.0 while the default names 1.26.2, and 1.27.4 is installed
- **WHEN** a user switches the default to 1.27.4
- **THEN** the default is 1.27.4 and the `go` command runs 1.27.4

#### Scenario: The managed directory can be moved
- **GIVEN** a default is set
- **WHEN** the go-dist home is moved to another path
- **THEN** the `go` command and the versioned commands in its `bin` directory still run the same versions

#### Scenario: The go command follows the default
- **GIVEN** the default is switched from 1.25.0 to 1.26.2
- **WHEN** a user runs the `go` command
- **THEN** it runs 1.26.2 without the command itself having been replaced

### Requirement: Report the CLI version
The CLI SHALL provide a `version` command that prints only the version of the `go-dist` executable itself, as `go-dist <version>`, takes no arguments, and does not read or modify managed distributions or configuration.

#### Scenario: Release build
- **WHEN** a user runs `go-dist version` on a binary built for release version 0.1.0
- **THEN** the CLI prints `go-dist 0.1.0` and exits successfully

#### Scenario: Unreleased build
- **WHEN** a user runs `go-dist version` on a binary built without a release version
- **THEN** the CLI prints `go-dist 0.0.0-dev` and exits successfully

#### Scenario: No side effects
- **WHEN** a user runs `go-dist version` with no existing go-dist home
- **THEN** the CLI does not create that directory and the active default is unchanged

#### Scenario: Unexpected arguments
- **WHEN** a user runs `go-dist version` with any extra argument
- **THEN** the CLI reports the correct usage and exits with an error
