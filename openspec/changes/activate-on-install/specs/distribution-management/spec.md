# Spec Delta

## MODIFIED Requirements

### Requirement: Install Go distributions
The CLI SHALL allow users to install a specified official Go distribution for the current machine, and a newly installed distribution SHALL become the machine-wide default.

#### Scenario: Install a supported version
- **WHEN** a user requests installation of a supported Go version that is not yet installed
- **THEN** the CLI installs that version, makes it available to the user's managed distributions, and sets it as the machine-wide default

#### Scenario: Install replaces the previous default
- **GIVEN** another managed version is the machine-wide default
- **WHEN** a user installs a new version
- **THEN** the new version becomes the default and the CLI reports which version was the default before

#### Scenario: Reject an unavailable version
- **WHEN** a user requests a version that is not available for the current platform
- **THEN** the CLI reports that the version cannot be installed and does not change the active default

#### Scenario: Version is already installed
- **WHEN** a user requests installation of a version that is already installed
- **THEN** the CLI warns that the version is already installed and suggests `go-dist use <version>`, leaves the active default unchanged, and exits successfully

#### Scenario: Installed but not activated
- **WHEN** a version is installed but cannot be set as the machine-wide default
- **THEN** the CLI exits with an error stating that the version is installed but not active
