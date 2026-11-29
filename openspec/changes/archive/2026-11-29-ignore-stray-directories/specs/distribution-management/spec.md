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
- **GIVEN** the managed versions directory contains a directory whose name does not have the form of a Go version, such as `weird`, even if it holds a `bin/go`
- **WHEN** a user requests the distribution list
- **THEN** it is not listed, and the recognized versions are listed as before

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
- **GIVEN** a directory with a Go toolchain whose name does not have the form of a Go version, such as `weird`
- **WHEN** a user runs `go-dist uninstall weird`
- **THEN** the CLI reports an invalid Go version, removes nothing, and leaves the directory for the user to delete, and it is never chosen as the fallback default

#### Scenario: Strays do not count as remaining
- **GIVEN** the last real version is installed beside a stray directory
- **WHEN** a user uninstalls that version
- **THEN** the output says no managed Go distributions remain and no default is set, and the stray directory is left alone

#### Scenario: Name that cannot be removed
- **WHEN** a user runs `go-dist uninstall` with a name that contains a path separator, starts with a dot, or names a symbolic link
- **THEN** the CLI reports that it is not a valid installed version and removes nothing

#### Scenario: Deleting the files fails
- **GIVEN** the version has been renamed for deletion but deleting its files fails
- **WHEN** a user runs `go-dist uninstall`
- **THEN** the CLI exits with an error that names the leftover directory, says it is safe to delete and that a later go-dist command removes it automatically, and the default is valid

#### Scenario: Wrong number of arguments
- **WHEN** a user runs `go-dist uninstall` with no version or with more than one
- **THEN** the CLI reports the correct usage and exits with an error

