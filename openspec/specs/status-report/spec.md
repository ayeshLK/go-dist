# status-report Specification

## Purpose

Defines the read-only report that tells a person or an agent whether `go` will do what they expect: what go-dist manages, which `go` the current shell would run, and what the current project requires, with a concrete fix for each problem found.

## Requirements

### Requirement: Report the managed state
`go-dist status` SHALL report the go-dist version and home, the installed versions, and the machine-wide default (or that there is none). It SHALL change nothing and create nothing, including the go-dist home.

#### Scenario: A home with versions
- **GIVEN** Go 1.25.0 and 1.26.2 are installed and 1.25.0 is the default
- **WHEN** a user runs `go-dist status`
- **THEN** the report lists both versions, marks 1.25.0 as the default, and names the go-dist home

#### Scenario: No home yet
- **GIVEN** no go-dist home exists
- **WHEN** a user runs `go-dist status`
- **THEN** the report says no versions are installed and no go-dist home is created

#### Scenario: Nothing is cleaned up
- **GIVEN** a go-dist home with a leftover of a dead command in `tmp/`
- **WHEN** a user runs `go-dist status`
- **THEN** the home is exactly as it was, including that leftover

### Requirement: Report which go this shell would run
`go-dist status` SHALL report the full path of the `go` that a command run from the current environment would use, and whether it is the one go-dist manages. When it is not, it SHALL say which `go` wins or that none is found, and give the command that fixes it for the user's shell.

#### Scenario: The managed go is first
- **GIVEN** the managed `bin` directory is first on `PATH`
- **WHEN** a user runs `go-dist status`
- **THEN** the report says this shell runs the managed `go` and reports no problem

#### Scenario: Another go wins
- **GIVEN** another `go` comes before the managed one on `PATH`
- **WHEN** a user runs `go-dist status`
- **THEN** the report names that `go`, says it is not the managed one, and gives the fix for the user's shell

#### Scenario: No go at all
- **GIVEN** no `go` is on `PATH` and the managed `bin` is not on it
- **WHEN** a user runs `go-dist status`
- **THEN** the report says no `go` is found and gives the fix

### Requirement: Report what the project requires
Inside a Go module or workspace, `go-dist status` SHALL report which file decides the toolchain, the version it requires by the same rules the CLI uses for project installation, whether that toolchain is installed, and whether Go would find it, which also needs its `go<version>` command to exist. When the requirement is not met it SHALL give the command that fixes it. Outside a project it SHALL say so and report no project problem.

#### Scenario: The requirement is installed
- **GIVEN** the project requires Go 1.26.2 and it is installed
- **WHEN** a user runs `go-dist status` in the project
- **THEN** the report shows the requirement as satisfied

#### Scenario: The requirement is missing
- **GIVEN** the project requires a version that is not installed
- **WHEN** a user runs `go-dist status` in the project
- **THEN** the report names the version, marks it as a problem, and gives `go-dist install` as the fix

#### Scenario: Installed but not findable
- **GIVEN** the required toolchain is installed but its `go<version>` command is missing
- **WHEN** a user runs `go-dist status` in the project
- **THEN** the report marks the project as a problem with `go-dist install` as the fix, and with `--for exec` it is not a problem, because exec needs only the toolchain

#### Scenario: Outside a project
- **WHEN** a user runs `go-dist status` outside any Go module or workspace
- **THEN** the report says there is no project and lists no project problem

### Requirement: The exit status says whether a problem was found
`go-dist status` SHALL exit 0 when it found no problem, 5 when it found at least one (still printing the full report), and a failure status only when it could not produce a report. It SHALL report separately whether the shell is fine and whether the project is fine, and with `--for exec` SHALL still report the shell section but not count it as a problem, because `go-dist exec` does not depend on the shell's `PATH`.

#### Scenario: No default set
- **GIVEN** no default is set, whatever `go` is or is not on `PATH`
- **WHEN** a user runs `go-dist status`
- **THEN** the shell is not counted as a problem and the report says which `go`, if any, is on `PATH`

#### Scenario: Healthy
- **WHEN** the shell runs the managed `go` and the project requirement is met
- **THEN** the exit status is 0

#### Scenario: A problem
- **WHEN** another `go` wins or the project requirement is not met
- **THEN** the full report is printed and the exit status is 5

#### Scenario: A shell that does not matter for exec
- **GIVEN** another `go` wins on `PATH` and the project requirement is met
- **WHEN** a user runs `go-dist status --for exec`
- **THEN** the report still names that `go`, marks the shell as not fine, and the exit status is 0

#### Scenario: A project problem still counts for exec
- **GIVEN** the project requirement is not met
- **WHEN** a user runs `go-dist status --for exec`
- **THEN** the exit status is 5
