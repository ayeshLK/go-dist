// Copyright 2026 Ayesh Almeida
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"fmt"
	"io"
	"strings"
)

// helpTopic describes one command: a one-line summary for the command list and
// the page printed by `go-dist help <command>`. The top-level help and every
// page are built from helpTopics, so a command cannot be listed without a page.
type helpTopic struct {
	name    string
	usage   string // the synopsis shown in the command list
	summary string
	page    string // Usage, a description, Notes, and Example, wrapped at 80 columns
}

var helpTopics = []helpTopic{
	{
		name:    "install",
		usage:   "install [version]",
		summary: "Install a Go release; with no version, what the project needs",
		page: `Usage:
  go-dist install <version>
  go-dist install latest
  go-dist install

Downloads an official Go release for this machine, checks it against the
SHA-256 in the official release metadata, unpacks it into the go-dist home, and
makes it the machine-wide default. "latest" is the newest stable release.

With no version, go-dist reads the Go module or workspace in the current
directory, installs the toolchain Go would switch to, and leaves the default
alone. Go then finds that toolchain as a go<version> command on PATH.

Notes:
  - Installing a version that is already installed changes nothing, warns, and
    succeeds, so it is safe to repeat in scripts.
  - A version looks like 1.26.2, 1.27rc1, or go1.26.2 (the go is optional and
    never shown back). From Go 1.21 on a release has a patch number, so 1.26
    alone is rejected with a hint; "go-dist list" shows what exists.
  - An archive that is not exactly what it claims to be (entries outside go/,
    links that escape it) is rejected as a whole and nothing is installed.
  - GOTOOLCHAIN=local or GOTOOLCHAIN set to a go version stops Go from
    switching toolchains; go-dist says so when that affects the project.
  - Ctrl-C stops the download, removes what it had written, and exits with
    status 130. Run it as often as you like from different terminals; commands
    wait for one another instead of corrupting the state.
  - Scratch left by a killed command is removed once it has been untouched for
    ten minutes, so a go-dist home shared with a container or VM is safe while
    its clocks roughly agree. Every go-dist using a shared home must be
    upgraded; an older one still cleans up immediately.

Example:
  go-dist install 1.26.2
  go-dist install latest
  cd ~/src/myproject && go-dist install
`,
	},
	{
		name:    "list",
		usage:   "list [--offline] [--json]",
		summary: "List installed and available Go versions",
		page: `Usage:
  go-dist list [--offline] [--json]

Prints the installed versions, marking the default with "*" and the newest
stable release with "(latest)", then the stable releases you can install.

Notes:
  - --offline prints only what is installed and does not use the network.
  - If go.dev cannot be reached, the installed versions still print, the
    failure goes to standard error with a pointer to --offline, and the command
    succeeds.
  - Prereleases are never listed as available.
  - Only directories named like a Go version count as installed; any other
    directory in versions/ is ignored.
  - --json prints one JSON object instead: schema, default, installed,
    available_status (ok, offline, or unreachable, so a caller knows whether to
    retry), latest, and available (null unless available_status is ok).
    Warnings stay on standard error.

Example:
  go-dist list
  go-dist list --offline
`,
	},
	{
		name:    "uninstall",
		usage:   "uninstall <version>",
		summary: "Remove an installed version",
		page: `Usage:
  go-dist uninstall <version>

Removes one installed Go version and its go<version> command.

Notes:
  - A version looks like 1.26.2, 1.27rc1, or go1.26.2 (the go is optional and
    never shown back). From Go 1.21 on a release has a patch number, so 1.26
    alone is rejected with a hint; "go-dist list" shows what exists.
  - If it is the default, the newest stable version that remains becomes the
    default. A prerelease becomes the default only when no stable version
    remains.
  - Removing your last version leaves no default; a go that was on your PATH
    before go-dist is used again.
  - A version that is not installed is a warning, not an error.
  - Go installations outside the go-dist home are never touched, and neither is
    a directory in versions/ that is not named like a Go version: it is
    refused as an invalid version and left for you to delete.

Example:
  go-dist uninstall 1.25.0
`,
	},
	{
		name:    "use",
		usage:   "use <version>",
		summary: "Select the default for ordinary go commands",
		page: `Usage:
  go-dist use <version>

Makes an installed version the machine-wide default. The switch is a single
atomic step: the default is always the old version or the new one, and a failed
switch leaves the old one in place.

Notes:
  - The version must already be installed; use "go-dist install" first.
  - A version looks like 1.26.2, 1.27rc1, or go1.26.2 (the go is optional and
    never shown back). From Go 1.21 on a release has a patch number, so 1.26
    alone is rejected with a hint; "go-dist list" shows what exists.
  - In a terminal set up by "go-dist init" the change takes effect right away.
    Elsewhere, open a new terminal or run the command shown.
  - If go still is not the one you selected, go-dist says which go wins and
    prints the exact commands to fix it for your shell.
  - A project's own toolchain line still wins inside that project.

Example:
  go-dist use 1.25.0
  go version
`,
	},
	{
		name:    "version",
		usage:   "version [--json]",
		summary: "Print the go-dist version",
		page: `Usage:
  go-dist version [--json]

Prints the version of go-dist itself, for example "go-dist 0.2.0". It needs no
go-dist home. With --json it prints one object with schema and version.

Example:
  go-dist version
  go-dist version --json
`,
	},
	{
		name:    "init",
		usage:   "init [shell]",
		summary: "Print shell code that puts the managed go first on PATH",
		page: `Usage:
  go-dist init [bash|zsh|sh|fish]

Prints shell code for your shell, taken from $SHELL unless you name one. The
code puts the managed bin directory first on PATH and, in bash, zsh, and fish,
defines a go-dist function so use, install, and uninstall take effect in the
terminal you are in.

Notes:
  - It only prints. It creates and changes nothing, and prints nothing at all
    if it cannot work out the go-dist home.
  - The installer adds one line that runs it to your shell profile. To do it
    by hand, add this to ~/.zshrc, ~/.bashrc, or ~/.bash_profile:
        eval "$(go-dist init)"
    For fish, put "go-dist init fish | source" in
    ~/.config/fish/conf.d/go-dist.fish.
  - Follows GODIST_HOME, so a relocated home needs no further edit.

Example:
  eval "$(go-dist init zsh)"
`,
	},
	{
		name:    "status",
		usage:   "status [--json] [--for exec]",
		summary: "Report what go is managed, run, and required",
		page: `Usage:
  go-dist status [--json] [--for exec]

A read-only report. It shows the go-dist home, the installed versions and the
default; which go a command run from this environment would use and whether it
is the managed one; and, inside a Go module or workspace, what the project
requires and whether Go would find it (installed, with its go<version> command).
Each problem comes with the command that fixes it.

Notes:
  - It changes nothing: it creates no go-dist home and removes no leftovers.
  - Exit status 0 means no problem was found and 5 means at least one was; the
    whole report is on standard output either way. At 5 a one-line note also
    goes to standard error; it is not a failure to diagnose.
  - --for exec does not count the shell: exec sets its own PATH, so another go
    first on PATH is reported but is not a problem for it. It also only needs
    the toolchain installed, not its go<version> command.
  - With no default set there is no managed go to expect, so the shell is never
    a problem; exit 0 then does not mean go works, so read shell.go.
  - --json prints one object: schema, ok, shell_ok, project_ok, version, home,
    default, installed, shell (go, managed, fix) and project (file, requires,
    installed, satisfied, fix, note; null outside a project).

Example:
  go-dist status
  go-dist status --for exec --json
`,
	},
	{
		name:    "exec",
		usage:   "exec [--no-install] <version> -- <command>",
		summary: "Run one command under a chosen Go version",
		page: `Usage:
  go-dist exec [--no-install] <version> -- <command> [arguments...]

Runs one command with the chosen Go and changes nothing else: not the default
and not your shell. It puts that version's bin directory first on PATH, sets
GOROOT to it, and sets GOTOOLCHAIN=local, then replaces go-dist with the
command, so the command owns the terminal, its signals, and its exit status.

Notes:
  - Every failure that originates in go-dist (bad arguments, an invalid or
    missing version, a failed download) exits 125 with the cause on standard
    error. Any other status is the command's own; 126 means it could not be
    run and 127 that it was not found, as in a shell.
  - A version that is not installed is installed first, checked like
    "go-dist install" and without changing the default. --no-install refuses
    instead; use it for sandboxed or offline runs.
  - GOTOOLCHAIN=local keeps the version you named, so in a project whose go
    line needs a newer Go, go fails with its own "requires go >= ..." error.
  - Standard output holds only the command's own output; go-dist's messages go
    to standard error.
  - Do not uninstall a version while a command runs under it.

Example:
  go-dist exec 1.25.0 -- go test ./...
  go-dist exec --no-install 1.26.2 -- make test
`,
	},
	{
		name:    "mcp",
		usage:   "mcp [--enable go,use,uninstall] [--execution-root DIR]",
		summary: "Serve go-dist's tools to an MCP client over stdio",
		page: `Usage:
  go-dist mcp [--enable go,use,uninstall] [--execution-root DIR]

Serves go-dist's tools to a Model Context Protocol client over standard input
and output, so an agent can discover them and call them with typed results. It
speaks the handshake protocol versions (2024-11-05 to 2025-11-25) and the
stateless 2026-07-28 one.

Notes:
  - On by default: go_dist_status and go_dist_list (read-only) and
    go_dist_install (adds a version, never changes the default). --enable adds
    go_dist_go (runs the chosen version's go, restricted), and go_dist_use and
    go_dist_uninstall, which change shared state.
  - Standard output carries only protocol messages; everything else goes to
    standard error. The server opens no network port. When its input closes,
    or it gets SIGINT or SIGTERM, it stops every command it started and exits.
  - go_dist_go accepts only build, test, vet, list, fmt, doc, version, env
    (named variables), and mod verify/graph/why, with fixed flags and local
    package patterns, inside --execution-root (default: the working
    directory; refused if that is / or your home). It is not a sandbox: test
    and build run the project's code with the server's whole environment,
    tokens included. Do not auto-approve it.
  - Configure a client with the command "go-dist" and the arguments ["mcp"].

Example:
  go-dist mcp
  go-dist mcp --enable go --execution-root /path/to/project
  go-dist mcp --enable use,uninstall
`,
	},
	{
		name:    "help",
		usage:   "help [command]",
		summary: "Show help for go-dist or for one command",
		page: `Usage:
  go-dist help [command]
  go-dist <command> --help

With no command, prints the commands and the environment variables go-dist
reads. With a command, prints that command's page.

Example:
  go-dist help use
`,
	},
}

func findHelpTopic(name string) *helpTopic {
	for i := range helpTopics {
		if helpTopics[i].name == name {
			return &helpTopics[i]
		}
	}
	return nil
}

func helpTopicNames() []string {
	names := make([]string, len(helpTopics))
	for i, t := range helpTopics {
		names[i] = t.name
	}
	return names
}

// printHelp prints the top-level help, built from helpTopics.
func printHelp(w io.Writer) {
	var b strings.Builder
	b.WriteString("go-dist manages user-owned Go distributions.\n\nUsage:\n  go-dist <command> [arguments]\n  go-dist help <command>\n\nCommands:\n")
	for _, t := range helpTopics {
		b.WriteString(commandLine(t))
	}
	b.WriteString(`
Environment:
  GODIST_HOME   The go-dist home: where installed versions and the default are
                kept. An absolute path; the default is ~/.go-dist.

Exit statuses (go-dist exec: see "go-dist help exec"):
  0 success                          4 the network is unreachable (retry)
  1 any other failure                5 status found a problem
  2 usage or invalid argument        6 no such release for this platform
  3 version not installed            130, 143 interrupted (SIGINT, SIGTERM)

Run "go-dist help <command>" for the details of a command. To make "go-dist use"
work in your terminal, see "go-dist help init".
`)
	io.WriteString(w, b.String())
}

// printHelpTopic prints the page for one command.
func printHelpTopic(w io.Writer, t *helpTopic) {
	fmt.Fprintf(w, "go-dist %s: %s\n\n%s", t.name, t.summary, t.page)
}

// helpRequest reports whether args ask for help and, if so, answers it. It runs
// before any command parses its arguments or opens the go-dist home, so help
// works everywhere and creates nothing. handled is false when args are not a
// help request.
func helpRequest(args []string, out io.Writer) (handled bool, err error) {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		printHelp(out)
		return true, nil
	}
	if args[0] == "help" {
		switch len(args) {
		case 1:
			printHelp(out)
			return true, nil
		case 2:
			if t := findHelpTopic(args[1]); t != nil {
				printHelpTopic(out, t)
				return true, nil
			}
			return true, usageErrorf("no help for %q; the commands are: %s", args[1], strings.Join(helpTopicNames(), ", "))
		}
		return true, usageError("usage: go-dist help [command]")
	}
	if t := findHelpTopic(args[0]); t != nil {
		rest := args[1:]
		if t.name == "exec" { // after "--" the arguments belong to the command
			for i, a := range rest {
				if a == "--" {
					rest = rest[:i]
					break
				}
			}
		}
		for _, a := range rest {
			if a == "--help" || a == "-h" {
				printHelpTopic(out, t)
				return true, nil
			}
		}
	}
	return false, nil
}

// commandLine formats one entry of the command list, wrapping the summary at 80
// columns under a hanging indent. A usage too long for the first column gets a
// line of its own.
func commandLine(t helpTopic) string {
	const indent, col, width = "  ", 28, 80
	pad := strings.Repeat(" ", col)
	var b strings.Builder
	head := indent + t.usage
	cur := fmt.Sprintf("%-*s", col, head)
	if len(head) > col-1 {
		b.WriteString(head + "\n")
		cur = pad
	}
	empty := true
	for _, w := range strings.Fields(t.summary) {
		if !empty && len(cur)+1+len(w) > width {
			b.WriteString(cur + "\n")
			cur = pad
			empty = true
		}
		if !empty {
			cur += " "
		}
		cur += w
		empty = false
	}
	b.WriteString(cur + "\n")
	return b.String()
}
