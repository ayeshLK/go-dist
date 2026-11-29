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
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// errProblemsFound is returned (with status 5) after the report has been printed;
// execute prints it as the one-line reason for the non-zero status.
var errProblemsFound = errors.New("status found a problem; see the report above")

// shellJSON is the "shell" part of go-dist status --json: which go a command run
// from this environment would use.
type shellJSON struct {
	Go      *string `json:"go"`      // the first go on PATH, null when there is none
	Managed bool    `json:"managed"` // whether it is the one go-dist manages
	Fix     *string `json:"fix"`     // how to fix it, null when nothing is wrong
}

// projectJSON is the "project" part: what the module or workspace in the
// current directory requires.
type projectJSON struct {
	File      string  `json:"file"`
	Requires  *string `json:"requires"`
	Installed bool    `json:"installed"` // the required toolchain is present (all that exec needs)
	Satisfied bool    `json:"satisfied"` // Go would also find it: its go<version> command exists
	Fix       *string `json:"fix"`
	Note      *string `json:"note"`
}

// statusJSON is the output of go-dist status --json.
type statusJSON struct {
	Schema    int          `json:"schema"`
	OK        bool         `json:"ok"`
	ShellOK   bool         `json:"shell_ok"`
	ProjectOK bool         `json:"project_ok"`
	Version   string       `json:"version"`
	Home      string       `json:"home"`
	Default   *string      `json:"default"`
	Installed []string     `json:"installed"`
	Shell     shellJSON    `json:"shell"`
	Project   *projectJSON `json:"project"`
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// readOnlyStore returns a store for the go-dist home that only reads: it creates
// no directory, no marker, and no lock, and never sweeps.
func readOnlyStore() (*store, error) {
	root, err := goDistHome()
	if err != nil {
		return nil, err
	}
	s := &store{root: root, versions: filepath.Join(root, "versions"), bin: filepath.Join(root, "bin")}
	if storeTestHook != nil {
		storeTestHook(s)
	}
	return s, nil
}

// buildStatus computes the report. It changes nothing.
func buildStatus(s *store, pathEnv, dir string, env projectEnv, forExec bool) (statusJSON, error) {
	st := statusJSON{Schema: jsonSchema, Version: cliVersion, Home: s.root, Installed: []string{}}
	if names, err := s.installedNames(); err == nil {
		st.Installed = append([]string{}, names...) // never null: an empty home is an empty array
	}
	st.Default = strPtr(s.installedDefault())

	// The shell: which go would run, and whether it is the managed one. With no
	// default set there is no managed go to expect, so another go is not a problem.
	_, goPath, found := firstGoOnPath(pathEnv)
	if found {
		st.Shell.Go = &goPath
	}
	state, winner := s.diagnosePath(pathEnv)
	st.Shell.Managed = found && state == pathOK
	st.ShellOK = true
	if st.Default != nil && state != pathOK {
		st.ShellOK = false
		fix := strings.TrimSpace(s.shellFix(guidanceDefault, state, winner))
		st.Shell.Fix = &fix
	}

	// The project: what its go and toolchain lines require, and whether that is installed.
	st.ProjectOK = true
	pf, err := findProjectFile(dir, env.gowork)
	switch {
	case err == nil:
		setting := parseToolchainSetting(env.gotoolchain)
		sel := selectToolchain(pf, s.toolchainBase(setting))
		p := &projectJSON{File: pf.Path, Requires: strPtr(sel.Required), Installed: true, Satisfied: true}
		switch {
		case setting.Warn != "":
			p.Note = strPtr(setting.Warn)
		case sel.Outcome == outcomeInstall:
			p.Requires = strPtr(sel.Version)
			p.Installed, p.Satisfied = false, false
			for _, n := range st.Installed {
				if n == sel.Version {
					p.Installed = true
				}
			}
			// Go finds the toolchain as a go<version> command, which install
			// creates and repairs.
			if _, err := os.Stat(filepath.Join(s.bin, "go"+sel.Version)); p.Installed && err == nil {
				p.Satisfied = true
			}
			if !p.Satisfied {
				p.Fix = strPtr("go-dist install")
			}
		case sel.Outcome == outcomeSwitchingOff:
			p.Requires = strPtr(sel.Version)
			p.Installed, p.Satisfied = false, false
			p.Fix = strPtr(fmt.Sprintf("go-dist install %s", sel.Version))
			p.Note = strPtr(fmt.Sprintf("%s has %s and toolchain default, so Go will not switch to Go %s", pf.Path, sel.Source, sel.Version))
		}
		st.Project = p
		// For exec only the toolchain itself matters; its go<version> command is
		// what Go uses to switch, which exec never does.
		st.ProjectOK = p.Satisfied || (forExec && p.Installed)
		if forExec && p.Installed && !p.Satisfied {
			p.Fix = nil
		}
	case errors.Is(err, errNoProject):
		// no project: nothing to report
	default:
		return st, err
	}
	return st, nil
}

// renderStatus is the text form of the report.
func renderStatus(st statusJSON) string {
	var b strings.Builder
	fmt.Fprintf(&b, "go-dist %s, home %s\n\n", st.Version, st.Home)
	if len(st.Installed) == 0 {
		b.WriteString("Installed  none\n")
	} else {
		fmt.Fprintf(&b, "Installed  %s\n", strings.Join(st.Installed, ", "))
	}
	if st.Default != nil {
		fmt.Fprintf(&b, "Default    Go %s\n", *st.Default)
	} else {
		b.WriteString("Default    none set\n")
	}
	switch {
	case st.Shell.Go == nil:
		b.WriteString("Shell      no go on PATH")
	case st.Shell.Managed:
		fmt.Fprintf(&b, "Shell      runs the managed go (%s)", *st.Shell.Go)
	default:
		fmt.Fprintf(&b, "Shell      runs %s, not the managed go", *st.Shell.Go)
	}
	if st.Shell.Fix != nil {
		b.WriteString("  PROBLEM\n")
		for _, line := range strings.Split(*st.Shell.Fix, "\n") {
			b.WriteString("             " + line + "\n")
		}
	} else {
		b.WriteString("\n")
	}
	switch p := st.Project; {
	case p == nil:
		b.WriteString("Project    none (not inside a Go module or workspace)\n")
	default:
		req := "no particular Go"
		if p.Requires != nil {
			req = "Go " + *p.Requires
		}
		fmt.Fprintf(&b, "Project    %s requires %s", p.File, req)
		if p.Satisfied {
			b.WriteString("  OK\n")
		} else {
			b.WriteString("  PROBLEM\n")
		}
		if p.Note != nil {
			b.WriteString("             " + *p.Note + "\n")
		}
		if p.Fix != nil {
			b.WriteString("             fix: " + *p.Fix + "\n")
		}
	}
	return b.String()
}

// statusCommand prints the report and exits 0 when it found no problem and 5
// when it found one. forExec stops the shell's PATH from counting, because
// go-dist exec does not depend on it.
func statusCommand(args []string, out io.Writer, pathEnv string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	asJSON := fs.Bool("json", false, "")
	forWhat := fs.String("for", "", "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 || (*forWhat != "" && *forWhat != "exec") {
		return usageError("usage: go-dist status [--json] [--for exec]")
	}
	s, err := readOnlyStore()
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	st, err := buildStatus(s, pathEnv, cwd, projectEnv{gowork: os.Getenv("GOWORK"), gotoolchain: os.Getenv("GOTOOLCHAIN")}, *forWhat == "exec")
	if err != nil {
		return err
	}
	st.OK = st.ProjectOK && (st.ShellOK || *forWhat == "exec")
	if *asJSON {
		err = writeJSON(out, st)
	} else {
		_, err = io.WriteString(out, renderStatus(st))
	}
	if err != nil {
		return err
	}
	if !st.OK {
		return withStatus(statusProblem, errProblemsFound)
	}
	return nil
}
