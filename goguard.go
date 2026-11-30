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
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// What go_dist_go will run. The set is fixed here: no argument, file, or
// environment variable widens it. Everything not listed is refused, so a flag or
// command that a later Go release adds is refused until someone adds it here.

// goArgKind says what the positional arguments of a go command may be.
type goArgKind int

const (
	goArgsNone     goArgKind = iota // none
	goArgsPackages                  // local package patterns inside the execution root
	goArgsEnvNames                  // names of Go environment variables from goEnvNames
	goArgsDocRefs                   // a local package, a standard-library package, or a symbol
)

type goCommand struct {
	flags map[string]bool // allowed flags, and whether each takes a value
	args  goArgKind
}

var goCommands = map[string]goCommand{
	"version": {args: goArgsNone},
	"env":     {args: goArgsEnvNames},
	"list": {args: goArgsPackages, flags: map[string]bool{
		"json": false, "m": false, "f": true, "tags": true, "deps": false, "test": false,
	}},
	"build": {args: goArgsPackages, flags: map[string]bool{
		"v": false, "race": false, "tags": true, "trimpath": false,
	}},
	"vet": {args: goArgsPackages, flags: map[string]bool{"tags": true, "json": false}},
	"test": {args: goArgsPackages, flags: map[string]bool{
		"run": true, "v": false, "count": true, "race": false, "short": false, "timeout": true,
		"tags": true, "json": false, "cover": false, "failfast": false, "shuffle": true,
		"parallel": true, "vet": true, "bench": true, "benchtime": true, "skip": true,
	}},
	"fmt":        {args: goArgsPackages, flags: map[string]bool{"n": false, "x": false}},
	"doc":        {args: goArgsDocRefs, flags: map[string]bool{"all": false, "short": false}},
	"mod verify": {args: goArgsNone},
	"mod graph":  {args: goArgsNone},
	"mod why":    {args: goArgsDocRefs, flags: map[string]bool{"m": false}},
}

// goEnvNames are the Go environment variables `go env` may be asked for by name.
// A bare `go env` prints them all, including a GOPROXY URL that can carry a
// credential, so it is refused.
var goEnvNames = map[string]bool{
	"GOVERSION": true, "GOROOT": true, "GOPATH": true, "GOOS": true, "GOARCH": true,
	"GOMOD": true, "GOWORK": true, "GOTOOLCHAIN": true, "GOCACHE": true, "GOMODCACHE": true,
}

// refusedGoFlag reports flags that run a program or write outside the project.
// They are refused by name even if a table entry were ever to list them, and the
// error says so rather than only "not allowed".
func refusedGoFlag(name string) bool {
	switch name {
	case "exec", "toolexec", "vettool", "ldflags", "gcflags", "asmflags", "C", "overlay", "modfile",
		"o", "args", "trace", "outputdir":
		return true
	}
	return strings.HasSuffix(name, "profile") || strings.HasPrefix(name, "test.")
}

func allowedGoCommands() string {
	names := make([]string, 0, len(goCommands))
	for n := range goCommands {
		names = append(names, n)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// checkGoArgs decides whether go_dist_go may run `go` with args in dir. It runs
// before anything starts and refuses by default. dir and root are absolute with
// symbolic links resolved; a local package argument must, resolved the same way,
// lie inside root. Only the package arguments touch the file system.
func checkGoArgs(args []string, dir, root string) error {
	if len(args) == 0 {
		return fmt.Errorf("no go command given; go_dist_go accepts: %s", allowedGoCommands())
	}
	key, rest := args[0], args[1:]
	if strings.HasPrefix(key, "-") {
		return fmt.Errorf("the first argument must be a go command, not %q; go_dist_go accepts: %s", key, allowedGoCommands())
	}
	if key == "mod" && len(rest) > 0 {
		key, rest = "mod "+rest[0], rest[1:]
	}
	cmd, ok := goCommands[key]
	if !ok {
		return fmt.Errorf("go %s is not allowed; go_dist_go accepts: %s", strings.Join(args[:min(len(args), 2)], " "), allowedGoCommands())
	}

	var positional []string
	moduleMode := false
	for i := 0; i < len(rest); i++ {
		t := rest[i]
		if t == "--" {
			return fmt.Errorf("%q is not allowed: what follows it is not parsed as flags", t)
		}
		if len(t) < 2 || t[0] != '-' {
			positional = append(positional, t)
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(t, "-"), "-")
		name, _, hasValue := strings.Cut(name, "=")
		if name == "" || name[0] == '-' {
			return fmt.Errorf("flag %q is not allowed", t)
		}
		if refusedGoFlag(name) {
			return fmt.Errorf("flag -%s is not allowed: it can run a program or write outside the project", name)
		}
		takesValue, ok := cmd.flags[name]
		if !ok {
			return fmt.Errorf("flag -%s is not allowed for go %s", name, key)
		}
		if name == "m" {
			moduleMode = true
		}
		if takesValue && !hasValue {
			if i+1 >= len(rest) {
				return fmt.Errorf("flag -%s needs a value", name)
			}
			i++
		}
	}

	if moduleMode && len(positional) > 0 {
		return fmt.Errorf("go %s -m takes no arguments here, got %q", key, positional[0])
	}
	if cmd.args == goArgsEnvNames && len(positional) == 0 {
		return fmt.Errorf("go env must name the variables it is asked for (%s): a bare go env prints them all, credentials included", goEnvNameList())
	}
	for _, p := range positional {
		if err := checkGoPositional(cmd.args, key, p, dir, root); err != nil {
			return err
		}
	}
	return nil
}

func checkGoPositional(kind goArgKind, key, p, dir, root string) error {
	switch kind {
	case goArgsNone:
		return fmt.Errorf("go %s takes no arguments here, got %q", key, p)
	case goArgsEnvNames:
		if !goEnvNames[p] {
			return fmt.Errorf("go env may only be asked for named variables (%s), got %q", goEnvNameList(), p)
		}
		return nil
	case goArgsDocRefs:
		if !strings.HasPrefix(p, ".") {
			return checkDocRef(p)
		}
	}
	return checkLocalPattern(p, dir, root)
}

func goEnvNameList() string {
	names := make([]string, 0, len(goEnvNames))
	for n := range goEnvNames {
		names = append(names, n)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// checkLocalPattern accepts "." or a "./..." path that stays inside root once
// symbolic links are resolved. Go does not follow a link met while it walks a
// "..." pattern, so the part before the wildcard is the only place to check.
func checkLocalPattern(p, dir, root string) error {
	if p != "." && !strings.HasPrefix(p, "./") {
		return fmt.Errorf("package argument %q is not a local pattern; use ., ./..., or ./path", p)
	}
	if strings.Contains(p, "@") || strings.Contains(p, "://") || strings.Contains(p, `\`) || filepath.IsAbs(p) {
		return fmt.Errorf("package argument %q is not a local pattern", p)
	}
	for _, el := range strings.Split(p, "/") {
		if el == ".." {
			return fmt.Errorf("package argument %q leaves the directory", p)
		}
	}
	base := p
	if i := strings.Index(p, "..."); i >= 0 {
		base = p[:i]
		base = base[:strings.LastIndex(base, "/")+1]
	}
	real, err := filepath.EvalSymlinks(filepath.Join(dir, filepath.FromSlash(base)))
	if err != nil {
		return fmt.Errorf("package argument %q does not exist", p)
	}
	if !withinRoot(root, real) {
		return fmt.Errorf("package argument %q is outside the execution root", p)
	}
	return nil
}

// checkDocRef accepts a standard-library package or a symbol, such as fmt,
// net/http, or fmt.Println. A path whose first element has a dot names a module
// and is refused, as is a module version.
func checkDocRef(p string) error {
	if p == "" || strings.Contains(p, "@") || strings.Contains(p, "://") || filepath.IsAbs(p) {
		return fmt.Errorf("argument %q is not a standard-library package, a local package, or a symbol", p)
	}
	for _, r := range p {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '.' || r == '/' || r == '-') {
			return fmt.Errorf("argument %q is not a standard-library package, a local package, or a symbol", p)
		}
	}
	for _, el := range strings.Split(p, "/") {
		if el == ".." {
			return fmt.Errorf("argument %q leaves the directory", p)
		}
	}
	if first, _, ok := strings.Cut(p, "/"); ok && strings.Contains(first, ".") {
		return fmt.Errorf("argument %q names a module; only standard-library and local packages are allowed", p)
	}
	return nil
}

// withinRoot reports whether p is root or below it, comparing path elements, so a
// sibling such as /work/app2 is not inside /work/app. Both are absolute and have
// their symbolic links resolved.
func withinRoot(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolveExecutionRoot returns the absolute, symlink-resolved directory go_dist_go
// may run in: given, or the server's working directory when it is empty. A root
// that is not a directory, or is the file system root or the user's home
// directory, is a usage error: it would limit nothing.
func resolveExecutionRoot(given string) (string, error) {
	root := given
	if root == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("cannot find the working directory: %w (pass --execution-root)", err)
		}
		root = wd
	} else if !filepath.IsAbs(root) {
		return "", usageErrorf("--execution-root must be an absolute path, got %q", root)
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", usageErrorf("--execution-root %q is not an existing directory", root)
	}
	if st, err := os.Stat(real); err != nil || !st.IsDir() {
		return "", usageErrorf("--execution-root %q is not an existing directory", root)
	}
	if filepath.Dir(real) == real || isHomeDir(real) {
		if given == "" {
			return "", usageErrorf("go_dist_go needs --execution-root: the working directory (%s) is too broad to limit anything", real)
		}
		return "", usageErrorf("--execution-root %q is too broad to limit anything; name the project directory", given)
	}
	return real, nil
}

func isHomeDir(p string) bool {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return false
	}
	real, err := filepath.EvalSymlinks(home)
	return err == nil && real == p
}

// resolveGoDir returns the directory a go_dist_go call runs in: dir (default: the
// root), which must be an existing absolute directory inside root once symbolic
// links are resolved. The resolved path is the one the command runs in.
func resolveGoDir(root, dir string) (string, error) {
	if dir == "" {
		dir = root
	}
	d, err := requireDir(dir)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(d)
	if err != nil {
		return "", fmt.Errorf("dir %q is not an existing directory", dir)
	}
	if !withinRoot(root, real) {
		return "", fmt.Errorf("dir %q is outside the execution root %s", dir, root)
	}
	return real, nil
}
