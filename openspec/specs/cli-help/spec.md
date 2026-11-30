# cli-help Specification

## Purpose

Defines how go-dist describes itself on the command line, so that the CLI is the complete command reference and a developer never has to leave the terminal to learn what a command does, which environment variables it reads, or how it fails.

## Requirements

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

### Requirement: Per-command help
Running `go-dist help <command>`, `go-dist <command> --help`, or `go-dist <command> -h` for a command go-dist has SHALL print a page for that command to standard output and exit successfully, without running the command. The page SHALL state the usage, what the command does, its notable edge cases, and at least one example. Every command SHALL have a page.

#### Scenario: Help for a command
- **WHEN** a user runs `go-dist help use`
- **THEN** a page about `use` is printed, with its usage, behavior, and an example, and the exit status is zero

#### Scenario: A help flag after a command
- **WHEN** a user runs `go-dist use --help` or `go-dist install -h`
- **THEN** the same page is printed and the command does not run, so no version is selected or installed and the flag is not read as a version

#### Scenario: A help flag among other arguments
- **WHEN** a user runs `go-dist uninstall 1.25.0 --help`
- **THEN** the page for `uninstall` is printed and nothing is uninstalled

#### Scenario: Every command has a page
- **WHEN** the commands listed by the top-level help are each given to `go-dist help`
- **THEN** every one prints a page and none reports an unknown topic

### Requirement: Unknown help topic
Running `go-dist help <topic>` for a topic that is not a command SHALL report the unknown topic on standard error, list the available commands, print nothing to standard output, and exit with an error.

#### Scenario: Unknown topic
- **WHEN** a user runs `go-dist help frobnicate`
- **THEN** the error names `frobnicate` and the available commands, standard output is empty, and the exit status is non-zero

#### Scenario: Too many topics
- **WHEN** a user runs `go-dist help use list`
- **THEN** the usage `go-dist help [command]` is reported as an error

### Requirement: Documentation matches the CLI
The commands and environment variables that the README presents SHALL exist and be documented: commands by the CLI's help, variables by the CLI's help or by the installer or uninstaller script that reads them, so that the README can stay short and defer to `go-dist help` for detail.

#### Scenario: README commands exist
- **WHEN** the commands shown in the README quick start are checked against the CLI
- **THEN** each is a command whose help page exists

#### Scenario: README environment variables are documented
- **WHEN** the environment variables the README names are checked
- **THEN** each is documented by the top-level help or, for the installer and uninstaller variables, by the script that reads it, and `GODIST_HOME` is documented by the help
