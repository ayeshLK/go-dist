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
		usage:   "list [--offline]",
		summary: "List installed and available Go versions",
		page: `Usage:
  go-dist list [--offline]

Prints the installed versions, marking the default with "*" and the newest
stable release with "(latest)", then the stable releases you can install.

Notes:
  - --offline prints only what is installed and does not use the network.
  - If go.dev cannot be reached, the installed versions still print, the
    failure goes to standard error with a pointer to --offline, and the command
    succeeds.
  - Prereleases are never listed as available.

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
  - Go installations outside the go-dist home are never touched.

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
  - In a terminal set up by "go-dist init" the change takes effect right away,
    like "nvm use". Elsewhere, open a new terminal or run the command shown.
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
		usage:   "version",
		summary: "Print the go-dist version",
		page: `Usage:
  go-dist version

Prints the version of go-dist itself, for example "go-dist 0.2.0". It takes no
arguments and needs no go-dist home.

Example:
  go-dist version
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
		for _, a := range args[1:] {
			if a == "--help" || a == "-h" {
				printHelpTopic(out, t)
				return true, nil
			}
		}
	}
	return false, nil
}

// commandLine formats one entry of the command list, wrapping the summary at 80
// columns under a hanging indent.
func commandLine(t helpTopic) string {
	const indent, col, width = "  ", 28, 80
	pad := strings.Repeat(" ", col)
	line := fmt.Sprintf("%s%-*s", indent, col-len(indent), t.usage)
	if len(t.usage) > col-len(indent)-1 {
		line = indent + t.usage + "\n" + pad
	}
	var b strings.Builder
	cur := line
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
