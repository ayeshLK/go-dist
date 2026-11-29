# Spec Delta

## MODIFIED Requirements

### Requirement: Uninstallation
The uninstaller SHALL remove only the installed `go-dist` executable, unless the user explicitly asks it to also remove the go-dist home with the managed Go distributions.

#### Scenario: Uninstall
- **WHEN** a user runs the uninstaller
- **THEN** the executable is removed and the go-dist home with its managed Go distributions remains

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
- **WHEN** the purge option is used and `GODIST_HOME` is set but not absolute, or it is not set and the user's home directory is unset, empty, or not absolute
- **THEN** the uninstaller exits with an error and removes nothing, not even the executable

#### Scenario: Purge refuses a link or a non-directory
- **WHEN** the purge option is used and the go-dist home exists but is a symbolic link or is not a directory
- **THEN** the uninstaller exits with an error that tells the user to remove it by hand, and removes nothing, not even the executable

#### Scenario: Purge refuses a directory that is not a go-dist home
- **WHEN** the purge option is used and the directory does not carry the go-dist marker, whatever else it contains
- **THEN** the uninstaller exits with an error saying it is not a go-dist home and that the user can remove it by hand, and removes nothing, not even the executable

#### Scenario: Purge removes a marked home
- **WHEN** the purge option is used and the directory carries the go-dist marker
- **THEN** the uninstaller removes the directory and everything in it

#### Scenario: Nothing to purge
- **WHEN** the purge option is used and the go-dist home does not exist
- **THEN** the uninstaller says there is nothing to purge, still removes the executable if present, and succeeds

#### Scenario: Purge leaves other Go installations alone
- **WHEN** the purge option is used
- **THEN** no Go installation outside the go-dist home is touched
