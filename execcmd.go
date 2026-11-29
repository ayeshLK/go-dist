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
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const execUsage = "usage: go-dist exec [--no-install] <version> -- <command> [arguments...]"

// execProcess replaces the current process. It is a variable so tests can observe
// what would be run without replacing the test binary.
var execProcess = syscall.Exec

// execFailure is a failure that originates in go-dist: status 125, whatever the
// cause, so a caller can tell it from anything the command itself exits with.
func execFailure(err error) error { return withStatus(statusExecFailure, err) }

// execCommand runs a command under a chosen Go version without changing the
// default or the shell: it puts that version's bin first on PATH, points GOROOT
// at it, sets GOTOOLCHAIN=local so a project's toolchain line cannot swap it,
// and then replaces this process with the command, which therefore owns the
// terminal, the signals, and the exit status. A missing version is installed
// first unless --no-install is given. Everything go-dist itself prints goes to
// errOut, so the command's standard output holds only its own output.
func execCommand(ctx context.Context, args []string, errOut io.Writer, pathEnv string) error {
	fset := flag.NewFlagSet("exec", flag.ContinueOnError)
	fset.SetOutput(io.Discard)
	noInstall := fset.Bool("no-install", false, "")
	if err := fset.Parse(args); err != nil {
		return execFailure(usageError(execUsage))
	}
	rest := fset.Args()
	if len(rest) < 3 || rest[1] != "--" {
		return execFailure(usageError(execUsage))
	}
	version, command := rest[0], rest[2:]
	v, err := parseVersion(version)
	if err != nil {
		return execFailure(err)
	}

	ro, err := readOnlyStore()
	if err != nil {
		return execFailure(err)
	}
	if !ro.isInstalled(v) {
		if *noInstall {
			return execFailure(fmt.Errorf("Go %s is not installed (--no-install was given)", v))
		}
		s, err := newStoreContext(ctx, errOut)
		if err != nil {
			return execFailure(err)
		}
		res, err := s.provision(v)
		if err != nil {
			return execFailure(err)
		}
		if res.Fetched {
			fmt.Fprintf(errOut, "go-dist: installed Go %s\n", res.Version)
		}
	}

	goroot := filepath.Join(ro.versions, v)
	path := versionPath(goroot, pathEnv)
	env := execEnvironment(os.Environ(), path, goroot)

	// Look the command up on the PATH it will run with, so "go" is the chosen
	// version's. Refuse a result that comes from the current directory.
	prev, hadPath := os.LookupEnv("PATH")
	os.Setenv("PATH", path)
	resolved, lerr := exec.LookPath(command[0])
	if hadPath {
		os.Setenv("PATH", prev)
	} else {
		os.Unsetenv("PATH")
	}
	switch {
	case errors.Is(lerr, exec.ErrDot):
		return execFailure(fmt.Errorf("refusing to run %q: it resolves to the current directory through a relative PATH entry", command[0]))
	case errors.Is(lerr, fs.ErrPermission):
		return withStatus(statusNotExecutable, fmt.Errorf("exec: %s: permission denied", command[0]))
	case lerr != nil:
		return withStatus(statusNotFound, fmt.Errorf("exec: %s: not found", command[0]))
	}
	if err := execProcess(resolved, command, env); err != nil {
		return withStatus(statusNotExecutable, fmt.Errorf("exec: %s: %v", command[0], err))
	}
	return nil // not reached: the process has been replaced
}

// execEnvironment returns environ with PATH, GOROOT, and GOTOOLCHAIN set and
// every other variable untouched.
func execEnvironment(environ []string, path, goroot string) []string {
	out := make([]string, 0, len(environ)+3)
	for _, kv := range environ {
		switch {
		case strings.HasPrefix(kv, "PATH="), strings.HasPrefix(kv, "GOROOT="), strings.HasPrefix(kv, "GOTOOLCHAIN="):
		default:
			out = append(out, kv)
		}
	}
	return append(out, "PATH="+path, "GOROOT="+goroot, "GOTOOLCHAIN=local")
}

// versionPath is the PATH a command runs with under a version: its bin first, then
// the caller's PATH. An empty caller PATH adds nothing, because an empty element
// would put the current directory on the command's PATH.
func versionPath(goroot, pathEnv string) string {
	path := filepath.Join(goroot, "bin")
	if pathEnv != "" {
		path += string(os.PathListSeparator) + pathEnv
	}
	return path
}
