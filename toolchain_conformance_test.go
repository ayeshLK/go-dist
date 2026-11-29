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

// Conformance with the real go command. project.go mirrors how Go selects a
// toolchain at startup; this test runs fixture go.mod and go.work files through
// the real go with GOTOOLCHAIN=path, which never downloads and fails with
// `go: cannot find "go<version>" in PATH`, naming the toolchain it chose. That
// name (or "no switch") is compared with go-dist's selection for the same
// fixture and the same base version.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// conformanceSkipEnv is set by the job that verifies the oldest supported Go,
// where the selection rules are not expected to match the current ones.
const conformanceSkipEnv = "GODIST_SKIP_CONFORMANCE"

// skipOrFail skips the test, but fails instead when CI is set, so a missing go
// or an unreadable version cannot turn the test into a silent no-op.
func skipOrFail(t *testing.T, format string, args ...any) {
	t.Helper()
	if os.Getenv("CI") != "" {
		t.Fatalf(format, args...)
	}
	t.Skipf(format, args...)
}

// conformanceEnv is the child environment: nothing inherited, no network, no
// user configuration, and no go<version> command on PATH.
func conformanceEnv(home, emptyPath, gotoolchain, gowork string) []string {
	return []string{
		"PATH=" + emptyPath, "HOME=" + home,
		"GOTOOLCHAIN=" + gotoolchain, "GOPROXY=off", "GOFLAGS=", "GOENV=off", "GOWORK=" + gowork,
	}
}

var plainGoVersionRE = regexp.MustCompile(`^go(\d+)\.(\d+)\.(\d+)$`)

// realGo resolves the go binary once and returns it with its version, read with
// GOTOOLCHAIN=local so the ambient setting cannot make it switch or download.
func realGo(t *testing.T) (bin string, major, minor, patch int) {
	t.Helper()
	if os.Getenv(conformanceSkipEnv) == "1" {
		t.Skipf("%s=1: the selection rules are checked against the current Go only", conformanceSkipEnv)
	}
	path, err := exec.LookPath("go")
	if err != nil {
		skipOrFail(t, "no go command on PATH")
	}
	if bin, err = filepath.Abs(path); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "env", "GOVERSION")
	cmd.Env = conformanceEnv(t.TempDir(), t.TempDir(), "local", "")
	out, err := cmd.Output()
	if err != nil {
		skipOrFail(t, "cannot run %s env GOVERSION: %v", bin, err)
	}
	raw := strings.TrimSpace(string(out))
	m := plainGoVersionRE.FindStringSubmatch(raw)
	if m == nil {
		skipOrFail(t, "cannot build fixtures from the Go version %q (not a plain release)", raw)
	}
	major, _ = strconv.Atoi(m[1])
	minor, _ = strconv.Atoi(m[2])
	patch, _ = strconv.Atoi(m[3])
	if major != 1 || minor < 21 {
		skipOrFail(t, "%s has no toolchain selection to compare", raw)
	}
	return bin, major, minor, patch
}

type conformanceFixture struct {
	name        string
	files       map[string]string // path under the fixture root -> content
	cwd         string            // subdirectory to run in; "" is the root
	gowork      string            // GOWORK: "", "off", or a path relative to the root
	gotoolchain string            // GOTOOLCHAIN; "" means path
}

func (f conformanceFixture) toolchainMode() string {
	if f.gotoolchain == "" {
		return "path"
	}
	return f.gotoolchain
}

func (f conformanceFixture) goworkIn(root string) string {
	if f.gowork == "" || f.gowork == "off" {
		return f.gowork
	}
	return filepath.Join(root, f.gowork)
}

var conformanceNameRE = regexp.MustCompile(`go: cannot find "go([^"]+)" in PATH`)

// realSelection returns the toolchain the real go asks for, or "" for no switch.
func realSelection(t *testing.T, bin, root string, f conformanceFixture) string {
	t.Helper()
	cmd := exec.Command(bin, "version")
	cmd.Dir = filepath.Join(root, f.cwd)
	cmd.Env = conformanceEnv(t.TempDir(), t.TempDir(), f.toolchainMode(), f.goworkIn(root))
	out, err := cmd.CombinedOutput()
	if m := conformanceNameRE.FindStringSubmatch(string(out)); m != nil {
		if _, perr := parseVersion(m[1]); perr != nil {
			t.Fatalf("%s: %q in %q is not a version: %v", f.name, m[1], out, perr)
		}
		return m[1]
	}
	if err != nil || !strings.HasPrefix(string(out), "go version ") {
		t.Fatalf("%s: neither a switch nor a normal run (err = %v):\n%s", f.name, err, out)
	}
	return ""
}

// goDistSelection is go-dist's own selection for the same fixture, through the
// functions the CLI uses, with the same base version as the real go.
func goDistSelection(t *testing.T, root, base string, f conformanceFixture) string {
	t.Helper()
	if parseToolchainSetting(f.toolchainMode()).Warn != "" {
		return "" // GOTOOLCHAIN=local or a pinned toolchain: Go does not switch
	}
	pf, err := findProjectFile(filepath.Join(root, f.cwd), f.goworkIn(root))
	if err != nil {
		t.Fatalf("%s: go-dist found no project: %v", f.name, err)
	}
	sel := selectToolchain(pf, &baseToolchain{Version: base, Describe: "Go " + base})
	if sel.Outcome == outcomeInstall {
		return sel.Version
	}
	return ""
}

// conformanceFixtures builds the fixtures relative to the running Go's minor
// version, so each one that needs a newer toolchain does, whatever Go CI uses.
func conformanceFixtures(minor, patch int) []conformanceFixture {
	v := func(n, p int) string { return fmt.Sprintf("1.%d.%d", minor+n, p) } // n minors above the running Go
	m := func(n int) string { return fmt.Sprintf("1.%d", minor+n) }          // the same without a patch
	mod := func(lines ...string) string { return "module example.com/x\n\n" + strings.Join(lines, "\n") + "\n" }
	ws := func(goLine string, uses ...string) string {
		return goLine + "\n\nuse (\n\t" + strings.Join(uses, "\n\t") + "\n)\n"
	}
	return []conformanceFixture{
		{name: "go line one minor above, no patch", files: map[string]string{"go.mod": mod("go " + m(1))}},
		{name: "go line one minor above, with a patch", files: map[string]string{"go.mod": mod("go " + v(1, 3))}},
		{name: "toolchain line above an older go line", files: map[string]string{"go.mod": mod("go 1.21", "toolchain go"+v(1, 1))}},
		{name: "toolchain line not newer than Go", files: map[string]string{"go.mod": mod("go 1.21", "toolchain go1.21.0")}},
		{name: "toolchain line newer than a newer go line", files: map[string]string{"go.mod": mod("go "+m(1), "toolchain go"+v(2, 0))}},
		{name: "go line newer than the toolchain line", files: map[string]string{"go.mod": mod("go "+v(2, 1), "toolchain go"+v(1, 0))}},
		{name: "toolchain default stops switching", files: map[string]string{"go.mod": mod("go "+m(1), "toolchain default")}},
		{name: "a project that needs nothing", files: map[string]string{"go.mod": mod("go 1.21")}},
		{name: "go line equal to the running Go", files: map[string]string{"go.mod": mod(fmt.Sprintf("go 1.%d.%d", minor, patch))}},
		{name: "patch-less go line of the running minor", files: map[string]string{"go.mod": mod("go " + m(0))}},
		{name: "go.work replaces go.mod, workspace newer", files: map[string]string{
			"go.mod": mod("go 1.21"), "go.work": ws("go "+v(1, 2), ".")}},
		{name: "go.work replaces go.mod, module newer", files: map[string]string{
			"go.mod": mod("go " + m(1)), "go.work": ws("go 1.21", ".")}},
		{name: "GOWORK=off ignores a newer workspace", gowork: "off", files: map[string]string{
			"go.mod": mod("go 1.21"), "go.work": ws("go "+v(1, 2), ".")}},
		{name: "GOWORK names a workspace file", gowork: "ws/custom.work", files: map[string]string{
			"go.mod": mod("go 1.21"), "ws/custom.work": ws("go "+v(1, 4), "..")}},
		{name: "run from a subdirectory of a module", cwd: "sub/pkg", files: map[string]string{
			"go.mod": mod("go " + m(1)), "sub/pkg/doc.go": "package pkg\n"}},
		{name: "nested module, workspace needs nothing", cwd: "m", files: map[string]string{
			"go.work": ws("go 1.21", "./m"), "m/go.mod": mod("go " + m(1))}},
		{name: "nested module, workspace newer", cwd: "m", files: map[string]string{
			"go.work": ws("go "+v(1, 2), "./m"), "m/go.mod": mod("go 1.21")}},
		{name: "GOTOOLCHAIN=local ignores a newer go line", gotoolchain: "local", files: map[string]string{
			"go.mod": mod("go " + m(1))}},
	}
}

func TestSelectionMatchesTheRealGoCommand(t *testing.T) {
	bin, major, minor, patch := realGo(t)
	base := fmt.Sprintf("%d.%d.%d", major, minor, patch)
	switched, stayed := 0, 0
	for _, f := range conformanceFixtures(minor, patch) {
		root := t.TempDir()
		for name, content := range f.files {
			p := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0644); err != nil {
				t.Fatal(err)
			}
		}
		if f.cwd != "" {
			if err := os.MkdirAll(filepath.Join(root, f.cwd), 0755); err != nil {
				t.Fatal(err)
			}
		}
		real := realSelection(t, bin, root, f)
		ours := goDistSelection(t, root, base, f)
		if real != ours {
			var files []string
			for name, content := range f.files {
				files = append(files, "--- "+name+"\n"+content)
			}
			sort.Strings(files)
			t.Errorf("%s (running Go %s, GOTOOLCHAIN=%s, GOWORK=%q, cwd=%q):\n  real go selects %q\n  go-dist selects %q\n%s",
				f.name, base, f.toolchainMode(), f.gowork, f.cwd, real, ours, strings.Join(files, "\n"))
		}
		if real == "" {
			stayed++
		} else {
			switched++
		}
	}
	// A harness that never saw a switch (or never saw a non-switch) proves nothing.
	if switched < 5 || stayed < 5 {
		t.Errorf("the fixtures exercised %d switches and %d non-switches; the harness is not observing Go's selection", switched, stayed)
	}
}
