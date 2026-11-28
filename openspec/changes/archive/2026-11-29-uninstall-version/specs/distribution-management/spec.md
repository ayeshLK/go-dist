# Spec Delta

## ADDED Requirements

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
- **GIVEN** the default is recorded as 1.26.2 but the `go` command points at 1.25.0, and both are installed
- **WHEN** a user uninstalls 1.25.0
- **THEN** the `go` command is pointed at 1.26.2 again so the default works, and 1.25.0 is removed

#### Scenario: Fallback cannot be activated
- **GIVEN** the default is uninstalled while others remain, and activating the fallback fails
- **WHEN** a user runs `go-dist uninstall` for the default
- **THEN** the CLI exits with an error, removes nothing, and says the default may be partly changed and that running `uninstall` or `go-dist use` again repairs it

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
- **THEN** the CLI exits with an error that names the leftover directory and says it is safe to delete, and the default is valid

#### Scenario: Wrong number of arguments
- **WHEN** a user runs `go-dist uninstall` with no version or with more than one
- **THEN** the CLI reports the correct usage and exits with an error
