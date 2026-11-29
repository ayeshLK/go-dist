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
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
)

var (
	builtOnce sync.Once
	builtBin  string
	builtDir  string
	builtErr  error
)

// goDistBinary builds the CLI once per test run, so exec's replacement of the
// process can be observed from outside.
func goDistBinary(t *testing.T) string {
	t.Helper()
	builtOnce.Do(func() {
		builtDir, builtErr = os.MkdirTemp("", "go-dist-exec-test")
		if builtErr != nil {
			return
		}
		builtBin = filepath.Join(builtDir, "go-dist")
		out, err := exec.Command("go", "build", "-o", builtBin, ".").CombinedOutput()
		if err != nil {
			builtErr = fmt.Errorf("go build: %v\n%s", err, out)
		}
	})
	if builtErr != nil {
		t.Fatal(builtErr)
	}
	return builtBin
}

func TestMain(m *testing.M) {
	code := m.Run()
	if builtDir != "" {
		os.RemoveAll(builtDir)
	}
	os.Exit(code)
}

// stubToolchain writes a go script for a version that reports itself and, for a
// few verbs, what the environment looks like or how to end.
func stubToolchain(t *testing.T, s *store, version string) {
	t.Helper()
	script := `#!/bin/sh
case "$1" in
  version) echo "go version go` + version + ` stub/stub" ;;
  env) echo "PATH=$PATH"; echo "GOROOT=$GOROOT"; echo "GOTOOLCHAIN=$GOTOOLCHAIN"; echo "EXTRA=$EXTRA" ;;
  exit) exit "$2" ;;
  selfkill) kill -TERM $$ ;;
  stdout) echo "from the command" ;;
esac
`
	p := filepath.Join(s.versions, version, "bin", "go")
	writeFile(t, p, script)
	if err := os.Chmod(p, 0755); err != nil {
		t.Fatal(err)
	}
}

// execStore is a marked go-dist home with stub toolchains 1.25.0 and 1.26.2,
// 1.26.2 the default.
func execStore(t *testing.T) *store {
	t.Helper()
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	for _, v := range []string{"1.25.0", "1.26.2"} {
		stubToolchain(t, s, v)
	}
	writeFile(t, filepath.Join(s.root, homeMarker), homeMarkerLine+"\n")
	return s
}

type ran struct {
	stdout, stderr string
	code           int
	signal         syscall.Signal
}

// runDist runs the built CLI with a minimal environment.
func runDist(t *testing.T, home string, env []string, dir string, args ...string) ran {
	t.Helper()
	cmd := exec.Command(goDistBinary(t), args...)
	cmd.Dir = dir
	cmd.Env = append([]string{"PATH=/usr/bin:/bin", "HOME=" + t.TempDir(), "GODIST_HOME=" + home}, env...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	r := ran{stdout: out.String(), stderr: errOut.String()}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		ws := ee.Sys().(syscall.WaitStatus)
		if ws.Signaled() {
			r.signal = ws.Signal()
		}
		r.code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestExecRunsTheChosenVersionAndLeavesTheDefaultAlone(t *testing.T) {
	s := execStore(t)
	r := runDist(t, s.root, nil, t.TempDir(), "exec", "1.25.0", "--", "go", "version")
	if r.code != 0 || strings.TrimSpace(r.stdout) != "go version go1.25.0 stub/stub" {
		t.Fatalf("%+v", r)
	}
	if s.active() != "1.26.2" {
		t.Fatalf("the default is now %q", s.active())
	}
	if r.stderr != "" {
		t.Fatalf("go-dist printed %q", r.stderr)
	}
}

func TestExecNestedGoCommandsMatch(t *testing.T) {
	s := execStore(t)
	r := runDist(t, s.root, nil, t.TempDir(), "exec", "1.25.0", "--", "sh", "-c", "go version")
	if strings.TrimSpace(r.stdout) != "go version go1.25.0 stub/stub" {
		t.Fatalf("%+v", r)
	}
}

func TestExecSetsPathGorootAndToolchainOnly(t *testing.T) {
	s := execStore(t)
	// A caller's GOTOOLCHAIN or GOROOT must not survive, and unrelated variables must.
	r := runDist(t, s.root, []string{"GOTOOLCHAIN=auto", "GOROOT=/elsewhere", "EXTRA=kept"}, t.TempDir(), "exec", "1.25.0", "--", "go", "env")
	want := []string{
		"PATH=" + filepath.Join(s.versions, "1.25.0", "bin") + ":/usr/bin:/bin",
		"GOROOT=" + filepath.Join(s.versions, "1.25.0"),
		"GOTOOLCHAIN=local",
		"EXTRA=kept",
	}
	if got := strings.Split(strings.TrimSpace(r.stdout), "\n"); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("environment:\n%s\nwant:\n%s", r.stdout, strings.Join(want, "\n"))
	}
}

func TestExecTwoVersionsAtOnce(t *testing.T) {
	s := execStore(t)
	var wg sync.WaitGroup
	results := make([]ran, 2)
	for i, v := range []string{"1.25.0", "1.26.2"} {
		wg.Add(1)
		go func(i int, v string) {
			defer wg.Done()
			results[i] = runDist(t, s.root, nil, t.TempDir(), "exec", v, "--", "go", "version")
		}(i, v)
	}
	wg.Wait()
	for i, v := range []string{"1.25.0", "1.26.2"} {
		if !strings.Contains(results[i].stdout, "go"+v) {
			t.Errorf("exec %s: %+v", v, results[i])
		}
	}
	if s.active() != "1.26.2" {
		t.Fatalf("the default is now %q", s.active())
	}
}

func TestExecPassesTheCommandsOutcomeThrough(t *testing.T) {
	s := execStore(t)
	for _, code := range []int{0, 1, 2, 3, 4, 5, 6, 42} {
		r := runDist(t, s.root, nil, t.TempDir(), "exec", "1.25.0", "--", "go", "exit", fmt.Sprint(code))
		if r.code != code || r.signal != 0 || r.stderr != "" {
			t.Errorf("command exits %d: %+v", code, r)
		}
	}
	r := runDist(t, s.root, nil, t.TempDir(), "exec", "1.25.0", "--", "go", "selfkill")
	if r.signal != syscall.SIGTERM {
		t.Fatalf("a command killed by SIGTERM was observed as %+v", r)
	}
}

func TestExecKeepsTheCommandsStandardOutputClean(t *testing.T) {
	s := execStore(t)
	r := runDist(t, s.root, nil, t.TempDir(), "exec", "1.25.0", "--", "go", "stdout")
	if r.stdout != "from the command\n" {
		t.Fatalf("stdout = %q", r.stdout)
	}
}

func TestExecACommandThatCannotBeStarted(t *testing.T) {
	s := execStore(t)
	dir := t.TempDir()
	r := runDist(t, s.root, nil, dir, "exec", "1.25.0", "--", "no-such-command-here")
	if r.code != statusNotFound || !strings.Contains(r.stderr, "not found") {
		t.Errorf("not found: %+v", r)
	}
	writeFile(t, filepath.Join(dir, "plain.txt"), "not a program")
	r = runDist(t, s.root, nil, dir, "exec", "1.25.0", "--", "./plain.txt")
	if r.code != statusNotExecutable {
		t.Errorf("not executable: %+v", r)
	}
}

func TestExecRefusesACommandFoundThroughTheCurrentDirectory(t *testing.T) {
	s := execStore(t)
	dir := t.TempDir()
	execFile(t, filepath.Join(dir, "mytool"))
	r := runDist(t, s.root, []string{"PATH=/usr/bin:/bin:."}, dir, "exec", "1.25.0", "--", "mytool")
	if r.code != statusExecFailure || !strings.Contains(r.stderr, "current directory") || r.stdout != "" {
		t.Fatalf("%+v", r)
	}
}

func TestExecFailuresInGoDistAreAllStatus125(t *testing.T) {
	s := execStore(t)
	dir := t.TempDir()
	for name, args := range map[string][]string{
		"no version or command": {"exec"},
		"no separator":          {"exec", "1.25.0", "go", "version"},
		"no command":            {"exec", "1.25.0", "--"},
		"no version":            {"exec", "--", "go"},
		"unknown flag":          {"exec", "--bogus", "1.25.0", "--", "go"},
		"invalid version":       {"exec", "../x", "--", "go"},
		"version with no patch": {"exec", "1.26", "--", "go"},
		"not installed":         {"exec", "--no-install", "1.99.0", "--", "go"},
	} {
		r := runDist(t, s.root, nil, dir, args...)
		if r.code != statusExecFailure || r.stdout != "" || r.stderr == "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	// Even a command that itself exits 2 is told apart: its own 2 passes through.
	if r := runDist(t, s.root, nil, dir, "exec", "1.25.0", "--", "go", "exit", "2"); r.code != 2 {
		t.Errorf("the command's own 2: %+v", r)
	}
}

func TestExecArgumentErrorsAndNoInstallCreateNothing(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".go-dist")
	for _, args := range [][]string{
		{"exec"}, {"exec", "1.25.0"}, {"exec", "1.25.0", "go", "version"}, {"exec", "--", "go"}, {"exec", "../x", "--", "go"},
		{"exec", "--no-install", "1.25.0", "--", "go", "version"},
	} {
		r := runDist(t, root, nil, home, args...)
		if r.code != statusExecFailure {
			t.Errorf("%v: %+v", args, r)
		}
		if entries, _ := os.ReadDir(home); len(entries) != 0 {
			t.Fatalf("%v created %v", args, entries)
		}
	}
}

// --- on-demand installation, in process (the feed is in memory) ---

type execCall struct {
	path string
	argv []string
	env  []string
}

func captureExec(t *testing.T) *[]execCall {
	t.Helper()
	var calls []execCall
	old := execProcess
	execProcess = func(path string, argv []string, env []string) error {
		calls = append(calls, execCall{path, argv, env})
		return nil
	}
	t.Cleanup(func() { execProcess = old })
	return &calls
}

func useFeed(t *testing.T, src *store) {
	t.Helper()
	storeTestHook = func(s *store) {
		s.httpClient, s.releasesURL, s.downloadBase = src.httpClient, src.releasesURL, src.downloadBase
	}
	t.Cleanup(func() { storeTestHook = nil })
}

func TestExecInstallsAMissingVersionWithoutChangingTheDefault(t *testing.T) {
	src := fakeReleaseStore(t, "1.88.6", "1.88.7")
	useFeed(t, src)
	home := filepath.Join(t.TempDir(), ".go-dist")
	t.Setenv("GODIST_HOME", home)
	s, err := newStoreContext(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	mustInstall(t, s, "1.88.6") // the default
	calls := captureExec(t)
	var out, errOut bytes.Buffer
	if err := run([]string{"exec", "1.88.7", "--", "go", "version"}, &out, &errOut, "/usr/bin"); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 || !strings.Contains(errOut.String(), "installed Go 1.88.7") {
		t.Fatalf("stdout %q, stderr %q: progress belongs on standard error", out.String(), errOut.String())
	}
	if s.active() != "1.88.6" || !s.isInstalled("1.88.7") {
		t.Fatalf("default %q, installed 1.88.7: %v", s.active(), s.isInstalled("1.88.7"))
	}
	if len(*calls) != 1 || !strings.HasPrefix((*calls)[0].path, filepath.Join(home, "versions", "1.88.7", "bin")) {
		t.Fatalf("calls = %+v", *calls)
	}
}

func TestExecInstallFailuresAreStatus125(t *testing.T) {
	useFeed(t, fakeReleaseStore(t, "1.88.7"))
	t.Setenv("GODIST_HOME", filepath.Join(t.TempDir(), ".go-dist"))
	calls := captureExec(t)
	for name, version := range map[string]string{"no such release": "1.99.0"} {
		var out, errOut bytes.Buffer
		err := run([]string{"exec", version, "--", "go", "version"}, &out, &errOut, "/usr/bin")
		if exitStatus(err) != statusExecFailure || out.Len() != 0 {
			t.Errorf("%s: status %d, err %v", name, exitStatus(err), err)
		}
	}
	// A network failure while provisioning is also 125, not 4.
	src := fakeReleaseStore(t, "1.88.7")
	src.httpClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("no route") })}
	useFeed(t, src)
	var out, errOut bytes.Buffer
	err := run([]string{"exec", "1.88.7", "--", "go", "version"}, &out, &errOut, "/usr/bin")
	if exitStatus(err) != statusExecFailure || !errors.Is(err, err) || len(*calls) != 0 {
		t.Fatalf("status %d, err %v, calls %v", exitStatus(err), err, *calls)
	}
}

func TestExecSetsEachVariableExactlyOnce(t *testing.T) {
	// Duplicate entries in an environment are resolved differently by different
	// programs, so the caller's PATH, GOROOT, and GOTOOLCHAIN must be replaced.
	// env itself is the command: a shell would hide a duplicate.
	s := execStore(t)
	r := runDist(t, s.root, []string{"GOTOOLCHAIN=auto", "GOROOT=/elsewhere"}, t.TempDir(), "exec", "1.25.0", "--", "/usr/bin/env")
	for _, name := range []string{"PATH", "GOROOT", "GOTOOLCHAIN"} {
		n := 0
		for _, line := range strings.Split(r.stdout, "\n") {
			if strings.HasPrefix(line, name+"=") {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s appears %d times in the command's environment:\n%s", name, n, r.stdout)
		}
	}
}

func TestExecWithAnEmptyPathDoesNotPutTheCurrentDirectoryOnTheCommandsPath(t *testing.T) {
	s := execStore(t)
	r := runDist(t, s.root, []string{"PATH="}, t.TempDir(), "exec", "1.25.0", "--", "/usr/bin/env")
	var path string
	for _, line := range strings.Split(r.stdout, "\n") {
		if strings.HasPrefix(line, "PATH=") {
			path = strings.TrimPrefix(line, "PATH=")
		}
	}
	if want := filepath.Join(s.versions, "1.25.0", "bin"); path != want {
		t.Fatalf("PATH = %q, want exactly %q (no empty element)", path, want)
	}
}

func TestExecAProcessThatCannotBeReplacedIsStatus126(t *testing.T) {
	s := execStore(t)
	t.Setenv("GODIST_HOME", s.root)
	old := execProcess
	execProcess = func(string, []string, []string) error { return syscall.ENOEXEC }
	defer func() { execProcess = old }()
	var out, errOut bytes.Buffer
	err := run([]string{"exec", "1.25.0", "--", "go", "version"}, &out, &errOut, "/usr/bin")
	if exitStatus(err) != statusNotExecutable {
		t.Fatalf("status %d, err %v", exitStatus(err), err)
	}
}
