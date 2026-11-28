# Spec Delta

## ADDED Requirements

### Requirement: Install the latest stable release
The CLI SHALL accept `latest` as the version for `install`, resolve it to the newest stable official Go release available for the current platform, announce the resolved version before downloading it, and then install it as it would an explicitly named version.

#### Scenario: Resolve the newest stable release
- **WHEN** a user runs `go-dist install latest`
- **THEN** the CLI prints `Resolved latest to Go <version>` for the newest stable release available for the platform, installs it, and makes it the machine-wide default

#### Scenario: Prereleases are never chosen
- **GIVEN** the release list contains a release candidate or beta that is newer than the newest stable release
- **WHEN** a user runs `go-dist install latest`
- **THEN** the CLI resolves to the newest stable release, not the prerelease

#### Scenario: Newest is chosen by version, not list order
- **GIVEN** the release list is not ordered newest first
- **WHEN** a user runs `go-dist install latest`
- **THEN** the CLI still resolves to the highest stable version

#### Scenario: Latest is already installed
- **GIVEN** the newest stable release is already installed
- **WHEN** a user runs `go-dist install latest`
- **THEN** the CLI warns on its error stream that Go `<version>` is already installed, suggests `go-dist use <version>`, leaves the active default unchanged, and exits successfully

#### Scenario: No stable release for the platform
- **GIVEN** no stable release in the release list has an archive for the current platform
- **WHEN** a user runs `go-dist install latest`
- **THEN** the CLI reports that no stable release is available for the platform, installs nothing, and leaves the active default unchanged

#### Scenario: Release list unavailable
- **GIVEN** the official release list cannot be retrieved
- **WHEN** a user runs `go-dist install latest`
- **THEN** the CLI reports the error, installs nothing, and leaves the active default unchanged

#### Scenario: Latest is not a selectable version
- **WHEN** a user runs `go-dist use latest`
- **THEN** the CLI reports that no version named `latest` is installed and leaves the current default unchanged
