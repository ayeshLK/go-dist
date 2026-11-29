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
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// blockStart and blockEnd mark the block of shell setup that go-dist's installer
// puts in a profile. The installer and uninstaller handle exactly what lies
// between them; the guidance printed by the CLI produces the same text.
const (
	blockStart = "# >>> go-dist >>>"
	blockEnd   = "# <<< go-dist <<<"
)

// createdNote is the line in a block that records that the installer created the
// profile file, so the uninstaller can delete a file that is empty once the block
// is gone but never one that merely existed empty before.
const createdNote = "# go-dist created this file; the uninstaller removes it if nothing else is in it."

// profileBlock returns the text the installer writes for a shell, between the
// markers: a guarded line that loads `go-dist init`, so a removed executable
// prints nothing at shell start. The shell name is written into it so the right
// code is chosen even in a nested shell whose $SHELL differs. created adds the
// line that records that the installer created the file. fish uses its own syntax
// inside the same markers.
func profileBlock(shell, exe string, created bool) string {
	var b strings.Builder
	b.WriteString(blockStart + "\n")
	b.WriteString("# Managed by go-dist: the installer and uninstaller rewrite this block.\n")
	if created {
		b.WriteString(createdNote + "\n")
	}
	if shell == "fish" {
		b.WriteString("if test -x " + fishQuote(exe) + "\n")
		b.WriteString("    " + fishQuote(exe) + " init fish | source\n")
		b.WriteString("end\n")
	} else {
		q := posixQuote(exe)
		b.WriteString("if [ -x " + q + " ]; then eval \"$(" + q + " init " + shell + ")\"; fi\n")
	}
	b.WriteString(blockEnd + "\n")
	return b.String()
}

// hasBlock reports whether the file at path holds go-dist's start marker line.
func hasBlock(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		if line == blockStart {
			return true
		}
	}
	return false
}

// profileFile returns the file the installer would edit for a shell, and false for
// shells that get no edit (sh, dash, unknown). The rule is that go-dist never
// creates a file that makes the shell stop reading one it read before: bash on
// macOS reads the first of ~/.bash_profile, ~/.bash_login, and ~/.profile for a
// login shell and ignores the rest, so the first that exists is used and
// ~/.bash_profile is created only when none does. exists reports whether a file
// exists. goos is runtime.GOOS; home is the user's home directory.
func profileFile(shell, goos, home, zdotdir, xdgConfigHome string, exists func(string) bool) (string, bool) {
	switch shell {
	case "zsh":
		dir := zdotdir
		if dir == "" {
			dir = home
		}
		return filepath.Join(dir, ".zshrc"), true
	case "bash":
		if goos == "darwin" {
			for _, name := range []string{".bash_profile", ".bash_login", ".profile"} {
				if p := filepath.Join(home, name); exists(p) {
					return p, true
				}
			}
			return filepath.Join(home, ".bash_profile"), true
		}
		return filepath.Join(home, ".bashrc"), true
	case "fish":
		dir := xdgConfigHome
		if dir == "" || !filepath.IsAbs(dir) {
			dir = filepath.Join(home, ".config")
		}
		return filepath.Join(dir, "fish", "conf.d", "go-dist.fish"), true
	}
	return "", false
}

// displayPath shortens a path under the home directory to ~/..., when the rest
// is safe to type unquoted, and otherwise quotes the absolute path.
func displayPath(p, home string) string {
	if rest, ok := strings.CutPrefix(p, home+string(filepath.Separator)); ok && home != "" {
		safe := true
		for _, r := range rest {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._-/", r)) {
				safe = false
			}
		}
		if safe {
			return "~/" + rest
		}
	}
	return posixQuote(p)
}

// pathState says what the first go on PATH is relative to the managed one.
type pathState int

const (
	pathOK       pathState = iota // the managed go is the first go on PATH, or none is needed
	pathShadowed                  // the managed bin is on PATH, but another go comes first
	pathMissing                   // the managed bin is not on PATH
)

// firstGoOnPath returns the directory and full path of the first executable file
// named go on pathEnv, resolving links, in PATH order. An empty entry means the
// current directory, as in a shell.
func firstGoOnPath(pathEnv string) (dir, path string, found bool) {
	for _, entry := range filepath.SplitList(pathEnv) {
		d := entry
		if d == "" {
			d = "."
		}
		p := filepath.Join(d, "go")
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return d, p, true
		}
	}
	return "", "", false
}

func sameDir(a, b string) bool {
	return resolveDir(a) == resolveDir(b)
}

// resolveDir makes a directory comparable: absolute, with symbolic links
// resolved when it exists (macOS /var is /private/var, for example).
func resolveDir(p string) string {
	abs, _ := filepath.Abs(p)
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}

// diagnosePath compares what a terminal with pathEnv would run as go with the
// managed one. winner is the full path of the go that wins when it is not the
// managed one, and empty when there is none.
func (s *store) diagnosePath(pathEnv string) (state pathState, winner string) {
	dir, path, found := firstGoOnPath(pathEnv)
	switch {
	case found && sameDir(dir, s.bin):
		return pathOK, ""
	case !pathContains(pathEnv, s.bin):
		if found {
			return pathMissing, path
		}
		return pathMissing, ""
	case found:
		return pathShadowed, path
	}
	// On PATH but with no go anywhere: the managed bin has no go because no default
	// is set, which is not a PATH problem.
	return pathOK, ""
}

// guidanceMode says which commands the guidance is for.
type guidanceMode int

const (
	guidanceDefault guidanceMode = iota // the command changed what go runs
	guidanceProject                     // a project install: only the managed bin must be found
)

// pathGuidance prints, after a command, how to make the terminal run the managed
// go when it does not. It prints nothing when the managed go already wins or
// when the shell integration from `go-dist init` is active, because that
// restores PATH after the command returns.
func (s *store) pathGuidance(w io.Writer, pathEnv string, mode guidanceMode) error {
	if os.Getenv(initEnv) != "" {
		return nil
	}
	state, winner := s.diagnosePath(pathEnv)
	if state == pathOK || (mode == guidanceProject && state != pathMissing) {
		return nil
	}
	_, err := io.WriteString(w, s.shellFix(mode, state, winner))
	return err
}

// shellFix is the text that says how to make a terminal run the managed go. Both
// the guidance printed after a command and go-dist status use it, so they never
// disagree.
func (s *store) shellFix(mode guidanceMode, state pathState, winner string) string {
	exe, err := os.Executable()
	if err != nil {
		exe = "go-dist"
	}
	home, _ := os.UserHomeDir()
	return guidanceText(guidanceInput{
		mode: mode, state: state, winner: winner, bin: s.bin, selected: s.installedDefault(),
		exe: exe, shell: filepath.Base(os.Getenv("SHELL")), goos: runtime.GOOS, home: home,
		zdotdir: os.Getenv("ZDOTDIR"), xdg: os.Getenv("XDG_CONFIG_HOME"), exists: fileExists, hasBlock: hasBlock,
	})
}

// posixPathPrefix returns the double-quoted word "<dir>:$PATH", with the
// characters that are special inside double quotes escaped in dir.
func posixPathPrefix(dir string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`")
	return `"` + r.Replace(dir) + `:$PATH"`
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

type guidanceInput struct {
	mode                            guidanceMode
	state                           pathState
	winner, bin, selected, exe      string
	shell, goos, home, zdotdir, xdg string
	exists                          func(string) bool
	hasBlock                        func(string) bool // reports whether a profile already holds go-dist's block
}

// guidanceText builds the message. It is separate from pathGuidance so that it
// can be tested for every shell and system without touching the environment.
func guidanceText(in guidanceInput) string {
	var b strings.Builder
	selected := "the selected version"
	if in.selected != "" {
		selected = "Go " + in.selected
	}
	switch {
	case in.mode == guidanceProject:
		fmt.Fprintf(&b, "Go finds this toolchain only through PATH, and %s is not on your PATH.\n", in.bin)
	case in.state == pathShadowed:
		fmt.Fprintf(&b, "This terminal runs %s, not the go that go-dist manages: %s comes after it on your PATH, so `go version` will not report %s.\n", in.winner, in.bin, selected)
	case in.winner != "":
		fmt.Fprintf(&b, "This terminal runs %s, not the go that go-dist manages: %s is not on your PATH, so `go version` will not report %s.\n", in.winner, in.bin, selected)
	default:
		fmt.Fprintf(&b, "This terminal cannot find go: %s is not on your PATH.\n", in.bin)
	}
	profile, ok := profileFile(in.shell, in.goos, in.home, in.zdotdir, in.xdg, in.exists)
	switch {
	case ok && in.hasBlock != nil && in.hasBlock(profile):
		// Already set up (for instance by the installer, in a terminal that is still open):
		// the missing step is loading it, and appending the block again would duplicate it.
		fmt.Fprintf(&b, "\ngo-dist is already set up in %s, but this terminal has not loaded it.\n", displayPath(profile, in.home))
		fmt.Fprintf(&b, "Open a new terminal, or run: source %s\n", displayPath(profile, in.home))
	case ok:
		b.WriteString("\nTo fix it in every new terminal, add go-dist to your shell profile:\n")
		block := profileBlock(in.shell, in.exe, !in.exists(profile))
		if in.shell == "fish" {
			// fish has no heredocs: append the block with printf, one quoted line per argument.
			var quoted []string
			for _, line := range strings.Split(strings.TrimSuffix(block, "\n"), "\n") {
				quoted = append(quoted, fishQuote(line))
			}
			fmt.Fprintf(&b, "  mkdir -p %s\n  printf '%%s\\n' %s >> %s\n", displayPath(filepath.Dir(profile), in.home), strings.Join(quoted, " "), displayPath(profile, in.home))
		} else {
			fmt.Fprintf(&b, "  cat >> %s <<'EOF'\n%sEOF\n", displayPath(profile, in.home), block)
		}
		fmt.Fprintf(&b, "Then open a new terminal, or run: source %s\n", displayPath(profile, in.home))
	default:
		b.WriteString("\nTo fix it in every new terminal, add go-dist to your shell profile:\n")
		fmt.Fprintf(&b, "  add this line to your shell's startup file, then open a new terminal:\n")
		fmt.Fprintf(&b, "  eval \"$(%s init sh)\"   (use `%s init <shell>` for bash, zsh, or fish)\n", posixQuote(in.exe), posixQuote(in.exe))
	}
	if in.shell == "fish" {
		fmt.Fprintf(&b, "For this terminal only: set -gx PATH %s $PATH\n", fishQuote(in.bin))
	} else {
		fmt.Fprintf(&b, "For this terminal only: export PATH=%s\n", posixPathPrefix(in.bin))
	}
	return b.String()
}
