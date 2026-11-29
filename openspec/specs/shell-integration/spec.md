# shell-integration Specification

## Purpose

Defines how go-dist makes the Go version a user selected the one their terminal actually runs: shell code that puts the managed `bin` directory first, guidance when it is not, and the installer and uninstaller handling of the shell profile, so that a new terminal, or an open one that sources its profile, runs the managed `go` without any manual `PATH` editing.

## Requirements

### Requirement: Shell code puts the managed go first
`go-dist init` SHALL print shell code that puts the managed `bin` directory first on `PATH` exactly once and defines a `go-dist` function that restores that after commands which change the default, so that the selected `go` is the one the terminal runs.

#### Scenario: Supported shells
- **WHEN** a user runs `go-dist init` for `bash`, `zsh`, `sh`, or `fish`
- **THEN** it prints code for that shell and creates and changes nothing

#### Scenario: Default shell
- **GIVEN** `$SHELL` names a supported shell
- **WHEN** a user runs `go-dist init` without an argument
- **THEN** it prints code for that shell

#### Scenario: Unsupported shell
- **WHEN** a user runs `go-dist init` for a shell that is not supported, or without an argument when `$SHELL` is unsupported or unset
- **THEN** the CLI exits with an error that lists the supported shells and prints no code

#### Scenario: Managed go first
- **WHEN** the printed code is evaluated by a shell
- **THEN** the managed `bin` directory is the first entry of `PATH` and `go` resolves to the managed command

#### Scenario: Empty entries and unusual names
- **GIVEN** `PATH` holds entries with spaces or glob characters and empty entries (a leading, trailing, or doubled colon)
- **WHEN** the printed code is evaluated in bash, dash, or zsh
- **THEN** those entries are all kept in their order, the managed `bin` directory is first exactly once, and no entry is split or expanded

#### Scenario: Evaluated again
- **GIVEN** the printed code has already been evaluated
- **WHEN** it is evaluated again, as when a profile is sourced in an open terminal
- **THEN** `PATH` still holds the managed `bin` directory exactly once, first

#### Scenario: An earlier entry is moved
- **GIVEN** the managed `bin` directory is on `PATH` after another directory that holds a `go`
- **WHEN** the printed code is evaluated
- **THEN** the managed `bin` directory is first and the other `go` no longer wins

#### Scenario: Use takes effect in the same terminal
- **GIVEN** the printed code has been evaluated in a terminal
- **WHEN** the user runs `go-dist use <version>` and then `go version` in that terminal
- **THEN** `go version` reports the selected version

#### Scenario: Function behaves like the command
- **WHEN** the user runs a `go-dist` command through the defined function
- **THEN** the command receives the same arguments and the function returns the command's exit status

#### Scenario: Function does not need go-dist on PATH
- **GIVEN** the directory holding the `go-dist` executable is not on `PATH`
- **WHEN** the user runs `go-dist` through the defined function
- **THEN** the real executable runs

#### Scenario: Location follows the go-dist home
- **GIVEN** `GODIST_HOME` is set to an absolute path
- **WHEN** a user runs `go-dist init`
- **THEN** the printed code puts that home's `bin` directory first

#### Scenario: Unusable go-dist home
- **GIVEN** `GODIST_HOME` is set to a path that is not absolute, or no home directory can be determined
- **WHEN** a user runs `go-dist init`
- **THEN** the CLI exits with an error and prints no code

### Requirement: Guidance when the terminal runs another go
After a command that changes the default, the CLI SHALL tell the user how to fix it when the `go` the terminal would run is not the managed one, including a command to paste, and SHALL print nothing when the managed `go` already wins or shell integration is active.

#### Scenario: Managed bin not on PATH
- **GIVEN** the managed `bin` directory is not on `PATH`
- **WHEN** a user runs `go-dist use <version>`
- **THEN** the CLI reports the new default and then explains that `go` is not found through go-dist, with a command that adds go-dist to the user's shell profile and the way to load it in the current terminal

#### Scenario: Another go wins
- **GIVEN** the managed `bin` directory is on `PATH` after a directory that holds a `go`
- **WHEN** a user runs `go-dist use <version>`
- **THEN** the CLI names the `go` that wins and explains that `go version` will not report the selected version, with the same command

#### Scenario: Managed go wins
- **GIVEN** the first `go` on `PATH` is the managed one
- **WHEN** a user runs `go-dist use <version>`
- **THEN** the CLI prints no guidance

#### Scenario: Shell integration is active
- **GIVEN** the shell code from `go-dist init` is active in the terminal
- **WHEN** a user runs `go-dist use <version>`
- **THEN** the CLI prints no guidance, because the function restores `PATH` afterwards

#### Scenario: Command fits the shell
- **WHEN** the CLI prints the command for a user whose `$SHELL` is zsh, bash, or fish
- **THEN** the command names the profile file the installer would choose for that shell and uses the absolute path of the `go-dist` executable

#### Scenario: Commands that change the default
- **WHEN** `go-dist install <version>` changes the default, or `go-dist uninstall` activates a fallback
- **THEN** the same guidance applies as after `go-dist use`

#### Scenario: Project installs
- **GIVEN** the managed `bin` directory is not on `PATH`
- **WHEN** a user runs `go-dist install` for a project
- **THEN** the CLI prints the same guidance, because Go finds the toolchain only through `PATH`

### Requirement: The installer sets up the shell
The installer SHALL add one marked block to the user's shell profile that loads `go-dist init`, so that a new terminal, or an open one that sources the profile, runs the managed `go`, and SHALL do so idempotently, leave the rest of the profile unchanged, report what it changed, and never fail the installation because of it.

#### Scenario: Profile block added
- **WHEN** the installer succeeds and the user's shell is zsh, bash, or fish
- **THEN** one block that loads `go-dist init` is added to that shell's profile, or written to the fish configuration directory, and the installer says which file it changed and how to load it

#### Scenario: Bash on macOS reads the first of three files
- **GIVEN** the user's shell is bash on macOS
- **WHEN** the installer runs and only `~/.profile` exists, or `~/.bash_profile` exists, or `~/.bash_login` exists
- **THEN** it edits the first of `~/.bash_profile`, `~/.bash_login`, `~/.profile` that exists and creates no other file, so the files bash reads before are still read

#### Scenario: Bash on macOS with no profile
- **GIVEN** the user's shell is bash on macOS and none of those three files exists
- **WHEN** the installer runs
- **THEN** it creates `~/.bash_profile`

#### Scenario: Bash elsewhere
- **GIVEN** the user's shell is bash on another system
- **WHEN** the installer runs
- **THEN** it edits `~/.bashrc`, creating it if it does not exist

#### Scenario: Install directory off PATH
- **GIVEN** the install directory is not on `PATH`
- **WHEN** the installer runs, whether or not it sets up the profile
- **THEN** it says so, because scripts and non-interactive shells do not run the function the block defines

#### Scenario: New terminal
- **GIVEN** the installer has added the block
- **WHEN** the user opens a new terminal and runs `go-dist install <version>` and `go version`
- **THEN** `go version` reports that version without any manual `PATH` change

#### Scenario: Sourcing the profile
- **GIVEN** the installer has added the block
- **WHEN** the user sources the profile in an open terminal
- **THEN** `go` resolves to the managed command in that terminal, and sourcing the profile again leaves `PATH` unchanged

#### Scenario: Reinstall and update
- **GIVEN** the block is already in the profile
- **WHEN** the installer runs again
- **THEN** the profile still holds exactly one block, with the current path to the executable

#### Scenario: Rest of the profile untouched
- **WHEN** the installer adds or replaces the block
- **THEN** every other byte of the profile is unchanged, its permissions are kept, and a profile that is a symbolic link stays a link to the same file

#### Scenario: Created file is recorded
- **WHEN** the installer creates the profile file because it did not exist
- **THEN** the block records that the installer created the file, and a later reinstall keeps that record

#### Scenario: Opting out
- **WHEN** the installer runs with `GODIST_NO_MODIFY_PROFILE=1`
- **THEN** it changes no profile and prints the line the user can add

#### Scenario: Choosing the profile
- **WHEN** the installer runs with `GODIST_PROFILE` set to a file
- **THEN** it uses that file instead of the detected one

#### Scenario: Unknown shell
- **WHEN** the installer cannot tell which shell the user runs
- **THEN** it changes no profile and prints the line the user can add

#### Scenario: Profile cannot be written
- **WHEN** the profile cannot be read or written
- **THEN** the installer prints a warning and the line to add, and the installation still succeeds

#### Scenario: Cut-short script
- **WHEN** the installer script is cut short while being piped into `bash`
- **THEN** no profile is changed

#### Scenario: Executable removed
- **GIVEN** the block is in the profile and the `go-dist` executable has been removed
- **WHEN** a new terminal starts
- **THEN** it starts normally and prints nothing about go-dist

### Requirement: The uninstaller removes the shell setup
The uninstaller SHALL remove the block the installer added and nothing else in the profile.

#### Scenario: Block removed
- **GIVEN** the installer added the block
- **WHEN** a user runs the uninstaller
- **THEN** the block is removed, the rest of the profile is unchanged, and a new terminal starts without any trace of go-dist

#### Scenario: A file the installer created
- **GIVEN** the installer created the profile file, and nothing but whitespace is left once the block is removed
- **WHEN** a user runs the uninstaller
- **THEN** the file is removed, so a new terminal reads the same files as before the install

#### Scenario: A file that existed before
- **GIVEN** the profile existed before the install, even if it was empty
- **WHEN** a user runs the uninstaller
- **THEN** the file is kept, and it is byte-for-byte what it was before the install

#### Scenario: Install and uninstall round trip
- **WHEN** a user runs the installer and then the uninstaller
- **THEN** every profile is as it was before, including having no file at all

#### Scenario: No block
- **WHEN** the uninstaller runs and no profile holds the block
- **THEN** no profile is changed and the uninstall succeeds

#### Scenario: Fish configuration file
- **GIVEN** the installer wrote the go-dist file in the fish configuration directory
- **WHEN** a user runs the uninstaller
- **THEN** that file is removed, and a file of that name that does not carry go-dist's marker is left alone

#### Scenario: Damaged block
- **GIVEN** a profile holds the start marker of the block without its end marker
- **WHEN** a user runs the uninstaller
- **THEN** that profile is left unchanged, the uninstaller warns and names the file, and the executable is still removed
