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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// goVersion is a Go release version ordered the way Go orders them:
// 1.21 (a language version) < 1.21rc1 < 1.21.0 < 1.21.1.
type goVersion struct {
	major, minor int
	patch        int    // -1 when the version has no patch component
	kind         string // "", "alpha", "beta", or "rc"
	pre          int
}

// goVersionRE is the one shape every command and project line is held to: a
// major, an optional minor and patch, and an optional prerelease. A patch and a
// prerelease may coexist (go1.9.2rc2 is a real release). Numbers are bounded to
// six digits so an absurd argument is invalid instead of an over-long file name.
var goVersionRE = regexp.MustCompile(`^(\d{1,6})(?:\.(\d{1,6}))?(?:\.(\d{1,6}))?(?:(alpha|beta|rc)(\d{1,6}))?$`)

// parseGoVersionOrdered parses "1.21", "go1.21rc1", "1.21.0" and similar.
func parseGoVersionOrdered(s string) (goVersion, bool) {
	m := goVersionRE.FindStringSubmatch(strings.TrimPrefix(s, "go"))
	if m == nil {
		return goVersion{}, false
	}
	atoi := func(v string) int {
		n, _ := strconv.Atoi(v) // the pattern guarantees digits
		return n
	}
	v := goVersion{major: atoi(m[1]), patch: -1}
	if m[2] != "" {
		v.minor = atoi(m[2])
	}
	if m[3] != "" {
		v.patch = atoi(m[3])
	}
	if m[4] != "" {
		v.kind, v.pre = m[4], atoi(m[5])
	}
	return v, true
}

// compareGoVersions orders two versions as Go does: major, minor, patch (an
// absent patch sorts first), then prerelease kind and number.
func compareGoVersions(a, b goVersion) int {
	for _, d := range [][2]int{{a.major, b.major}, {a.minor, b.minor}, {a.patch, b.patch}} {
		if d[0] != d[1] {
			if d[0] < d[1] {
				return -1
			}
			return 1
		}
	}
	// A language version without a patch sorts before its prereleases (1.21 <
	// 1.21rc1), but once there is a patch a release sorts after them (1.9.2rc2 <
	// 1.9.2); an empty kind is a release.
	if a.kind != b.kind {
		if a.patch >= 0 && (a.kind == "" || b.kind == "") {
			if a.kind == "" {
				return 1
			}
			return -1
		}
		return strings.Compare(a.kind, b.kind)
	}
	switch {
	case a.pre < b.pre:
		return -1
	case a.pre > b.pre:
		return 1
	}
	return 0
}

// newerGoVersion reports whether a is newer than b; false if either does not parse.
func newerGoVersion(a, b string) bool {
	va, okA := parseGoVersionOrdered(a)
	vb, okB := parseGoVersionOrdered(b)
	return okA && okB && compareGoVersions(va, vb) > 0
}

// goLineToolchain returns the toolchain version Go asks for when go.mod or
// go.work has "go <version>": a missing patch becomes ".0" (go 1.28 asks for
// go1.28.0), and a patch or prerelease is used as written.
func goLineToolchain(v string) (string, bool) {
	gv, ok := parseGoVersionOrdered(v)
	if !ok {
		return "", false
	}
	v = strings.TrimPrefix(v, "go")
	if gv.patch < 0 && gv.kind == "" {
		v += ".0"
	}
	return v, true
}

// projectFile holds the directives of a go.mod or go.work file that decide
// which toolchain Go selects at startup.
type projectFile struct {
	Path      string // absolute path
	Name      string // "go.mod" or "go.work"
	Go        string // the go line's value, "" if absent
	Toolchain string // the toolchain line's value ("go1.26.2" or "default"), "" if absent
}

// scanDirectives reads the go and toolchain lines of a go.mod or go.work file.
// It rejects values Go itself rejects, such as "toolchain local".
func scanDirectives(path string) (projectFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return projectFile{}, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return projectFile{}, err
	}
	pf := projectFile{Path: abs, Name: filepath.Base(abs)}
	for _, line := range strings.Split(string(data), "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		value := strings.Trim(fields[1], "\"`")
		switch fields[0] {
		case "go":
			if _, ok := parseGoVersionOrdered(value); !ok {
				return projectFile{}, fmt.Errorf("invalid go version %q in %s", value, abs)
			}
			pf.Go = value
		case "toolchain":
			if _, ok := parseGoVersionOrdered(value); value != "default" && !(strings.HasPrefix(value, "go") && ok) {
				return projectFile{}, fmt.Errorf("invalid toolchain %q in %s", value, abs)
			}
			pf.Toolchain = value
		}
	}
	return pf, nil
}

var errNoProject = errors.New("not inside a Go module or workspace")

// searchUp looks for a regular file called name in dir and then each parent.
func searchUp(dir, name string) (string, bool) {
	for {
		candidate := filepath.Join(dir, name)
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// findProjectFile returns the file whose directives drive Go's startup
// toolchain selection for dir: a go.work file when one applies (it replaces
// go.mod entirely), otherwise the nearest go.mod. gowork is the GOWORK
// setting: "off" skips workspaces, a path names the workspace file, and ""
// or "auto" searches the working directory and its parents.
func findProjectFile(dir, gowork string) (projectFile, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return projectFile{}, err
	}
	switch {
	case gowork == "off":
	case gowork != "" && gowork != "auto":
		return scanDirectives(gowork)
	default:
		if p, ok := searchUp(abs, "go.work"); ok {
			return scanDirectives(p)
		}
	}
	if p, ok := searchUp(abs, "go.mod"); ok {
		return scanDirectives(p)
	}
	return projectFile{}, errNoProject
}

// baseToolchain is the toolchain a project's requirement is compared against:
// the one Go starts from.
type baseToolchain struct {
	Version  string // for example "1.27.4"
	Describe string // for example "Go 1.27.4 (go-dist default)"
}

type outcomeKind int

const (
	// outcomeSatisfied means Go will not switch toolchains for this project.
	outcomeSatisfied outcomeKind = iota
	// outcomeInstall means Go will look for Version as a go<version> command.
	outcomeInstall
	// outcomeSwitchingOff means "toolchain default" stops Go from switching
	// although the go line is newer than the base.
	outcomeSwitchingOff
)

// selection is the result of applying Go's startup selection to a project.
type selection struct {
	Outcome outcomeKind
	Version string // the toolchain to install (outcomeInstall) or that Go cannot switch to (outcomeSwitchingOff)
	Source  string // the line that names it, for example "toolchain line go1.26.2"
	File    projectFile
	Reason  string // why nothing is needed (outcomeSatisfied)
	// Required is the toolchain the project asks for, when it names one, whether
	// or not the base already satisfies it ("" when it asks for none or turns
	// switching off).
	Required string
}

// selectToolchain applies Go's startup selection. "toolchain default" turns
// switching off. Otherwise the requirement is the newer of the toolchain line
// and go<version> for the go line, and it matters only if it is newer than the
// base. A nil base means nothing to compare with, so any requirement applies.
func selectToolchain(pf projectFile, base *baseToolchain) selection {
	sel := selection{File: pf}
	goName, haveGo := goLineToolchain(pf.Go)
	goSource := "go line " + pf.Go + " (go" + goName + ")"

	if pf.Toolchain == "default" {
		if haveGo && base != nil && newerGoVersion(goName, base.Version) {
			sel.Outcome, sel.Version, sel.Source = outcomeSwitchingOff, goName, goSource
			return sel
		}
		sel.Reason = "the toolchain default line stops Go from switching toolchains for this project"
		return sel
	}

	toolchain := strings.TrimPrefix(pf.Toolchain, "go")
	var candidate, source string
	switch {
	case pf.Toolchain != "" && (!haveGo || !newerGoVersion(goName, toolchain)):
		candidate, source = toolchain, "toolchain line "+pf.Toolchain
	case haveGo:
		candidate, source = goName, goSource
	default:
		sel.Reason = "the project does not name a Go version"
		return sel
	}
	sel.Required = candidate
	if base != nil && !newerGoVersion(candidate, base.Version) {
		sel.Reason = fmt.Sprintf("the project requires Go %s (%s) and %s is at least that new", candidate, source, base.Describe)
		return sel
	}
	sel.Outcome, sel.Version, sel.Source = outcomeInstall, candidate, source
	return sel
}

// toolchainSetting is what the GOTOOLCHAIN environment variable means for
// project toolchain selection.
type toolchainSetting struct {
	Value string
	// Warn, when set, says why Go will not select the project's toolchain.
	Warn string
	// Base is the version Go starts from for <name>+auto and <name>+path.
	Base string
}

// parseToolchainSetting interprets GOTOOLCHAIN. Unset, auto, path, local+auto,
// and local+path let Go switch. "local" never switches and a bare name pins
// one toolchain; both defeat a project's toolchain line. <name>+auto and
// <name>+path switch, but start from <name> rather than the default.
func parseToolchainSetting(value string) toolchainSetting {
	setting := toolchainSetting{Value: value}
	switch value {
	case "", "auto", "path", "local+auto", "local+path":
		return setting
	case "local":
		setting.Warn = "GOTOOLCHAIN=local, so Go never switches toolchains"
		return setting
	}
	name, mode := value, ""
	if i := strings.LastIndex(value, "+"); i >= 0 {
		name, mode = value[:i], value[i+1:]
		if mode != "auto" && mode != "path" {
			return setting // not a form Go accepts; nothing to say
		}
	}
	if !strings.HasPrefix(name, "go") {
		return setting
	}
	if _, ok := parseGoVersionOrdered(name); !ok {
		return setting
	}
	if mode == "" {
		setting.Warn = "GOTOOLCHAIN=" + value + " pins that one toolchain"
		return setting
	}
	setting.Base = strings.TrimPrefix(name, "go")
	return setting
}

// goVersionOnPath returns the version of the go command found on PATH, asking
// it with GOTOOLCHAIN=local so the question cannot trigger a toolchain switch.
// It is a variable so tests can substitute it.
var goVersionOnPath = func() (string, bool) {
	path, err := exec.LookPath("go")
	if err != nil {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "env", "GOVERSION")
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local")
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	version := strings.TrimPrefix(strings.TrimSpace(string(out)), "go")
	if _, ok := parseGoVersionOrdered(version); !ok {
		return "", false
	}
	return version, true
}

// toolchainBase returns what a project's requirement is compared against, in
// order: the toolchain named by GOTOOLCHAIN=<name>+auto|+path, the go-dist
// default, the go found on PATH, or nil when there is nothing to compare with.
func (s *store) toolchainBase(setting toolchainSetting) *baseToolchain {
	if setting.Base != "" {
		return &baseToolchain{Version: setting.Base, Describe: fmt.Sprintf("Go %s (GOTOOLCHAIN=%s)", setting.Base, setting.Value)}
	}
	if v := s.installedDefault(); v != "" {
		if _, ok := parseGoVersionOrdered(v); ok {
			return &baseToolchain{Version: v, Describe: fmt.Sprintf("Go %s (go-dist default)", v)}
		}
	}
	if v, ok := goVersionOnPath(); ok {
		return &baseToolchain{Version: v, Describe: fmt.Sprintf("Go %s (found on PATH)", v)}
	}
	return nil
}
