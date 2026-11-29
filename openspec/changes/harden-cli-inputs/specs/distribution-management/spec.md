## ADDED Requirements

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
