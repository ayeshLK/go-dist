# Spec Delta

## MODIFIED Requirements

### Requirement: Uninstallation
The uninstaller SHALL remove only the installed `go-dist` executable, unless the user explicitly asks it to also remove the go-dist home with the managed Go distributions.

#### Scenario: Uninstall
- **WHEN** a user runs the uninstaller
- **THEN** the executable is removed and managed Go distributions and configuration remain

#### Scenario: Not installed
- **WHEN** the uninstaller runs and no `go-dist` executable is installed
- **THEN** it says so, removes nothing, and succeeds

#### Scenario: Piped uninstallation
- **WHEN** the uninstaller is piped into `bash`
- **THEN** it behaves as when run from a file, never waits for input, and a script cut short removes nothing

#### Scenario: Explicit purge
- **WHEN** a user runs the uninstaller with the purge option
- **THEN** it lists what it will remove, removes the executable and the go-dist home including managed Go distributions, and reminds the user to remove the managed `bin` directory from `PATH`

#### Scenario: Purge follows the go-dist home
- **WHEN** the purge option is used and `GODIST_HOME` is set to an absolute path
- **THEN** the uninstaller removes that directory and not `~/.go-dist`

#### Scenario: Purge refuses when the directory cannot be determined safely
- **WHEN** the purge option is used and `GODIST_HOME` is set but not absolute, or it is not set and the user's home directory is unset or empty
- **THEN** the uninstaller exits with an error and removes nothing, not even the executable

#### Scenario: Purge refuses a link or a non-directory
- **WHEN** the purge option is used and the go-dist home exists but is a symbolic link or is not a directory
- **THEN** the uninstaller exits with an error and removes nothing, not even the executable

#### Scenario: Purge refuses a directory that holds anything else
- **WHEN** the purge option is used and the go-dist home contains an entry that go-dist does not create
- **THEN** the uninstaller exits with an error that names the unexpected entries and removes nothing, not even the executable

#### Scenario: Purge accepts go-dist's own entries
- **WHEN** the purge option is used and the go-dist home holds only the entries go-dist creates, including a temporary link left by an interrupted switch and a Finder metadata file
- **THEN** the uninstaller removes the directory

#### Scenario: Nothing to purge
- **WHEN** the purge option is used and the go-dist home does not exist
- **THEN** the uninstaller says there is nothing to purge, still removes the executable if present, and succeeds

#### Scenario: Purge leaves other Go installations alone
- **WHEN** the purge option is used
- **THEN** no Go installation outside the go-dist home is touched
