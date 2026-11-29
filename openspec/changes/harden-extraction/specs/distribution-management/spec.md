# Spec Delta

## ADDED Requirements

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
