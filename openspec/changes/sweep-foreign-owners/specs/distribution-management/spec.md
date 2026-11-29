## MODIFIED Requirements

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
