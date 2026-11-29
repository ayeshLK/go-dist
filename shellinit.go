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
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/template"
)

// initEnv is the variable the shell code exports so the CLI knows the shell
// integration is active in the terminal that runs it.
const initEnv = "GODIST_INIT"

// supportedShells are the shells `go-dist init` can print code for. "sh" covers
// POSIX shells such as dash and ksh, which cannot define a function whose name
// contains a hyphen, so it gets the PATH step without the go-dist function.
var supportedShells = []string{"bash", "zsh", "sh", "fish"}

func isSupportedShell(name string) bool {
	for _, s := range supportedShells {
		if s == name {
			return true
		}
	}
	return false
}

// posixQuote returns s as one POSIX shell word in single quotes.
func posixQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// fishQuote returns s as one fish word in single quotes, where only a backslash
// and a single quote need escaping.
func fishQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return "'" + strings.ReplaceAll(s, "'", `\'`) + "'"
}

// posixInit is the code for bash, zsh, and sh. It must work in macOS's bash 3.2,
// dash, and zsh, so it uses no arrays and no bash-only features, and it never
// splits PATH: zsh does not word-split an unquoted expansion the way bash and
// dash do. Instead it works on the string ":$PATH:", deleting every
// ":<bin>:" with case patterns and parameter expansion (the managed path is
// quoted inside the pattern, so glob characters in it are literal). Empty PATH
// entries, which mean the current directory, are preserved.
//
// The code also runs `hash -r`. Assigning PATH already clears the command cache in
// bash, dash, and zsh (the tests show it is not needed there), so this is cheap
// protection for other POSIX shells such as ksh, which may keep a stale location
// for go after PATH changes.
var posixInit = template.Must(template.New("posix").Parse(`# go-dist shell integration, printed by: go-dist init {{.Shell}}
__godist_bin={{.Bin}}
__godist_exe={{.Exe}}
__godist_front() {
  __godist_rest=":$PATH:"
  while :; do
    case $__godist_rest in
      *":$__godist_bin:"*) __godist_rest="${__godist_rest%%":$__godist_bin:"*}:${__godist_rest#*":$__godist_bin:"}" ;;
      *) break ;;
    esac
  done
  __godist_rest="${__godist_rest#:}"
  __godist_rest="${__godist_rest%:}"
  PATH="$__godist_bin${__godist_rest:+:$__godist_rest}"
  export PATH
  hash -r 2>/dev/null || true
  unset __godist_rest
}
__godist_front
{{.InitEnv}}=1
export {{.InitEnv}}
{{if .Function}}go-dist() {
  "$__godist_exe" "$@"
  __godist_status=$?
  case "$1" in
    use|install|uninstall) __godist_front ;;
  esac
  return "$__godist_status"
}
{{end}}`))

var fishInit = template.Must(template.New("fish").Parse(`# go-dist shell integration, printed by: go-dist init fish
set -g __godist_bin {{.Bin}}
set -g __godist_exe {{.Exe}}
function __godist_front
    set -l rest
    for entry in $PATH
        if test "$entry" != "$__godist_bin"
            set rest $rest $entry
        end
    end
    set -gx PATH $__godist_bin $rest
end
__godist_front
set -gx {{.InitEnv}} 1
function go-dist
    command $__godist_exe $argv
    set -l code $status
    switch "$argv[1]"
        case use install uninstall
            __godist_front
    end
    return $code
end
`))

// shellInitCode returns the code for the shell, with the managed bin directory
// and the go-dist executable embedded as absolute, shell-quoted paths.
func shellInitCode(shell, bin, exe string) (string, error) {
	var buf bytes.Buffer
	switch shell {
	case "bash", "zsh", "sh":
		err := posixInit.Execute(&buf, map[string]any{
			"Shell": shell, "Bin": posixQuote(bin), "Exe": posixQuote(exe),
			"InitEnv": initEnv, "Function": shell != "sh",
		})
		return buf.String(), err
	case "fish":
		err := fishInit.Execute(&buf, map[string]any{
			"Bin": fishQuote(bin), "Exe": fishQuote(exe), "InitEnv": initEnv,
		})
		return buf.String(), err
	}
	return "", fmt.Errorf("unsupported shell %q", shell)
}

// initCommand prints the shell code for `go-dist init [shell]`. It creates and
// changes nothing, resolves the go-dist home exactly as the other commands do,
// and prints nothing at all if anything fails.
func initCommand(args []string, shellEnv string, out io.Writer) error {
	if len(args) > 1 {
		return errors.New("usage: go-dist init [" + strings.Join(supportedShells, "|") + "]")
	}
	shell := ""
	if len(args) == 1 {
		shell = args[0]
	} else {
		shell = filepath.Base(shellEnv)
		if shellEnv == "" {
			shell = ""
		}
	}
	if !isSupportedShell(shell) {
		what := fmt.Sprintf("%q", shell)
		if len(args) == 0 {
			what = "the shell named by $SHELL"
			if shellEnv == "" {
				what = "no shell ($SHELL is not set)"
			} else {
				what += fmt.Sprintf(" (%s)", shellEnv)
			}
		}
		return fmt.Errorf("cannot print shell code for %s; supported shells: %s (use sh for other POSIX shells such as dash)", what, strings.Join(supportedShells, ", "))
	}
	home, err := goDistHome()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot find the go-dist executable: %w", err)
	}
	code, err := shellInitCode(shell, filepath.Join(home, "bin"), exe)
	if err != nil {
		return err
	}
	_, err = io.WriteString(out, code)
	return err
}
