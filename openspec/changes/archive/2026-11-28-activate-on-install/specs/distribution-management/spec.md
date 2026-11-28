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
- **THEN** the CLI exits with an error stating that the version is installed, that the default may be partly changed, and that `go-dist use <version>` retries it
