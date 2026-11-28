# Spec Delta

## RENAMED Requirements

- FROM: `### Requirement: List installed distributions`
- TO: `### Requirement: List installed and available distributions`

## MODIFIED Requirements

### Requirement: List installed and available distributions
The CLI SHALL list the Go distributions it manages, identify the machine-wide default, and list the stable releases that can be installed for the current platform, as two clearly separated sections. With `--offline` it SHALL show only the installed section and make no network request.

#### Scenario: List installed versions
- **WHEN** a user requests the distribution list
- **THEN** the CLI displays an Installed section with each managed version, newest first, and marks the machine-wide default

#### Scenario: Installed versions are ordered numerically
- **GIVEN** versions 1.9.2 and 1.27.4 are installed
- **WHEN** a user requests the distribution list
- **THEN** 1.27.4 is listed before 1.9.2

#### Scenario: Incomplete installations are not listed
- **GIVEN** the managed versions directory contains a half-finished staging directory
- **WHEN** a user requests the distribution list
- **THEN** the staging directory is not listed as a version

#### Scenario: Installed prerelease
- **GIVEN** a prerelease version is installed
- **WHEN** a user requests the distribution list
- **THEN** it appears in the Installed section

#### Scenario: Installed version missing from the release list
- **GIVEN** an installed version that the official release list no longer contains
- **WHEN** a user requests the distribution list
- **THEN** it still appears in the Installed section

#### Scenario: Unrecognized installed names
- **GIVEN** the managed versions directory contains names that are not Go versions
- **WHEN** a user requests the distribution list
- **THEN** they are listed after the recognized versions, in alphabetical order

#### Scenario: No managed versions are installed
- **WHEN** a user requests the list and no managed distributions are installed
- **THEN** the Installed section reports that no managed Go distributions are installed

#### Scenario: Available releases are grouped by minor version
- **WHEN** a user requests the distribution list and the release list can be retrieved
- **THEN** the CLI displays, after a blank line, an Available section naming the platform, with one group per minor version, newest group first, listing every stable patch release newest first

#### Scenario: Releases with no patch number
- **GIVEN** a minor version has stable releases such as 1.20 and 1.20.1 and 1.20.14
- **WHEN** a user requests the distribution list
- **THEN** the group shows `1.20` as written, after the patch releases, below the `go1.20` label

#### Scenario: Groups line up
- **WHEN** a user requests the distribution list
- **THEN** every group's versions start in the same column, set by the longest group label

#### Scenario: Available excludes installed versions
- **GIVEN** a version is installed
- **WHEN** a user requests the distribution list
- **THEN** that version appears in the Installed section and not in the Available section

#### Scenario: Available excludes prereleases
- **GIVEN** the release list contains release candidates and betas
- **WHEN** a user requests the distribution list
- **THEN** none of them appear in the Available section

#### Scenario: Available excludes releases with no archive for the platform
- **GIVEN** a stable release has no archive for the current operating system and architecture
- **WHEN** a user requests the distribution list
- **THEN** that release does not appear in the Available section

#### Scenario: The newest stable release is marked
- **WHEN** a user requests the distribution list
- **THEN** the newest stable release for the platform is marked `(latest)` wherever it appears

#### Scenario: Long groups wrap
- **GIVEN** a minor version has more patch releases than fit in 80 columns
- **WHEN** a user requests the distribution list
- **THEN** its versions continue on following lines aligned under the first version, and no line exceeds 80 columns

#### Scenario: Everything available is installed
- **GIVEN** every stable release available for the platform is installed
- **WHEN** a user requests the distribution list
- **THEN** the Available section says so

#### Scenario: No stable release for the platform
- **GIVEN** the release list contains no stable release with an archive for the platform
- **WHEN** a user requests the distribution list
- **THEN** the Available section says that no stable releases are available for the platform

#### Scenario: Release list cannot be retrieved
- **GIVEN** the official release list cannot be retrieved
- **WHEN** a user requests the distribution list
- **THEN** the CLI displays the Installed section, reports on its error stream that available releases could not be fetched and why, mentions that `--offline` skips the fetch, shows no `(latest)` marker, and exits successfully

#### Scenario: Nothing installed and no release list
- **GIVEN** no managed versions are installed and the official release list cannot be retrieved
- **WHEN** a user requests the distribution list
- **THEN** the CLI reports that no managed Go distributions are installed and, on its error stream, that available releases could not be fetched

#### Scenario: Release list is malformed
- **GIVEN** the official release list cannot be decoded
- **WHEN** a user requests the distribution list
- **THEN** the CLI treats it like an unreachable release list

#### Scenario: Offline mode
- **WHEN** a user runs `go-dist list --offline`
- **THEN** the CLI makes no network request, displays only the Installed section, shows no `(latest)` marker and no warning, and exits successfully

#### Scenario: Offline mode with nothing installed
- **GIVEN** no managed versions are installed
- **WHEN** a user runs `go-dist list --offline`
- **THEN** the Installed section reports that no managed Go distributions are installed and no Available section is shown

#### Scenario: Unexpected list arguments
- **WHEN** a user runs `go-dist list` with an unknown option or a positional argument
- **THEN** the CLI reports the correct usage and exits with an error

#### Scenario: Release list is slow
- **GIVEN** the official release list does not arrive within 30 seconds
- **WHEN** a user requests the distribution list
- **THEN** the CLI treats it as unavailable instead of waiting longer
