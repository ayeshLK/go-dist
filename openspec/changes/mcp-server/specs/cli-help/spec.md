## MODIFIED Requirements

### Requirement: Top-level help
Running `go-dist` with no arguments, `go-dist help`, `go-dist --help`, or `go-dist -h` SHALL print the usage, every command with a one-line summary, the environment variables go-dist reads, the exit statuses, and the location of the go-dist home, to standard output, and exit successfully. It SHALL create and change nothing.

#### Scenario: No arguments
- **WHEN** a user runs `go-dist` with no arguments
- **THEN** the help is printed to standard output and the exit status is zero

#### Scenario: Every command is listed
- **WHEN** a user reads the top-level help
- **THEN** it lists `install`, `list`, `uninstall`, `use`, `version`, `init`, `status`, `exec`, `mcp`, and `help`, each with a one-line summary

#### Scenario: Environment variables are documented
- **WHEN** a user reads the top-level help
- **THEN** it names `GODIST_HOME` and says what it does, and it does not tell the user to edit `PATH` by hand but points to `go-dist init`

#### Scenario: Exit statuses are documented
- **WHEN** a user reads the top-level help
- **THEN** it lists the exit statuses and what each means

#### Scenario: Help changes nothing
- **GIVEN** no go-dist home exists
- **WHEN** a user runs any form of help
- **THEN** no go-dist home or other file is created
