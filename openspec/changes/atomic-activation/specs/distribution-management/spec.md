# Spec Delta

## MODIFIED Requirements

### Requirement: Install Go distributions
The CLI SHALL allow users to install a specified official Go distribution for the current machine, and a newly installed distribution SHALL become the machine-wide default.

#### Scenario: Install a supported version
- **WHEN** a user requests installation of a supported Go version that is not yet installed
- **THEN** the CLI installs that version, makes it available to the user's managed distributions, and sets it as the machine-wide default

#### Scenario: Install replaces the previous default
- **GIVEN** another installed version is the machine-wide default
- **WHEN** a user installs a new version
- **THEN** the new version becomes the default and the CLI reports which version was the default before

#### Scenario: First install has no previous default
- **GIVEN** no machine-wide default is set
- **WHEN** a user installs a version
- **THEN** the version becomes the default and the CLI does not mention a previous default

#### Scenario: Previous default is unusable
- **GIVEN** the recorded default points at a version that is no longer installed
- **WHEN** a user installs a version
- **THEN** the installation succeeds, the new version becomes the default, and the CLI does not name the missing version as the previous default

#### Scenario: PATH guidance after install
- **GIVEN** the managed `bin` directory is not on `PATH`
- **WHEN** a user installs a version
- **THEN** the CLI prints the PATH guidance after reporting the new default

#### Scenario: Versioned command is available after install
- **WHEN** a user installs a version
- **THEN** the `go<version>` command for that version is available in the managed `bin` directory without running `use`

#### Scenario: Reject an unavailable version
- **WHEN** a user requests a version that is not available for the current platform
- **THEN** the CLI reports that the version cannot be installed and does not change the active default

#### Scenario: Version is already installed
- **WHEN** a user requests installation of a version that is already installed
- **THEN** the CLI warns on its error stream that the version is already installed and suggests `go-dist use <version>`, leaves the active default unchanged, and exits successfully, even though that version may not be the default

#### Scenario: Installed but activation failed
- **WHEN** a version is installed but setting it as the machine-wide default fails
- **THEN** the CLI exits with an error stating that the version is installed, that the default is unchanged, and that `go-dist use <version>` retries it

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
- **WHEN** the go-dist config directory is moved to another path
- **THEN** the `go` command and the versioned commands in its `bin` directory still run the same versions

#### Scenario: The go command follows the default
- **GIVEN** the default is switched from 1.25.0 to 1.26.2
- **WHEN** a user runs the `go` command
- **THEN** it runs 1.26.2 without the command itself having been replaced

### Requirement: Uninstall a distribution
The CLI SHALL provide `uninstall <version>`, which removes an installed Go distribution (or an incomplete installation) and its versioned command. If the removed version was the machine-wide default, the newest stable remaining version SHALL become the default (a prerelease only if no stable version remains), and if none remains the default SHALL be cleared.

#### Scenario: Remove a version that is not the default
- **GIVEN** versions 1.25.0 and 1.26.2 are installed and 1.26.2 is the default
- **WHEN** a user runs `go-dist uninstall 1.25.0`
- **THEN** Go 1.25.0 and its `go1.25.0` command are removed, the default is still 1.26.2, and the other versions' commands are untouched

#### Scenario: Removed version is available again
- **WHEN** a user uninstalls a version that the release list offers
- **THEN** it no longer appears under Installed and appears under Available in `go-dist list`

#### Scenario: Remove the default while others remain
- **GIVEN** versions 1.27.4, 1.26.2, and 1.9.2 are installed and 1.27.4 is the default
- **WHEN** a user runs `go-dist uninstall 1.27.4`
- **THEN** 1.26.2, the newest remaining version by number, becomes the default as `go-dist use` would set it, and the output says which version is now the default

#### Scenario: Fallback prefers a stable version
- **GIVEN** the default 1.26.2, a stable 1.25.0, and a prerelease 1.28rc1 are installed
- **WHEN** a user uninstalls 1.26.2
- **THEN** 1.25.0 becomes the default, not the newer prerelease

#### Scenario: Fallback to a prerelease when nothing stable remains
- **GIVEN** the default 1.26.2 and only a prerelease 1.28rc1 otherwise installed
- **WHEN** a user uninstalls 1.26.2
- **THEN** 1.28rc1 becomes the default

#### Scenario: Remove the last version
- **GIVEN** exactly one version is installed and it is the default
- **WHEN** a user uninstalls it
- **THEN** the version and the default are removed, no default is set, the output says no managed Go distributions remain, and a `go` on the user's `PATH` is used again

#### Scenario: Inconsistent default is repaired
- **GIVEN** the default is recorded as 1.26.2 but the `go` command points straight at 1.25.0, as an earlier layout could leave it, and both are installed
- **WHEN** a user uninstalls 1.25.0
- **THEN** the `go` command is pointed at 1.26.2 again so the default works, and 1.25.0 is removed

#### Scenario: Fallback cannot be activated
- **GIVEN** the default is uninstalled while others remain, and activating the fallback fails
- **WHEN** a user runs `go-dist uninstall` for the default
- **THEN** the CLI exits with an error, removes nothing, leaves the default unchanged, and says that running `go-dist uninstall` again retries it

#### Scenario: Version is not installed
- **WHEN** a user uninstalls a version that is not installed
- **THEN** the CLI warns on its error stream that it is not installed, changes nothing, and exits successfully

#### Scenario: Incomplete removals are not listed
- **GIVEN** a previous removal was interrupted and left a hidden leftover directory
- **WHEN** a user runs `go-dist list`
- **THEN** the leftover is not listed as an installed version

#### Scenario: Incomplete installation
- **GIVEN** a directory for a version exists but has no Go toolchain in it
- **WHEN** a user runs `go-dist uninstall` for that version
- **THEN** the directory is removed and the output says an incomplete installation was removed

#### Scenario: Name that is not a Go version
- **GIVEN** a directory with a Go toolchain whose name is not a Go version, such as `weird`
- **WHEN** a user uninstalls it
- **THEN** it is removed, and it is never chosen as the fallback default

#### Scenario: Name that cannot be removed
- **WHEN** a user runs `go-dist uninstall` with a name that contains a path separator, starts with a dot, or names a symbolic link
- **THEN** the CLI reports that it is not a valid installed version and removes nothing

#### Scenario: Deleting the files fails
- **GIVEN** the version has been renamed for deletion but deleting its files fails
- **WHEN** a user runs `go-dist uninstall`
- **THEN** the CLI exits with an error that names the leftover directory and says it is safe to delete, and the default is valid

#### Scenario: Wrong number of arguments
- **WHEN** a user runs `go-dist uninstall` with no version or with more than one
- **THEN** the CLI reports the correct usage and exits with an error
