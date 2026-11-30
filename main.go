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
		return exitStatus(err)
	case err == nil:
		fmt.Fprintln(errOut, "go-dist: interrupted after the change was already being applied; it completed")
	case err == context.Canceled:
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
	if handled, err := helpRequest(args, out); handled {
		return err
	}
	if args[0] == "version" {
		if len(args) == 2 && args[1] == "--json" {
			return writeJSON(out, versionJSON{Schema: jsonSchema, Version: cliVersion})
		}
		if len(args) != 1 {
			return usageError("usage: go-dist version [--json]")
		}
		_, err := fmt.Fprintf(out, "go-dist %s\n", cliVersion)
		return err
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return fmt.Errorf("unsupported operating system %q (supported: linux, darwin)", runtime.GOOS)
	}
	switch args[0] {
	case "install":
		// Arguments are checked before the go-dist home is created, so a bad
		// command line leaves the machine as it was.
		fs := flag.NewFlagSet("install", flag.ContinueOnError)
		fs.SetOutput(errOut)
		if err := fs.Parse(args[1:]); err != nil {
			return withStatus(statusUsage, err)
		}
		if fs.NArg() > 1 {
			return usageError("usage: go-dist install [<version>|latest]")
		}
		if fs.NArg() == 1 && fs.Arg(0) != "latest" {
			if _, err := parseVersion(fs.Arg(0)); err != nil {
				return err
			}
		}
		store, err := newStoreContext(ctx, errOut)
		if err != nil {
			return err
		}
		if fs.NArg() == 0 {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			return installProjectCommand(store, cwd, projectEnv{gowork: os.Getenv("GOWORK"), gotoolchain: os.Getenv("GOTOOLCHAIN")}, out, errOut, pathEnv)
		}
		return installCommand(store, fs.Arg(0), out, errOut, pathEnv)
	case "list":
		offline, asJSON, err := parseListArgs(args[1:])
		if err != nil {
			return err
		}
		store, err := newStoreContext(ctx, errOut)
		if err != nil {
			return err
		}
		return listCommandOpts(store, offline, asJSON, out, errOut)
	case "uninstall":
		// A flag-looking argument is a usage error, not a version name.
		if len(args) != 2 || strings.HasPrefix(args[1], "-") {
			return usageError("usage: go-dist uninstall <version>")
		}
		version, err := parseVersion(args[1])
		if err != nil {
			return err
		}
		store, err := newStoreContext(ctx, errOut)
		if err != nil {
			return err
		}
		return uninstallCommand(store, version, out, errOut, pathEnv)
	case "init":
		return initCommand(args[1:], os.Getenv("SHELL"), out)
	case "status":
		return statusCommand(args[1:], out, pathEnv)
	case "exec":
		return execCommand(ctx, args[1:], errOut, pathEnv)
	case "mcp":
		return mcpCommand(ctx, args[1:], os.Stdin, out, errOut, pathEnv)
	case "use":
		if len(args) != 2 {
			return usageError("usage: go-dist use <version>")
		}
		version, err := parseVersion(args[1])
		if err != nil {
			return err
		}
		store, err := newStoreContext(ctx, errOut)
		if err != nil {
			return err
		}
		if err := store.use(version); err != nil {
			return err
		}
		fmt.Fprintf(out, "Using Go %s as the machine-wide default\n", version)
		return store.pathGuidance(out, pathEnv, guidanceDefault)
	default:
		return usageErrorf("unknown command %q; run 'go-dist --help' for usage", args[0])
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
		v, _ := parseVersion(version)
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

// parseListArgs parses the arguments of list. Anything other than --offline and
// --json is a usage error, reported before anything is created on disk.
func parseListArgs(args []string) (offline, asJSON bool, err error) {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	off := fs.Bool("offline", false, "")
	js := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return false, false, usageError("usage: go-dist list [--offline] [--json]")
	}
	return *off, *js, nil
}

// listCommand prints the installed versions and, unless offline, the stable
// releases available to install. If the release list cannot be fetched it
// still prints what is installed, warns on errOut, and succeeds.
func listCommand(store *store, offline bool, out, errOut io.Writer) error {
	return listCommandOpts(store, offline, false, out, errOut)
}

// listCommandOpts is listCommand with the choice of the JSON form, which prints
// the same values as one object on out, with every warning still on errOut.
func listCommandOpts(store *store, offline, asJSON bool, out, errOut io.Writer) error {
	installed, active, status, remote, err := listData(store, offline, errOut)
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(out, buildListJSON(installed, active, status, remote))
	}
	_, err = io.WriteString(out, renderList(installed, active, remote))
	return err
}

// listData gathers what list reports: the installed versions, the default, and
// unless offline the available releases, with status saying how that went
// ("ok", "offline", or "unreachable", the last with a warning on errOut). It
// treats a go-dist home that does not exist as holding nothing, so a read-only
// caller can use it without creating the home. The CLI and the MCP tool share it.
func listData(store *store, offline bool, errOut io.Writer) (installed []string, active, status string, remote *remoteView, err error) {
	installed, err = store.installedNames()
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, "", "", nil, err
		}
		installed, err = nil, nil
	}
	active = store.active()
	status = "offline"
	if !offline {
		status = "ok"
		deadline := store.listDeadline
		if deadline == 0 {
			deadline = listReleaseTimeout
		}
		releases, rerr := store.releaseListWithin(deadline)
		if rerr != nil {
			fmt.Fprintf(errOut, "warning: could not fetch the available releases from go.dev: %v (use --offline to skip this)\n", rerr)
			status = "unreachable"
		} else {
			groups, anyStable := availableGroups(releases, runtime.GOOS, runtime.GOARCH, installed)
			latest, _ := resolveLatest(releases, runtime.GOOS, runtime.GOARCH)
			remote = &remoteView{Groups: groups, AnyStable: anyStable, Latest: latest, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH}
		}
	}
	return installed, active, status, remote, nil
}

// buildListJSON assembles the --json form of list from the same values the text
// form renders.
func buildListJSON(installed []string, active, status string, remote *remoteView) listJSON {
	res := listJSON{Schema: jsonSchema, Installed: append([]string{}, installed...), AvailableStatus: status}
	if active != "" {
		res.Default = &active
	}
	if remote != nil {
		if remote.Latest != "" {
			latest := remote.Latest
			res.Latest = &latest
		}
		res.Available = []string{}
		for _, g := range remote.Groups {
			res.Available = append(res.Available, g.Versions...)
		}
	}
	return res
}

// uninstallCommand removes an installed version. Removing the default switches
// to the newest stable remaining version, or clears the default when none
// remains. A version that is not installed is a warning, not an error, so
// cleanup scripts converge on the state they ask for.
func uninstallCommand(store *store, version string, out, errOut io.Writer, pathEnv string) error {
	res, err := store.uninstall(version)
	if errors.Is(err, errNotInstalled) {
		v, _ := parseVersion(version)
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
		return usageError("usage: go-dist install <version>; with no version it must run inside a Go module or workspace, to install the toolchain that project requires")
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

func ensureSupportedArch() error {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return fmt.Errorf("unsupported architecture %q (supported: amd64, arm64)", runtime.GOARCH)
	}
	return nil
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
