## Purpose

Defines how go-dist runs one command under a chosen Go version without changing the machine-wide default or the user's shell, so that scripts and agents, including several at once, can use different Go versions safely.

## ADDED Requirements

### Requirement: Run a command under a chosen Go version
`go-dist exec <version> -- <command> [arguments…]` SHALL run the command with that version's `bin` directory first on `PATH`, `GOROOT` set to that version, and `GOTOOLCHAIN=local`, so that the command and anything it starts that runs `go` use exactly that version. It SHALL NOT change the machine-wide default, any link, or the shell, and the command's standard streams SHALL be its own.

#### Scenario: A command runs under the chosen version
- **GIVEN** Go 1.25.0 and 1.26.2 are installed and 1.26.2 is the default
- **WHEN** a user runs `go-dist exec 1.25.0 -- go version`
- **THEN** the command reports Go 1.25.0 and the default is still 1.26.2 afterwards

#### Scenario: Nested go commands match
- **WHEN** a user runs `go-dist exec 1.25.0 -- sh -c 'go version'`
- **THEN** the inner `go` is Go 1.25.0

#### Scenario: A project's toolchain line does not swap the version
- **GIVEN** the current module's `go.mod` has a `toolchain` line for a newer version
- **WHEN** a user runs `go-dist exec 1.25.0 -- go version`
- **THEN** the command still reports Go 1.25.0

#### Scenario: Two commands with different versions at once
- **WHEN** two `go-dist exec` commands for different installed versions run at the same time
- **THEN** each sees its own version and neither changes the default

### Requirement: The command's exit status is passed through
`go-dist exec` SHALL exit with the command's own exit status, and with `128` plus the signal number when the command is killed by a signal. When go-dist itself cannot run the command, it SHALL report the reason on standard error and exit with status 125, so that its failures are distinguishable from the command's.

#### Scenario: Success and failure of the command
- **WHEN** the command exits 0 or exits 3
- **THEN** `go-dist exec` exits 0 or 3

#### Scenario: A command that cannot be started
- **WHEN** the command is not found or is not executable
- **THEN** go-dist reports it on standard error and exits 127 or 126, as a shell does

#### Scenario: A go-dist failure
- **WHEN** the version is invalid, or `--no-install` is given for a version that is not installed
- **THEN** go-dist reports the reason on standard error and exits 125, and runs nothing

### Requirement: A missing version is installed unless refused
When the requested version is not installed, `go-dist exec` SHALL install it with the same verification as `go-dist install`, without changing the default, and then run the command. With `--no-install` it SHALL instead refuse and run nothing. Progress and messages from the installation SHALL go to standard error, never to the command's standard output.

#### Scenario: Install on demand
- **GIVEN** Go 1.25.0 is not installed
- **WHEN** a user runs `go-dist exec 1.25.0 -- go version`
- **THEN** 1.25.0 is installed, the command reports Go 1.25.0, the default is unchanged, and the command's standard output holds only its own output

#### Scenario: Refuse to install
- **GIVEN** Go 1.25.0 is not installed
- **WHEN** a user runs `go-dist exec --no-install 1.25.0 -- go version`
- **THEN** nothing is installed or run, and the exit status is 125

### Requirement: Arguments are checked before anything is created
`go-dist exec` SHALL validate its arguments (a valid version, the `--` separator, and a command) before it creates the go-dist home or downloads anything.

#### Scenario: Missing command or separator
- **GIVEN** no go-dist home exists
- **WHEN** a user runs `go-dist exec 1.25.0` or `go-dist exec 1.25.0 go version` or `go-dist exec -- go`
- **THEN** a usage error is reported with exit status 2, and no go-dist home is created
