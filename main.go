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
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
)

// cliVersion is the go-dist release version. Release builds set it with
// -ldflags "-X main.cliVersion=<version>"; other builds report 0.0.0-dev.
var cliVersion = "0.0.0-dev"

func main() {
	sigs := make(chan os.Signal, 2)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	cmd := func(ctx context.Context) error {
		return runContext(ctx, os.Args[1:], os.Stdout, os.Stderr, os.Getenv("PATH"))
	}
	os.Exit(execute(cmd, os.Stderr, sigs, os.Exit))
}

// signalExitCode is the conventional shell exit status for a process ended by
// the signal: 128 plus its number.
func signalExitCode(sig os.Signal) int {
	if s, ok := sig.(syscall.Signal); ok {
		return 128 + int(s)
	}
	return 130
}

// execute runs a command and returns the process exit status. The first signal
// received cancels the command's context so staging and waiting stop and clean
// up; the command then reports its real outcome. A second signal exits at once
// without waiting for cleanup, which the sweep later finishes. The signal
// source and exit function are parameters so tests never signal the process.
func execute(cmd func(context.Context) error, errOut io.Writer, sigs <-chan os.Signal, exit func(int)) int {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	var got os.Signal
	go func() {
		first := true
		for sig := range sigs {
			if !first {
				exit(signalExitCode(sig))
				return
			}
			first = false
			mu.Lock()
			got = sig
			mu.Unlock()
			cancel()
		}
	}()
	err := cmd(ctx)
	mu.Lock()
	sig := got
	mu.Unlock()
	switch {
	case sig == nil && err == nil:
		return 0
	case sig == nil:
		fmt.Fprintln(errOut, "go-dist:", err)
		return 1
	case err == nil:
		fmt.Fprintln(errOut, "go-dist: interrupted after the change was already being applied; it completed")
	case errors.Is(err, context.Canceled) && err == context.Canceled:
		fmt.Fprintln(errOut, "go-dist: interrupted")
	default:
		fmt.Fprintln(errOut, "go-dist:", err)
	}
	return signalExitCode(sig)
}

func run(args []string, out, errOut io.Writer, pathEnv string) error {
	return runContext(context.Background(), args, out, errOut, pathEnv)
}

func runContext(ctx context.Context, args []string, out, errOut io.Writer, pathEnv string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printHelp(out)
		return nil
	}
	if args[0] == "version" {
		if len(args) != 1 {
			return errors.New("usage: go-dist version")
		}
		_, err := fmt.Fprintf(out, "go-dist %s\n", cliVersion)
		return err
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return fmt.Errorf("unsupported operating system %q (supported: linux, darwin)", runtime.GOOS)
	}
	switch args[0] {
	case "install":
		store, err := newStoreContext(ctx, errOut)
		if err != nil {
			return err
		}
		fs := flag.NewFlagSet("install", flag.ContinueOnError)
		fs.SetOutput(errOut)
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		switch fs.NArg() {
		case 0:
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			return installProjectCommand(store, cwd, projectEnv{gowork: os.Getenv("GOWORK"), gotoolchain: os.Getenv("GOTOOLCHAIN")}, out, errOut, pathEnv)
		case 1:
			return installCommand(store, fs.Arg(0), out, errOut, pathEnv)
		default:
			return errors.New("usage: go-dist install [<version>|latest]")
		}
	case "list":
		offline, err := parseListArgs(args[1:])
		if err != nil {
			return err
		}
		store, err := newStoreContext(ctx, errOut)
		if err != nil {
			return err
		}
		return listCommand(store, offline, out, errOut)
	case "uninstall":
		// A flag-looking argument is a usage error, not a version name.
		if len(args) != 2 || strings.HasPrefix(args[1], "-") {
			return errors.New("usage: go-dist uninstall <version>")
		}
		store, err := newStoreContext(ctx, errOut)
		if err != nil {
			return err
		}
		return uninstallCommand(store, args[1], out, errOut, pathEnv)
	case "init":
		return initCommand(args[1:], os.Getenv("SHELL"), out)
	case "use":
		if len(args) != 2 {
			return errors.New("usage: go-dist use <version>")
		}
		store, err := newStoreContext(ctx, errOut)
		if err != nil {
			return err
		}
		if err := store.use(args[1]); err != nil {
			return err
		}
		fmt.Fprintf(out, "Using Go %s as the machine-wide default\n", args[1])
		return store.pathGuidance(out, pathEnv, guidanceDefault)
	default:
		return fmt.Errorf("unknown command %q; run 'go-dist --help' for usage", args[0])
	}
}

// installCommand installs a version, or the newest stable release when the
// version is "latest", and makes it the machine-wide default.
// Installing a version that is already installed is not an error: it warns on
// errOut, changes nothing, and succeeds, so it stays safe to re-run in scripts.
func installCommand(store *store, version string, out, errOut io.Writer, pathEnv string) error {
	// "latest" is an exact, case-sensitive keyword for install only. It is resolved
	// before any version cleaning and announced before the download starts.
	if version == "latest" {
		resolved, err := store.latest()
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Resolved latest to Go %s\n", resolved)
		version = resolved
	}
	res, err := store.install(version)
	if errors.Is(err, errAlreadyInstalled) {
		v, _ := cleanVersion(version)
		fmt.Fprintf(errOut, "warning: Go %s is already installed and the machine-wide default was not changed; run 'go-dist use %s' to make it the default\n", v, v)
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Installed Go %s in %s\n", res.Version, store.versions)
	if res.Previous != "" {
		fmt.Fprintf(out, "Using Go %s as the machine-wide default (was %s)\n", res.Version, res.Previous)
	} else {
		fmt.Fprintf(out, "Using Go %s as the machine-wide default\n", res.Version)
	}
	return store.pathGuidance(out, pathEnv, guidanceDefault)
}

// parseListArgs parses the arguments of list. Anything other than --offline is
// a usage error, reported before anything is created on disk.
func parseListArgs(args []string) (offline bool, err error) {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	off := fs.Bool("offline", false, "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return false, errors.New("usage: go-dist list [--offline]")
	}
	return *off, nil
}

// listCommand prints the installed versions and, unless offline, the stable
// releases available to install. If the release list cannot be fetched it
// still prints what is installed, warns on errOut, and succeeds.
func listCommand(store *store, offline bool, out, errOut io.Writer) error {
	installed, err := store.installedNames()
	if err != nil {
		return err
	}
	active := store.active()
	if offline {
		_, err = io.WriteString(out, renderList(installed, active, nil))
		return err
	}
	deadline := store.listDeadline
	if deadline == 0 {
		deadline = listReleaseTimeout
	}
	releases, err := store.releaseListWithin(deadline)
	if err != nil {
		fmt.Fprintf(errOut, "warning: could not fetch the available releases from go.dev: %v (use --offline to skip this)\n", err)
		_, err = io.WriteString(out, renderList(installed, active, nil))
		return err
	}
	groups, anyStable := availableGroups(releases, runtime.GOOS, runtime.GOARCH, installed)
	latest, _ := resolveLatest(releases, runtime.GOOS, runtime.GOARCH)
	remote := &remoteView{Groups: groups, AnyStable: anyStable, Latest: latest, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH}
	_, err = io.WriteString(out, renderList(installed, active, remote))
	return err
}

// uninstallCommand removes an installed version. Removing the default switches
// to the newest stable remaining version, or clears the default when none
// remains. A version that is not installed is a warning, not an error, so
// cleanup scripts converge on the state they ask for.
func uninstallCommand(store *store, version string, out, errOut io.Writer, pathEnv string) error {
	res, err := store.uninstall(version)
	if errors.Is(err, errNotInstalled) {
		v, _ := cleanVersion(version)
		fmt.Fprintf(errOut, "warning: Go %s is not installed; nothing to remove\n", v)
		return nil
	}
	if res.Removed {
		// Report what happened even if deleting the files then failed.
		if res.Incomplete {
			fmt.Fprintf(out, "Removed incomplete Go %s\n", res.Version)
		} else {
			fmt.Fprintf(out, "Removed Go %s\n", res.Version)
		}
		switch {
		case res.WasDefault && res.NewDefault != "":
			fmt.Fprintf(out, "Using Go %s as the machine-wide default (was %s)\n", res.NewDefault, res.Version)
			if gerr := store.pathGuidance(out, pathEnv, guidanceDefault); gerr != nil && err == nil {
				err = gerr
			}
		case res.WasDefault:
			if remaining, _ := store.installedNames(); len(remaining) == 0 {
				fmt.Fprintln(out, "No managed Go distributions remain; no default is set")
			} else {
				fmt.Fprintln(out, "No default is set; run 'go-dist use <version>' to choose one")
			}
		case res.Repaired:
			fmt.Fprintf(out, "Repaired the machine-wide default (Go %s) so its go command works\n", store.active())
		}
	}
	return err
}

// projectEnv is the environment that affects Go's toolchain selection.
type projectEnv struct{ gowork, gotoolchain string }

// installProjectCommand installs the toolchain the project in dir requires, as
// Go's own startup selection would pick it, and never changes the default.
func installProjectCommand(store *store, dir string, env projectEnv, out, errOut io.Writer, pathEnv string) error {
	pf, err := findProjectFile(dir, env.gowork)
	if errors.Is(err, errNoProject) {
		return errors.New("usage: go-dist install <version>; with no version it must run inside a Go module or workspace, to install the toolchain that project requires")
	}
	if err != nil {
		return err
	}
	setting := parseToolchainSetting(env.gotoolchain)
	base := store.toolchainBase(setting)
	sel := selectToolchain(pf, base)

	switch sel.Outcome {
	case outcomeSwitchingOff:
		return fmt.Errorf("%s has %s and toolchain default, so Go will not switch from %s to Go %s; run 'go-dist install %s' to make it the machine-wide default", pf.Path, sel.Source, base.Describe, sel.Version, sel.Version)
	case outcomeSatisfied:
		fmt.Fprintf(out, "Nothing to install: %s (%s)\n", sel.Reason, pf.Path)
		return nil
	}

	against := "no Go was found to compare with"
	if base != nil {
		against = "compared with " + base.Describe
	}
	fmt.Fprintf(out, "This project requires Go %s (%s in %s), %s\n", sel.Version, sel.Source, pf.Path, against)

	res, err := store.provision(sel.Version)
	if err != nil {
		return err
	}
	switch {
	case res.Fetched:
		fmt.Fprintf(out, "Installed Go %s in %s\n", res.Version, store.versions)
	case res.Linked:
		fmt.Fprintf(out, "Go %s is already installed; recreated its go%s command\n", res.Version, res.Version)
	default:
		fmt.Fprintf(out, "Go %s is already installed\n", res.Version)
	}
	if d := store.installedDefault(); d != "" {
		fmt.Fprintf(out, "The machine-wide default is unchanged (Go %s); Go selects Go %s for this project automatically\n", d, res.Version)
	} else {
		fmt.Fprintf(out, "No machine-wide default is set, and none was changed\n")
	}
	if setting.Warn != "" {
		fmt.Fprintf(errOut, "warning: %s, so Go will not select Go %s for this project\n", setting.Warn, res.Version)
	}
	if err := store.pathGuidance(out, pathEnv, guidanceProject); err != nil {
		return err
	}
	if base == nil {
		fmt.Fprintf(out, "No go command is available yet; run 'go-dist use %s' to get one\n", res.Version)
	}
	return nil
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, `go-dist manages user-owned Go distributions.

Usage:
  go-dist <command> [arguments]

Commands:
  install <version>  Download an official Go release and make it the default
                     (use "latest" for the newest stable release)
  install            Inside a Go module or workspace, install the toolchain the
                     project requires, without changing the default
  list [--offline]   List installed versions and the stable releases available
                     to install; --offline skips the network
  uninstall <version>
                     Remove an installed version; if it is the default, the newest
                     stable remaining version becomes the default
  use <version>      Select the default for ordinary go commands
  version            Print the go-dist version
  init [shell]       Print shell code (bash, zsh, sh, fish) that puts the managed go
                     first on PATH; the installer adds it to your shell profile

Distributions and activation state are stored in the go-dist home: ~/.go-dist,
or the absolute directory named by GODIST_HOME.
Add its bin directory to PATH as shown by the command when prompted.`)
}

func ensureSupportedArch() error {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return fmt.Errorf("unsupported architecture %q (supported: amd64, arm64)", runtime.GOARCH)
	}
	return nil
}

func cleanVersion(s string) (string, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "go")
	if s == "" || strings.ContainsAny(s, "/\\") || strings.Contains(s, "..") {
		return "", fmt.Errorf("invalid Go version %q", s)
	}
	return s, nil
}

func pathContains(pathEnv, dir string) bool {
	for _, p := range filepath.SplitList(pathEnv) {
		if p != "" {
			a, _ := filepath.Abs(p)
			b, _ := filepath.Abs(dir)
			if a == b {
				return true
			}
		}
	}
	return false
}
