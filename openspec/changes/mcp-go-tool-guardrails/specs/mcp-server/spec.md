## MODIFIED Requirements

### Requirement: Tools are discoverable
`tools/list` SHALL return every enabled tool with its name, a description, and a JSON Schema for its input, and SHALL describe each tool's effects honestly: read-only or not, destructive or not, and whether it reaches outside the machine. The tools on by default are `go_dist_status`, `go_dist_list`, and `go_dist_install`; `go_dist_go`, `go_dist_use`, and `go_dist_uninstall` SHALL be listed and callable only when enabled with `--enable`.

#### Scenario: Default tools
- **WHEN** a client lists tools from `go-dist mcp`
- **THEN** exactly the three default tools are listed, `go_dist_status` and `go_dist_list` marked read-only, and `go_dist_install` not

#### Scenario: Honest annotations
- **WHEN** a client lists the default tools in a session whose version has annotations
- **THEN** `go_dist_status` is read-only, and `go_dist_list` and `go_dist_install` are not destructive and reach the network

#### Scenario: Enabling the go tool
- **WHEN** a client lists tools from `go-dist mcp --enable go`
- **THEN** `go_dist_go` is also listed, not read-only, marked destructive and open-world, and its description names the commands it accepts and says that it runs the project's own code and tests with the user's permissions and the server's whole environment, credentials included, including code the agent has written there

#### Scenario: Enabling the shared-state tools
- **WHEN** a client lists tools from `go-dist mcp --enable use,uninstall`
- **THEN** `go_dist_use` and `go_dist_uninstall` are also listed

#### Scenario: A tool that is not enabled
- **WHEN** a client calls `go_dist_go`, `go_dist_use`, or `go_dist_uninstall` on a server started without enabling it
- **THEN** the call is rejected as an unknown tool, nothing runs, and the default is unchanged

### Requirement: Run go under a chosen version
`go_dist_go`, when enabled, SHALL run the `go` binary of the given installed version directly, without a shell, with the given arguments once they have been accepted, in the given absolute directory inside the execution root (default: the root), with that version's `bin` first on `PATH`, `GOROOT` set to it, and `GOTOOLCHAIN=local`. It SHALL give the command no standard input, capture standard output and standard error separately, and return the exit status, whether output was truncated, and whether it timed out. It SHALL NOT install a missing version.

#### Scenario: Running a go command
- **GIVEN** Go 1.25.0 is installed and the server was started with `--enable go`
- **WHEN** a client calls `go_dist_go` with version `1.25.0` and arguments `["version"]`
- **THEN** the result reports exit status 0 and standard output naming Go 1.25.0, and the default is unchanged

#### Scenario: The command fails
- **WHEN** the go command exits with a non-zero status
- **THEN** the result carries that status and the captured output and is marked as an error, and the server stays up

#### Scenario: A version that is not installed
- **WHEN** a client calls `go_dist_go` for a version that is not installed
- **THEN** the call fails as a tool error that says to call `go_dist_install` first, and nothing is downloaded

#### Scenario: The protocol's input is not the command's
- **WHEN** a command run by `go_dist_go` reads its standard input
- **THEN** it reads nothing, and the protocol stream is not consumed

#### Scenario: Output and time are bounded
- **WHEN** a command writes more than the output limit or runs longer than the timeout
- **THEN** the captured output is truncated and flagged, or the command is stopped and the result reports that it timed out

#### Scenario: No shell is involved
- **WHEN** a client passes shell syntax or a program name as arguments
- **THEN** they are refused as arguments `go_dist_go` does not accept, or, where accepted, passed to `go` as plain arguments, and no shell interprets them

#### Scenario: The environment and directory are the user's
- **WHEN** a command runs
- **THEN** it inherits the server's whole environment, because go-dist does not narrow it and says so, and it runs in a directory the person who started the server allowed

#### Scenario: A bad directory
- **WHEN** the directory is relative or does not exist
- **THEN** the call fails as a tool error and nothing runs

## ADDED Requirements

### Requirement: go_dist_go accepts only an allowlisted set of arguments
`go_dist_go` SHALL run only the commands `version`, `env`, `list`, `build`, `vet`, `test`, `fmt`, `doc`, and `mod` with `verify`, `graph`, or `why`, each with only the flags allowed for that command, and package arguments that are local patterns inside the execution root. It SHALL refuse any other argument, with no flag implied or defaulted, before anything runs. The set is fixed by go-dist: no argument, file, or environment variable widens it.

#### Scenario: An allowed command
- **WHEN** a client calls `go_dist_go` with arguments `["test", "./...", "-race", "-run", "TestFoo"]`
- **THEN** the arguments are accepted and `go` runs them unchanged

#### Scenario: A command that is not allowed
- **WHEN** the first argument is `run`, `generate`, `tool`, `install`, `get`, `clean`, `work`, or `bug`, or is `mod` followed by anything but `verify`, `graph`, or `why` (so `mod tidy` and `mod download` are refused)
- **THEN** the call fails as a tool error naming the refused command and the allowed ones, and nothing runs

#### Scenario: No command
- **WHEN** the arguments are empty
- **THEN** the call fails as a tool error and nothing runs

#### Scenario: A flag that runs a program or writes elsewhere
- **WHEN** the arguments include `-exec`, `-toolexec`, `-vettool`, `-ldflags`, `-gcflags`, `-C`, `-overlay`, `-modfile`, `-o`, `-args`, a profile flag, any `-test.*` flag, or the `--` terminator, in either the `-flag value` or the `-flag=value` form
- **THEN** the call fails as a tool error naming the refused flag, and nothing runs

#### Scenario: A flag that is not on the list
- **WHEN** the arguments include a flag that is not allowed for that command
- **THEN** the call fails as a tool error naming it, and nothing runs

#### Scenario: Reading named variables from the Go environment
- **WHEN** a client calls `go_dist_go` with `["env"]`, `["env", "-json"]`, `["env", "-w", "GOFLAGS=-toolexec=x"]`, `["env", "-u", "GOFLAGS"]`, or the name of a variable that is not on the fixed list
- **THEN** the call fails as a tool error and nothing runs, while `["env", "GOVERSION"]` is accepted

#### Scenario: A package that is not local
- **WHEN** a package argument names a module version (`example.com/x@v1`), an absolute path, a parent directory (`../x`), or a URL
- **THEN** the call fails as a tool error naming the argument, and nothing runs, while `.`, `./...`, and `./pkg/...` are accepted

#### Scenario: A package directory that leaves the root
- **WHEN** a local package argument is a symbolic link to a directory outside the execution root, or does not exist
- **THEN** the call fails as a tool error naming the argument, and nothing runs

### Requirement: go_dist_go runs only inside the execution root
`go_dist_go` SHALL run only in the execution root or a directory inside it, where the root is the absolute directory given to `--execution-root` or, when that is omitted, the server's working directory. A directory is inside the root when, after symbolic links are resolved, it is the root or below it. Only the person who starts the server sets the root: a tool argument cannot.

#### Scenario: No directory given
- **WHEN** a client calls `go_dist_go` without `dir`
- **THEN** the command runs in the execution root

#### Scenario: A directory inside the root
- **WHEN** `dir` is an existing directory inside the execution root
- **THEN** the command runs there

#### Scenario: A directory outside the root
- **WHEN** `dir` is outside the execution root, or reaches outside it by `..` or by a symbolic link
- **THEN** the call fails as a tool error saying the directory is outside the execution root, and nothing runs

#### Scenario: The root is omitted
- **GIVEN** the server was started with `--enable go` and no `--execution-root`
- **WHEN** its working directory is a directory other than `/` or the user's home directory
- **THEN** that directory is the execution root

#### Scenario: The working directory is too broad
- **WHEN** the server is started with `--enable go`, no `--execution-root`, and its working directory is `/` or the user's home directory
- **THEN** it exits with a usage error that says to pass `--execution-root`, and serves nothing

#### Scenario: An invalid root
- **WHEN** `--execution-root` is relative, does not exist, is not a directory, or is `/` or the user's home directory
- **THEN** the server exits with a usage error and serves nothing

#### Scenario: A root without the tool
- **WHEN** `--execution-root` is given without `--enable go`
- **THEN** the server exits with a usage error and serves nothing
