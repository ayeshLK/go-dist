# Spec Delta

## ADDED Requirements

### Requirement: Commands are safe to interrupt and to run concurrently
The CLI SHALL leave no scratch files behind when a command is interrupted, SHALL remove scratch files left by commands that were killed, and SHALL make commands that change the installed state run one after another so concurrent commands do not interleave.

#### Scenario: An interrupted download leaves nothing behind
- **GIVEN** `go-dist install` is downloading a release
- **WHEN** the process receives an interrupt or termination signal
- **THEN** the command stops promptly, reports that it was interrupted, exits with a non-zero status, and leaves no download or extraction files behind

#### Scenario: An interrupted extraction leaves nothing behind
- **GIVEN** `go-dist install` is unpacking a downloaded release
- **WHEN** the process receives an interrupt or termination signal
- **THEN** the command stops, and no partially unpacked toolchain remains in the managed versions

#### Scenario: Leftovers from a killed command are removed
- **GIVEN** scratch files remain from a go-dist process that no longer exists
- **WHEN** a user runs `go-dist install` or `go-dist uninstall`
- **THEN** those scratch files are removed before the command proceeds

#### Scenario: Old leftovers are removed
- **GIVEN** scratch files from an earlier version of go-dist that are more than a day old
- **WHEN** a user runs `go-dist install` or `go-dist uninstall`
- **THEN** they are removed

#### Scenario: A running command's scratch files are kept
- **GIVEN** another go-dist command is running and has scratch files, however old they appear
- **WHEN** a user runs `go-dist install`
- **THEN** the other command's scratch files are left alone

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

## MODIFIED Requirements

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
- **THEN** the CLI exits with an error that names the leftover directory, says it is safe to delete and that a later go-dist command removes it automatically, and the default is valid

#### Scenario: Wrong number of arguments
- **WHEN** a user runs `go-dist uninstall` with no version or with more than one
- **THEN** the CLI reports the correct usage and exits with an error
