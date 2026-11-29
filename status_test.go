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
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// statusStore is an installed store (1.25.0 and 1.26.2, with 1.26.2 the default)
// whose toolchains are executable, so a go found through its bin counts as a go.
func statusStore(t *testing.T) *store {
	t.Helper()
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	for _, v := range []string{"1.25.0", "1.26.2"} {
		if err := os.Chmod(filepath.Join(s.versions, v, "bin", "go"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GODIST_HOME", s.root)
	t.Setenv("GOWORK", "")
	t.Setenv("GOTOOLCHAIN", "")
	pinShell(t, "bash")
	old := goVersionOnPath
	goVersionOnPath = func() (string, bool) { return "", false }
	t.Cleanup(func() { goVersionOnPath = old })
	return s
}

func inDir(t *testing.T, dir string) {
	t.Helper()
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
}

func runStatus(t *testing.T, pathEnv string, args ...string) (stdout string, code int, err error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err = run(append([]string{"status"}, args...), &out, &errOut, pathEnv)
	return out.String(), exitStatus(err), err
}

func otherGoDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	execFile(t, filepath.Join(dir, "go"))
	return dir
}

func TestStatusReportsTheManagedState(t *testing.T) {
	s := statusStore(t)
	inDir(t, t.TempDir())
	out, code, err := runStatus(t, s.bin, "--for", "exec")
	if err != nil || code != 0 {
		t.Fatalf("status %d, err %v\n%s", code, err, out)
	}
	for _, want := range []string{s.root, "Installed  1.26.2, 1.25.0", "Default    Go 1.26.2", "none (not inside a Go module or workspace)"} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
}

func TestStatusWithNoHomeCreatesNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GODIST_HOME", "")
	t.Setenv("GOWORK", "")
	inDir(t, t.TempDir())
	out, code, err := runStatus(t, "/usr/bin")
	if err != nil || code != 0 || !strings.Contains(out, "Installed  none") || !strings.Contains(out, "Default    none set") {
		t.Fatalf("status %d, err %v\n%s", code, err, out)
	}
	if entries, _ := os.ReadDir(home); len(entries) != 0 {
		t.Fatalf("status created files: %v", entries)
	}
}

// snapshotTree records every path under root with its type, size, and time.
func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		info, err := d.Info()
		if err == nil {
			snap[p] = fmt.Sprintf("%v %d %d", info.Mode(), info.Size(), info.ModTime().UnixNano())
		}
		return nil
	})
	return snap
}

func TestStatusAndExecNoInstallLeaveAHomeExactlyAsItWas(t *testing.T) {
	s := statusStore(t)
	if err := s.ensureTmp(); err != nil {
		t.Fatal(err)
	}
	leftover := filepath.Join(s.tmpPath(), fmt.Sprintf("extract-%d-1", deadPid(t)))
	mkScratch(t, leftover, 0)
	setTreeTimes(t, leftover, time.Now().Add(-2*time.Hour)) // a dead owner's old leftover: a sweep would remove it
	inDir(t, t.TempDir())
	before := snapshotTree(t, s.root)
	if _, _, err := runStatus(t, s.bin); err != nil {
		t.Fatal(err)
	}
	if after := snapshotTree(t, s.root); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Fatalf("status changed the home:\nbefore %v\nafter  %v", before, after)
	}
	if !exists(leftover) {
		t.Fatal("status swept a leftover")
	}
}

func TestStatusShellSection(t *testing.T) {
	s := statusStore(t)
	inDir(t, t.TempDir())
	// The managed go is first.
	out, code, _ := runStatus(t, joinPath(s.bin, "/usr/bin"))
	if code != 0 || !strings.Contains(out, "runs the managed go") || strings.Contains(out, "PROBLEM") {
		t.Fatalf("managed first: status %d\n%s", code, out)
	}
	// Another go wins.
	other := otherGoDir(t)
	out, code, _ = runStatus(t, joinPath(other, s.bin))
	if code != statusProblem || !strings.Contains(out, "runs "+filepath.Join(other, "go")+", not the managed go") || !strings.Contains(out, "PROBLEM") {
		t.Fatalf("another go first: status %d\n%s", code, out)
	}
	// No go at all.
	out, code, _ = runStatus(t, t.TempDir())
	if code != statusProblem || !strings.Contains(out, "no go on PATH") || !strings.Contains(out, s.bin) {
		t.Fatalf("no go: status %d\n%s", code, out)
	}
}

func TestStatusShellFixIsTheGuidanceText(t *testing.T) {
	s := statusStore(t)
	inDir(t, t.TempDir())
	other := otherGoDir(t)
	pathEnv := joinPath(other, s.bin)
	st, err := buildStatus(s, pathEnv, t.TempDir(), projectEnv{}, false)
	if err != nil || st.Shell.Fix == nil {
		t.Fatalf("err %v, fix %v", err, st.Shell.Fix)
	}
	var guidance bytes.Buffer
	if err := s.pathGuidance(&guidance, pathEnv, guidanceDefault); err != nil {
		t.Fatal(err)
	}
	if *st.Shell.Fix != strings.TrimSpace(guidance.String()) {
		t.Fatalf("the fix differs from the guidance:\nfix      %q\nguidance %q", *st.Shell.Fix, guidance.String())
	}
}

func TestAnotherGoIsNotAProblemWhenNothingIsManaged(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GODIST_HOME", "")
	t.Setenv("GOWORK", "")
	inDir(t, t.TempDir())
	out, code, _ := runStatus(t, otherGoDir(t))
	if code != 0 || !strings.Contains(out, "not the managed go") || strings.Contains(out, "PROBLEM") {
		t.Fatalf("status %d\n%s", code, out)
	}
}

func writeModule(t *testing.T, goLine string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/x\n\n"+goLine+"\n")
	return dir
}

func TestStatusProjectSection(t *testing.T) {
	s := statusStore(t)
	pathEnv := joinPath(s.bin, "/usr/bin")
	// Satisfied: the default is newer than the requirement.
	inDir(t, writeModule(t, "go 1.25.0"))
	out, code, _ := runStatus(t, pathEnv)
	if code != 0 || !strings.Contains(out, "OK") || strings.Contains(out, "PROBLEM") {
		t.Fatalf("satisfied: status %d\n%s", code, out)
	}
	// Needs a newer Go that is not installed: a problem with a fix.
	inDir(t, writeModule(t, "go 1.27.0"))
	out, code, _ = runStatus(t, pathEnv)
	if code != statusProblem || !strings.Contains(out, "requires Go 1.27.0") || !strings.Contains(out, "PROBLEM") || !strings.Contains(out, "fix: go-dist install") {
		t.Fatalf("missing: status %d\n%s", code, out)
	}
	// The same, once it is installed.
	stubVersions(t, s, "1.27.0")
	if err := os.Chmod(filepath.Join(s.versions, "1.27.0", "bin", "go"), 0755); err != nil {
		t.Fatal(err)
	}
	symlink(t, "../versions/1.27.0/bin/go", filepath.Join(s.bin, "go1.27.0")) // what install creates
	out, code, _ = runStatus(t, pathEnv)
	if code != 0 || !strings.Contains(out, "requires Go 1.27.0  OK") {
		t.Fatalf("installed: status %d\n%s", code, out)
	}
}

func TestStatusProjectWithToolchainDefault(t *testing.T) {
	s := statusStore(t)
	inDir(t, writeModule(t, "go 1.27.0\ntoolchain default"))
	out, code, _ := runStatus(t, joinPath(s.bin, "/usr/bin"))
	if code != statusProblem || !strings.Contains(out, "toolchain default") || !strings.Contains(out, "fix: go-dist install 1.27.0") {
		t.Fatalf("status %d\n%s", code, out)
	}
}

func TestStatusProjectIgnoredWhenGOTOOLCHAINPins(t *testing.T) {
	s := statusStore(t)
	t.Setenv("GOTOOLCHAIN", "local")
	inDir(t, writeModule(t, "go 1.27.0"))
	out, code, _ := runStatus(t, joinPath(s.bin, "/usr/bin"))
	if code != 0 || !strings.Contains(out, "GOTOOLCHAIN=local") {
		t.Fatalf("status %d\n%s", code, out)
	}
}

func TestStatusForExecIgnoresTheShell(t *testing.T) {
	s := statusStore(t)
	other := otherGoDir(t)
	wrongShell := joinPath(other, s.bin)
	inDir(t, writeModule(t, "go 1.25.0"))
	out, code, _ := runStatus(t, wrongShell, "--for", "exec")
	if code != 0 || !strings.Contains(out, "PROBLEM") {
		t.Fatalf("a wrong shell with --for exec: status %d (the shell is still reported)\n%s", code, out)
	}
	if _, code, _ = runStatus(t, wrongShell); code != statusProblem {
		t.Fatalf("a wrong shell without --for exec: status %d", code)
	}
	inDir(t, writeModule(t, "go 1.27.0"))
	if _, code, _ = runStatus(t, joinPath(s.bin, "/usr/bin"), "--for", "exec"); code != statusProblem {
		t.Fatalf("a project problem with --for exec: status %d", code)
	}
}

func TestStatusJSON(t *testing.T) {
	s := statusStore(t)
	other := otherGoDir(t)
	inDir(t, writeModule(t, "go 1.27.0"))
	out, code, _ := runStatus(t, joinPath(other, s.bin), "--json")
	if code != statusProblem {
		t.Fatalf("status %d", code)
	}
	var got statusJSON
	decodeOnly(t, out, &got)
	if got.Schema != jsonSchema || got.OK || got.ShellOK || got.ProjectOK || got.Home != s.root {
		t.Fatalf("got %+v", got)
	}
	if got.Default == nil || *got.Default != "1.26.2" || strings.Join(got.Installed, " ") != "1.26.2 1.25.0" {
		t.Fatalf("got %+v", got)
	}
	if got.Shell.Go == nil || *got.Shell.Go != filepath.Join(other, "go") || got.Shell.Managed || got.Shell.Fix == nil {
		t.Fatalf("shell %+v", got.Shell)
	}
	if got.Project == nil || got.Project.Requires == nil || *got.Project.Requires != "1.27.0" || got.Project.Satisfied || got.Project.Fix == nil || *got.Project.Fix != "go-dist install" {
		t.Fatalf("project %+v", got.Project)
	}
	// For exec the shell does not count, and the report is otherwise the same.
	inDir(t, writeModule(t, "go 1.25.0"))
	out, code, _ = runStatus(t, joinPath(other, s.bin), "--json", "--for", "exec")
	decodeOnly(t, out, &got)
	if code != 0 || !got.OK || got.ShellOK || !got.ProjectOK {
		t.Fatalf("for exec: status %d, got %+v", code, got)
	}
}

func TestStatusUsageErrors(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GODIST_HOME", "")
	for _, args := range [][]string{{"--for"}, {"--for", "shell"}, {"--bogus"}, {"extra"}} {
		out, code, err := runStatus(t, "/usr/bin", args...)
		if err == nil || code != statusUsage || out != "" {
			t.Errorf("status %v: code %d, err %v, stdout %q", args, code, err, out)
		}
	}
}

func TestStatusJSONForAHomeWithNothingInstalled(t *testing.T) {
	home := filepath.Join(t.TempDir(), ".go-dist")
	if err := os.MkdirAll(filepath.Join(home, "versions"), 0755); err != nil { // exists, but empty
		t.Fatal(err)
	}
	t.Setenv("GODIST_HOME", home)
	t.Setenv("GOWORK", "")
	inDir(t, t.TempDir())
	out, code, err := runStatus(t, t.TempDir(), "--json")
	if err != nil || code != 0 {
		t.Fatalf("status %d, err %v", code, err)
	}
	if !strings.Contains(out, `"installed": []`) || strings.Contains(out, `"installed": null`) {
		t.Fatalf("an empty home must report an empty array:\n%s", out)
	}
	var got statusJSON
	decodeOnly(t, out, &got)
	if got.Default != nil || !got.ShellOK || got.Shell.Go != nil || got.Shell.Fix != nil || got.Project != nil || !got.OK {
		t.Fatalf("no default and no go: shell is not a problem, and says so with nulls: %+v", got)
	}
}

func TestStatusSatisfiedMeansGoWouldFindTheToolchain(t *testing.T) {
	s := statusStore(t)
	pathEnv := joinPath(s.bin, "/usr/bin")
	stubVersions(t, s, "1.27.0") // installed, but with no go1.27.0 command in bin
	if err := os.Chmod(filepath.Join(s.versions, "1.27.0", "bin", "go"), 0755); err != nil {
		t.Fatal(err)
	}
	inDir(t, writeModule(t, "go 1.27.0"))
	out, code, _ := runStatus(t, pathEnv, "--json")
	var got statusJSON
	decodeOnly(t, out, &got)
	if code != statusProblem || got.Project == nil || !got.Project.Installed || got.Project.Satisfied || got.Project.Fix == nil {
		t.Fatalf("installed but not findable: status %d, %+v", code, got.Project)
	}
	// For exec only the toolchain matters, so this is fine and needs no fix.
	out, code, _ = runStatus(t, pathEnv, "--json", "--for", "exec")
	decodeOnly(t, out, &got)
	if code != 0 || !got.ProjectOK || got.Project.Fix != nil || got.Project.Satisfied {
		t.Fatalf("for exec: status %d, %+v", code, got.Project)
	}
	// Once its command exists, Go can find it.
	symlink(t, "../versions/1.27.0/bin/go", filepath.Join(s.bin, "go1.27.0"))
	out, code, _ = runStatus(t, pathEnv, "--json")
	decodeOnly(t, out, &got)
	if code != 0 || !got.Project.Satisfied || !got.Project.Installed {
		t.Fatalf("findable: status %d, %+v", code, got.Project)
	}
}
