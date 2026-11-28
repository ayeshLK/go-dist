# Spec Delta

## ADDED Requirements

### Requirement: Install the toolchain a project requires
When run with no version inside a Go module or workspace, `install` SHALL determine the toolchain that Go's own startup selection would switch to, install it if it is missing, and make its `go<version>` command available, without changing the machine-wide default.

#### Scenario: Toolchain line newer than the default
- **GIVEN** the default is Go 1.25.0 and the project's `go.mod` has `toolchain go1.26.2` and Go 1.26.2 is not installed
- **WHEN** a user runs `go-dist install` in the project
- **THEN** the CLI installs Go 1.26.2, makes `go1.26.2` available, states what the project requires and why, and leaves the default at Go 1.25.0

#### Scenario: Go line newer than the default
- **GIVEN** the default is Go 1.25.0 and the project has `go 1.28` and no `toolchain` line
- **WHEN** a user runs `go-dist install` in the project
- **THEN** the CLI installs Go 1.28.0 and leaves the default unchanged

#### Scenario: Toolchain line older than the default is ignored
- **GIVEN** the default is Go 1.27.4 and the project has `go 1.30.1` and `toolchain go1.22.0`
- **WHEN** a user runs `go-dist install` in the project
- **THEN** the CLI installs Go 1.30.1, the version named by the `go` line

#### Scenario: Toolchain line between the default and the go line
- **GIVEN** the default is Go 1.27.4 and the project has `go 1.30.1` and `toolchain go1.29.0`
- **WHEN** a user runs `go-dist install` in the project
- **THEN** the CLI installs Go 1.30.1, the newer of the two lines, not Go 1.29.0

#### Scenario: Workspace takes precedence
- **GIVEN** the project is inside a workspace whose `go.work` requires a newer toolchain than the module's `go.mod`
- **WHEN** a user runs `go-dist install` in the module
- **THEN** the CLI uses the `go.work` requirement and ignores the module's own lines, and with `GOWORK=off` it uses the `go.mod` requirement instead

#### Scenario: Default already satisfies the project
- **GIVEN** the default is at least as new as every version the project requires
- **WHEN** a user runs `go-dist install` in the project
- **THEN** the CLI installs nothing, says the project is satisfied by the default, and exits successfully

#### Scenario: Required toolchain is already installed
- **GIVEN** the required toolchain is installed
- **WHEN** a user runs `go-dist install` in the project
- **THEN** the CLI downloads nothing, ensures the `go<version>` command exists, recreating it if it was missing, leaves the default unchanged, and exits successfully

#### Scenario: Prerelease requirement
- **GIVEN** the project requires a prerelease toolchain such as `toolchain go1.28rc1`
- **WHEN** a user runs `go-dist install` in the project
- **THEN** the CLI installs that prerelease by name

#### Scenario: Toolchain switching is disabled in the project
- **GIVEN** the project has `toolchain default` and a `go` line newer than the default
- **WHEN** a user runs `go-dist install` in the project
- **THEN** the CLI installs nothing, explains that Go will not switch toolchains for this project, and exits with an error

#### Scenario: No default is set but a Go on PATH satisfies the project
- **GIVEN** no machine-wide default is set and the `go` found on `PATH` is at least as new as the project requires
- **WHEN** a user runs `go-dist install` in the project
- **THEN** the CLI installs nothing and says the project is satisfied by that Go

#### Scenario: No default is set and no Go is available
- **GIVEN** no machine-wide default is set and no `go` is found on `PATH`
- **WHEN** a user runs `go-dist install` in a project that requires a toolchain
- **THEN** the CLI installs the toolchain without setting a default and tells the user to run `go-dist use <version>` to get a `go` command

#### Scenario: Managed commands are not on PATH
- **GIVEN** the managed `bin` directory is not on `PATH`
- **WHEN** a user runs `go-dist install` in a project and a toolchain is installed or already present
- **THEN** the CLI prints the PATH guidance, because Go finds the toolchain only through `PATH`

#### Scenario: GOTOOLCHAIN prevents Go from using the toolchain
- **GIVEN** the `GOTOOLCHAIN` environment variable is `local` or a bare toolchain name such as `go1.29.1`
- **WHEN** a user runs `go-dist install` in a project that requires a newer toolchain
- **THEN** the CLI still installs it and warns that Go will not select it for this project

#### Scenario: GOTOOLCHAIN forms that allow switching
- **GIVEN** the `GOTOOLCHAIN` environment variable is unset, `auto`, `path`, `local+auto`, or `local+path`
- **WHEN** a user runs `go-dist install` in a project that requires a newer toolchain
- **THEN** the CLI installs it without a warning

#### Scenario: GOTOOLCHAIN names a starting toolchain
- **GIVEN** the `GOTOOLCHAIN` environment variable is `<name>+auto` or `<name>+path`
- **WHEN** a user runs `go-dist install` in a project
- **THEN** the CLI compares the project's requirement with `<name>`, the toolchain Go starts from, and not with the default

#### Scenario: Invalid toolchain line
- **GIVEN** the project's `go.mod` has `toolchain local`
- **WHEN** a user runs `go-dist install` in the project
- **THEN** the CLI reports that the toolchain line is invalid, as Go does, and installs nothing

#### Scenario: Not inside a project
- **WHEN** a user runs `go-dist install` with no version outside any Go module or workspace
- **THEN** the CLI exits with an error saying a version is required or the command must run inside a Go module or workspace

#### Scenario: Required version is unavailable
- **GIVEN** the project requires a version that is not available for the current platform
- **WHEN** a user runs `go-dist install` in the project
- **THEN** the CLI reports that the version cannot be installed and changes nothing
