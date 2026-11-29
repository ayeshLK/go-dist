# distribution-management Specification

## Purpose

Lets users manage multiple installed Go distributions from one CLI and choose a machine-wide default, while preserving Go's native project-level toolchain selection.

## Requirements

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

### Requirement: Preserve native project toolchain selection
The CLI SHALL set the machine-wide default without overriding Go's native project-level toolchain selection.

#### Scenario: Project selects a toolchain
- **GIVEN** a Go project whose `go.mod` or `go.work` selects a toolchain version
- **WHEN** the user runs a Go command from that project after selecting a machine-wide default
- **THEN** Go's native toolchain selection determines the toolchain used for that project

#### Scenario: No project toolchain selection applies
- **GIVEN** no project-level toolchain selection applies
- **WHEN** the user runs an ordinary `go` command after selecting a machine-wide default
- **THEN** the selected machine-wide default is used

### Requirement: Support Linux and macOS
The CLI SHALL support installing and activating Go distributions on Linux and macOS systems.

#### Scenario: Manage distributions on Linux or macOS
- **GIVEN** the CLI is running on a supported Linux or macOS system
- **WHEN** the user installs or selects a Go distribution
- **THEN** the CLI performs the requested operation using a distribution compatible with the current system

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

### Requirement: Install the latest stable release
The CLI SHALL accept the exact, case-sensitive keyword `latest` as the version for `install`, resolve it to the newest stable official Go release available for the current platform, announce the resolved version before downloading it, and then install it as it would an explicitly named version.

#### Scenario: Resolve the newest stable release
- **WHEN** a user runs `go-dist install latest`
- **THEN** the CLI prints `Resolved latest to Go <version>` for the newest stable release available for the platform, installs it, and makes it the machine-wide default

#### Scenario: Prereleases are never chosen
- **GIVEN** the release list contains a release candidate or beta that is newer than the newest stable release
- **WHEN** a user runs `go-dist install latest`
- **THEN** the CLI resolves to the newest stable release, not the prerelease

#### Scenario: Newest is chosen by version, not list order
- **GIVEN** the release list is not ordered newest first, or lists a lower version that sorts higher as text (such as 1.9.2 and 1.27.4)
- **WHEN** a user runs `go-dist install latest`
- **THEN** the CLI resolves to the highest stable version by numeric comparison

#### Scenario: Newest stable release lacks a platform archive
- **GIVEN** the newest stable release has no archive for the current platform but an older stable release does
- **WHEN** a user runs `go-dist install latest`
- **THEN** the CLI resolves to the newest stable release that has an archive for the platform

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

#### Scenario: Keyword is case-sensitive
- **WHEN** a user runs `go-dist install Latest`
- **THEN** the CLI treats it as an ordinary version, reports that it is unavailable, and leaves the active default unchanged

#### Scenario: Latest is not a selectable version
- **WHEN** a user runs `go-dist use latest`
- **THEN** the CLI reports that no version named `latest` is installed and leaves the current default unchanged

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

### Requirement: Commands are safe to interrupt and to run concurrently
The CLI SHALL leave no scratch files behind when a command is interrupted, SHALL remove scratch files left by commands that were killed once they have been quiet for a short while, and SHALL NOT remove the scratch files of a command that is still writing to them, and SHALL make commands that change the installed state run one after another so concurrent commands do not interleave.

#### Scenario: An interrupted download leaves nothing behind
- **GIVEN** `go-dist install` is downloading a release
- **WHEN** the process receives an interrupt or termination signal
- **THEN** the command stops promptly, reports that it was interrupted, exits with a non-zero status, and leaves no download or extraction files behind

#### Scenario: An interrupted extraction leaves nothing behind
- **GIVEN** `go-dist install` is unpacking a downloaded release
- **WHEN** the process receives an interrupt or termination signal
- **THEN** the command stops, and no partially unpacked toolchain remains in the managed versions

#### Scenario: Leftovers from a killed command are removed
- **GIVEN** scratch files remain from a go-dist process that no longer exists and nothing in them has changed for more than ten minutes
- **WHEN** a user runs `go-dist install` or `go-dist uninstall`
- **THEN** those scratch files are removed before the command proceeds

#### Scenario: Recent leftovers of a dead process are kept for now
- **GIVEN** scratch files remain from a process that appears not to exist, but something in them changed within the last ten minutes
- **WHEN** a user runs `go-dist install` or `go-dist uninstall`
- **THEN** those scratch files are left alone, and a later command removes them once they have been quiet for ten minutes

#### Scenario: A command in another process namespace is not mistaken for a dead one
- **GIVEN** the go-dist home is shared with a container or virtual machine, and a command running there has scratch files whose process id this system cannot see
- **WHEN** a user runs `go-dist install` or `go-dist uninstall` here
- **THEN** that command's scratch files are left alone while it keeps writing to them

#### Scenario: Old leftovers are removed
- **GIVEN** scratch files from an earlier version of go-dist that are more than a day old
- **WHEN** a user runs `go-dist install` or `go-dist uninstall`
- **THEN** they are removed

#### Scenario: A running command's scratch files are kept
- **GIVEN** another go-dist command is running and has scratch files, however old they appear
- **WHEN** a user runs `go-dist install`
- **THEN** the other command's scratch files are left alone

#### Scenario: Link leftovers from a killed switch are removed
- **GIVEN** a temporary link from changing the default remains in the managed directories from a go-dist process that no longer exists, and it was created more than ten minutes ago
- **WHEN** a user runs `go-dist install` or `go-dist uninstall`
- **THEN** that link is removed before the command proceeds

#### Scenario: A running command's temporary links are kept
- **GIVEN** another go-dist command is running and is in the middle of changing the default
- **WHEN** a user runs `go-dist install`
- **THEN** the other command's temporary links are left alone

#### Scenario: Other files in the managed directories are kept
- **GIVEN** the managed directories hold files that are not temporary links from go-dist
- **WHEN** leftovers are removed
- **THEN** those files are left alone

#### Scenario: Concurrent installs of the same version
- **GIVEN** two `go-dist install` commands for the same version run at the same time
- **WHEN** both finish
- **THEN** the version is installed once and intact, and the later command reports that it is already installed instead of failing

#### Scenario: Concurrent changes do not interleave
- **GIVEN** a `go-dist use` and a `go-dist uninstall` of the same version run at the same time
- **WHEN** both finish
- **THEN** the default names a version that is installed, or no default is set, and no link points at a removed version

#### Scenario: Waiting for another command
- **GIVEN** another go-dist command has been changing the installed state for more than 2 seconds
- **WHEN** a user runs a command that changes the installed state
- **THEN** the command says it is waiting for another go-dist command and continues when that command finishes

#### Scenario: Waiting times out
- **GIVEN** another go-dist command has held the installed state for more than 60 seconds
- **WHEN** a user runs a command that changes the installed state
- **THEN** the command fails with an error saying it timed out waiting for another go-dist command, and changes nothing

#### Scenario: A killed command does not block others
- **GIVEN** a go-dist command was killed while changing the installed state
- **WHEN** a user runs another go-dist command
- **THEN** it does not wait for the killed command

#### Scenario: Waiting can be interrupted
- **GIVEN** a command is waiting for another go-dist command
- **WHEN** the process receives an interrupt signal
- **THEN** the command stops waiting and exits without changing anything

#### Scenario: A signal during the commit step
- **GIVEN** a command has begun applying a change to the installed state
- **WHEN** the process receives an interrupt or termination signal
- **THEN** the command finishes applying the change, reports what was done, and exits with the status for that signal, leaving the installed state consistent

#### Scenario: A signal during the final delete of an uninstall
- **GIVEN** `go-dist uninstall` has removed the version from use and is deleting its files
- **WHEN** the process receives an interrupt or termination signal
- **THEN** the command stops deleting promptly, says the remaining files will be removed by a later go-dist command, and the version stays uninstalled

#### Scenario: Read-only commands never wait
- **GIVEN** another go-dist command is changing the installed state
- **WHEN** a user runs `go-dist list` or `go-dist version`
- **THEN** the command runs without waiting

### Requirement: Archives are extracted safely
The CLI SHALL install only gzip-compressed tar release archives, and SHALL reject as a whole, installing nothing and leaving no files behind, any archive that would write outside the toolchain directory it installs, leave a symbolic link pointing outside it, or carry unsafe file modes.

#### Scenario: An entry path escapes the extraction directory
- **GIVEN** a release archive with an entry whose path is absolute or climbs out of the extraction directory
- **WHEN** a user runs `go-dist install` for that release
- **THEN** the CLI reports an unsafe archive, writes nothing outside its scratch area, installs nothing, and leaves no scratch files behind

#### Scenario: An entry is written through a symbolic link
- **GIVEN** a release archive that contains a symbolic link and then a file or directory beneath it
- **WHEN** a user runs `go-dist install` for that release
- **THEN** the CLI reports an unsafe archive, writes nothing through the link, installs nothing, and leaves no scratch files behind

#### Scenario: A symbolic link escapes the toolchain
- **GIVEN** a release archive with a symbolic link that resolves to a path outside the extracted toolchain, directly, through a chain of other links, or into another part of the archive
- **WHEN** a user runs `go-dist install` for that release
- **THEN** the CLI reports an unsafe archive, installs nothing, and leaves no scratch files behind

#### Scenario: A symbolic link that cannot be resolved
- **GIVEN** a release archive with a symbolic link whose target does not exist or that forms a loop
- **WHEN** a user runs `go-dist install` for that release
- **THEN** the CLI reports an unsafe archive, installs nothing, and leaves no scratch files behind

#### Scenario: An entry lies outside the toolchain directory
- **GIVEN** a release archive with an entry that is not inside the top-level `go` directory
- **WHEN** a user runs `go-dist install` for that release
- **THEN** the CLI reports an unsafe archive, installs nothing, and leaves no scratch files behind

#### Scenario: The toolchain directory is a link
- **GIVEN** a release archive whose top-level `go` entry is a symbolic link or anything other than a directory
- **WHEN** a user runs `go-dist install` for that release
- **THEN** the CLI reports an unsafe archive, installs nothing, and leaves no scratch files behind

#### Scenario: A symbolic link inside the toolchain is kept
- **GIVEN** a release archive with a relative symbolic link that resolves to a file inside the extracted toolchain
- **WHEN** a user runs `go-dist install` for that release
- **THEN** the version is installed and the link is kept and works

#### Scenario: Unsafe file modes are normalized
- **GIVEN** a release archive whose entries carry setuid, setgid, sticky, world-writable, or no-permission modes
- **WHEN** a user runs `go-dist install` for that release
- **THEN** the installed files carry no setuid, setgid, or sticky bit, are not writable by group or other, and every file and directory remains usable by its owner

#### Scenario: A mode that would make a directory unusable
- **GIVEN** a release archive with a directory entry that has no permissions, followed by entries inside it
- **WHEN** a user runs `go-dist install` for that release
- **THEN** the archive is extracted and the installation can later be uninstalled and its scratch files removed

#### Scenario: Unsupported entry types are rejected
- **GIVEN** a release archive containing a hard link, device file, or other entry that is not a regular file, directory, or symbolic link
- **WHEN** a user runs `go-dist install` for that release
- **THEN** the CLI reports an unsupported archive entry, installs nothing, and leaves no scratch files behind

#### Scenario: Only tar archives are installable
- **GIVEN** a release whose only archive for this platform is a zip file
- **WHEN** a user runs `go-dist install` for that release
- **THEN** the CLI reports that the release is unavailable for this platform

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

### Requirement: Version arguments are validated the same way by every command
`go-dist install`, `go-dist use`, and `go-dist uninstall` SHALL validate a version the same way: with or without a leading `go` and surrounding whitespace, only the forms Go releases use are accepted, and anything else is rejected as an invalid version before any network or filesystem access. For Go 1.21 and later, a version with neither a patch nor a prerelease SHALL be rejected with a hint to give a full version and to run `go-dist list`.

#### Scenario: The accepted forms
- **WHEN** a user gives a version with a major and a minor, an optional patch, and an optional `alpha`, `beta`, or `rc` prerelease with a number, each number of at most six digits
- **THEN** the version is accepted, whether or not it exists as a release

#### Scenario: A prefix and spaces are accepted
- **WHEN** a user runs `go-dist use go1.25.0` or `go-dist uninstall " 1.25.0"`
- **THEN** the command treats the version as 1.25.0

#### Scenario: A path-like or hidden name is invalid everywhere
- **WHEN** a user gives `../x`, `.hidden`, `1.25/0`, or an empty string to `install`, `use`, or `uninstall`
- **THEN** each command reports an invalid Go version and nothing is downloaded or changed

#### Scenario: Incomplete and oversized versions are invalid
- **WHEN** a user gives `1`, `1rc1`, `go`, or a number of more than six digits to `install`, `use`, or `uninstall`
- **THEN** each command reports an invalid Go version and nothing is downloaded or changed

#### Scenario: Invalid versions fail before the network
- **WHEN** a user runs `go-dist install .hidden` with no network available
- **THEN** the error is the invalid-version error and no request was made

#### Scenario: A version with no patch component
- **WHEN** a user runs `go-dist install 1.26`
- **THEN** the CLI reports that 1.26 is not a release, suggests a full version such as 1.26.2, and points to `go-dist list`

#### Scenario: A version with no patch component to uninstall
- **WHEN** a user runs `go-dist uninstall 1.26`
- **THEN** the CLI reports the same invalid-version error with the hint to give a full version, not a "not installed" warning

#### Scenario: Prereleases are releases
- **WHEN** a user runs `go-dist install 1.27rc1` or `go-dist uninstall 1.9.2rc2`
- **THEN** the version is accepted as a possible release, because prereleases have no patch component and one historical release has both a patch and a prerelease

#### Scenario: Older releases without a patch component
- **WHEN** a user runs `go-dist install 1.20`
- **THEN** the version is accepted as a possible release, because Go versions before 1.21 have no `.0` suffix

### Requirement: Commands report the cleaned version
`go-dist install`, `go-dist use`, and `go-dist uninstall` SHALL name the version in their output in its cleaned form, without a leading `go` or surrounding whitespace, however the user typed it.

#### Scenario: Use with a prefix
- **GIVEN** Go 1.25.0 is installed
- **WHEN** a user runs `go-dist use go1.25.0`
- **THEN** the output says `Using Go 1.25.0 as the machine-wide default`

#### Scenario: Uninstall with a prefix
- **GIVEN** Go 1.25.0 is installed
- **WHEN** a user runs `go-dist uninstall go1.25.0`
- **THEN** the output says `Removed Go 1.25.0`

### Requirement: Argument errors create nothing
A command given arguments it cannot accept SHALL report the usage or invalid-version error before it creates, marks, or locks the go-dist home, and SHALL leave the machine as it was.

#### Scenario: Unknown flag and wrong arity for install
- **GIVEN** no go-dist home exists
- **WHEN** a user runs `go-dist install --bogus` or `go-dist install a b`
- **THEN** the usage error is reported and no go-dist home is created

#### Scenario: Invalid version for any command
- **GIVEN** no go-dist home exists
- **WHEN** a user runs `go-dist use ../x`, `go-dist uninstall .hidden`, or `go-dist install ""`
- **THEN** the invalid-version error is reported and no go-dist home is created
