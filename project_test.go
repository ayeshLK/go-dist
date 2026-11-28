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
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoVersionOrdering(t *testing.T) {
	// Each list is in strictly increasing order.
	chains := [][]string{
		{"1.21", "1.21rc1", "1.21rc2", "1.21.0", "1.21.1", "1.21.10"},
		{"1.21beta1", "1.21rc1"},
		{"1.9.2", "1.27.4"}, // numeric, not text, order
		{"1.27.4", "1.28rc1", "1.28.0"},
		{"1.9", "1.10"},
		{"go1.21.0", "go1.22"},
	}
	for _, chain := range chains {
		for i := 0; i+1 < len(chain); i++ {
			a, okA := parseGoVersionOrdered(chain[i])
			b, okB := parseGoVersionOrdered(chain[i+1])
			if !okA || !okB {
				t.Fatalf("parse failed: %q %v, %q %v", chain[i], okA, chain[i+1], okB)
			}
			if compareGoVersions(a, b) >= 0 || compareGoVersions(b, a) <= 0 {
				t.Errorf("%s should sort before %s", chain[i], chain[i+1])
			}
		}
	}
	for _, same := range []string{"1.27.4", "go1.27.4", "1.28rc1"} {
		v, _ := parseGoVersionOrdered(same)
		if compareGoVersions(v, v) != 0 {
			t.Errorf("%s should equal itself", same)
		}
	}
}

func TestParseGoVersionOrderedRejects(t *testing.T) {
	for _, bad := range []string{"", "go", "1.x", "1.21.0.1", "1.21.0rc1", "1.21-rc1", "default", "local", "1..2"} {
		if _, ok := parseGoVersionOrdered(bad); ok {
			t.Errorf("%q should not parse", bad)
		}
	}
}

func TestNewerGoVersion(t *testing.T) {
	if !newerGoVersion("1.28rc1", "1.27.4") || newerGoVersion("1.27.4", "1.28rc1") || newerGoVersion("1.27.4", "1.27.4") {
		t.Fatal("unexpected ordering")
	}
	if newerGoVersion("garbage", "1.27.4") || newerGoVersion("1.28.0", "garbage") {
		t.Fatal("unparseable versions are never newer")
	}
}

func TestGoLineToolchain(t *testing.T) {
	cases := map[string]string{
		"1.28":    "1.28.0",
		"1.28.2":  "1.28.2",
		"1.28rc1": "1.28rc1",
		"go1.28":  "1.28.0",
		"1.21":    "1.21.0",
	}
	for in, want := range cases {
		if got, ok := goLineToolchain(in); !ok || got != want {
			t.Errorf("goLineToolchain(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if _, ok := goLineToolchain("nope"); ok {
		t.Error("unparseable go line must fail")
	}
}

func writeFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestScanDirectives(t *testing.T) {
	cases := []struct {
		name, content, wantGo, wantToolchain string
	}{
		{"both lines", "module x\n\ngo 1.25.0\ntoolchain go1.26.2\n", "1.25.0", "go1.26.2"},
		{"go only", "module x\n\ngo 1.21\n", "1.21", ""},
		{"neither", "module x\n", "", ""},
		{"comments", "module x // go 9.9\n// go 8.8\ngo 1.22 // minimum\ntoolchain go1.23.1 // suggested\n", "1.22", "go1.23.1"},
		{"quoted", "module x\ngo \"1.22\"\ntoolchain \"go1.23.1\"\n", "1.22", "go1.23.1"},
		{"toolchain default", "module x\ngo 1.28\ntoolchain default\n", "1.28", "default"},
		{"windows line endings", "module x\r\ngo 1.22\r\ntoolchain go1.23.1\r\n", "1.22", "go1.23.1"},
		{"require block is not a directive", "module x\ngo 1.22\nrequire (\n\tgo.example.com/foo v1.0.0\n)\n", "1.22", ""},
		{"go.work style", "go 1.30.1\n\nuse ./m\n", "1.30.1", ""},
	}
	for _, c := range cases {
		path := writeFile(t, filepath.Join(t.TempDir(), "go.mod"), c.content)
		pf, err := scanDirectives(path)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if pf.Go != c.wantGo || pf.Toolchain != c.wantToolchain || pf.Name != "go.mod" || !filepath.IsAbs(pf.Path) {
			t.Errorf("%s: got %+v, want go=%q toolchain=%q", c.name, pf, c.wantGo, c.wantToolchain)
		}
	}
}

func TestScanDirectivesRejectsWhatGoRejects(t *testing.T) {
	cases := map[string]string{
		"toolchain local": "module x\ngo 1.21\ntoolchain local\n",
		"toolchain junk":  "module x\ngo 1.21\ntoolchain notgo\n",
		"bad go version":  "module x\ngo one\n",
		"toolchain no go": "module x\ntoolchain 1.26.2\n",
	}
	for name, content := range cases {
		path := writeFile(t, filepath.Join(t.TempDir(), "go.mod"), content)
		_, err := scanDirectives(path)
		if err == nil || !strings.Contains(err.Error(), "invalid") {
			t.Errorf("%s: err = %v, want an invalid-value error", name, err)
		}
	}
	if _, err := scanDirectives(filepath.Join(t.TempDir(), "missing", "go.mod")); err == nil {
		t.Error("a missing file must fail")
	}
	// The error for toolchain local matches Go's wording.
	path := writeFile(t, filepath.Join(t.TempDir(), "go.mod"), "module x\ngo 1.21\ntoolchain local\n")
	if _, err := scanDirectives(path); err == nil || !strings.Contains(err.Error(), `invalid toolchain "local" in `) {
		t.Errorf("err = %v", err)
	}
}

func TestFindProjectFile(t *testing.T) {
	root := t.TempDir()
	mod := writeFile(t, filepath.Join(root, "app", "go.mod"), "module app\n\ngo 1.21\n")
	nested := filepath.Join(root, "app", "internal", "deep")
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatal(err)
	}
	canon := func(p string) string {
		r, err := filepath.EvalSymlinks(p)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	// From a subdirectory, the nearest go.mod is found.
	pf, err := findProjectFile(nested, "")
	if err != nil || canon(pf.Path) != canon(mod) || pf.Name != "go.mod" {
		t.Fatalf("got %+v, %v", pf, err)
	}

	// A go.work file above the module replaces go.mod entirely.
	work := writeFile(t, filepath.Join(root, "go.work"), "go 1.30.1\n\nuse ./app\n")
	pf, err = findProjectFile(nested, "")
	if err != nil || canon(pf.Path) != canon(work) || pf.Name != "go.work" || pf.Go != "1.30.1" {
		t.Fatalf("workspace not preferred: %+v, %v", pf, err)
	}
	if pf, err = findProjectFile(nested, "auto"); err != nil || pf.Name != "go.work" {
		t.Fatalf("GOWORK=auto: %+v, %v", pf, err)
	}

	// GOWORK=off ignores the workspace.
	pf, err = findProjectFile(nested, "off")
	if err != nil || pf.Name != "go.mod" || pf.Go != "1.21" {
		t.Fatalf("GOWORK=off: %+v, %v", pf, err)
	}

	// GOWORK=<path> names the workspace file.
	other := writeFile(t, filepath.Join(t.TempDir(), "custom.work"), "go 1.29.0\n")
	pf, err = findProjectFile(nested, other)
	if err != nil || pf.Go != "1.29.0" {
		t.Fatalf("GOWORK=<path>: %+v, %v", pf, err)
	}
}

func TestFindProjectFileOutsideAnyProject(t *testing.T) {
	if _, err := findProjectFile(t.TempDir(), ""); err != errNoProject {
		t.Fatalf("err = %v, want errNoProject", err)
	}
	// With GOWORK=off a workspace alone is not a project either.
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.work"), "go 1.30.1\n")
	if _, err := findProjectFile(root, "off"); err != errNoProject {
		t.Fatalf("err = %v, want errNoProject", err)
	}
}

// TestSelectToolchain reproduces the behavior observed from Go 1.27.4 with
// GOTOOLCHAIN=path (the toolchain Go asked for), with the default at 1.27.4.
func TestSelectToolchain(t *testing.T) {
	base := &baseToolchain{Version: "1.27.4", Describe: "Go 1.27.4 (go-dist default)"}
	cases := []struct {
		name      string
		goLine    string
		toolchain string
		want      outcomeKind
		version   string
		source    string
	}{
		{"go 1.28", "1.28", "", outcomeInstall, "1.28.0", "go line"},
		{"go 1.28.2", "1.28.2", "", outcomeInstall, "1.28.2", "go line"},
		{"go 1.28rc1", "1.28rc1", "", outcomeInstall, "1.28rc1", "go line"},
		{"toolchain line used literally", "1.21", "go1.28.2", outcomeInstall, "1.28.2", "toolchain line"},
		{"two-component toolchain line is literal", "1.21", "go1.28", outcomeInstall, "1.28", "toolchain line"},
		{"toolchain older than the default is ignored", "1.21", "go1.22.0", outcomeSatisfied, "", ""},
		{"go line newer, toolchain older than the default", "1.30.1", "go1.22.0", outcomeInstall, "1.30.1", "go line"},
		{"toolchain between the default and the go line", "1.30.1", "go1.29.0", outcomeInstall, "1.30.1", "go line"},
		{"toolchain newer than the go line", "1.29.0", "go1.30.1", outcomeInstall, "1.30.1", "toolchain line"},
		{"toolchain equal to the go line", "1.28.2", "go1.28.2", outcomeInstall, "1.28.2", "toolchain line"},
		{"toolchain default, go line newer", "1.28", "default", outcomeSwitchingOff, "1.28.0", "go line"},
		{"toolchain default, go line not newer", "1.21", "default", outcomeSatisfied, "", ""},
		{"go line older than the default", "1.25.0", "", outcomeSatisfied, "", ""},
		{"go line equal to the default", "1.27.4", "", outcomeSatisfied, "", ""},
		{"no directives", "", "", outcomeSatisfied, "", ""},
		{"prerelease older than the default patch", "1.27rc1", "", outcomeSatisfied, "", ""},
	}
	for _, c := range cases {
		sel := selectToolchain(projectFile{Name: "go.mod", Path: "/p/go.mod", Go: c.goLine, Toolchain: c.toolchain}, base)
		if sel.Outcome != c.want || sel.Version != c.version || (c.source != "" && !strings.HasPrefix(sel.Source, c.source)) {
			t.Errorf("%s: got %+v, want outcome %d version %q source %q", c.name, sel, c.want, c.version, c.source)
		}
		if sel.Outcome == outcomeSatisfied && sel.Reason == "" {
			t.Errorf("%s: a satisfied project must say why", c.name)
		}
	}
}

func TestSelectToolchainWithoutABase(t *testing.T) {
	// Nothing to compare with: any named requirement applies.
	sel := selectToolchain(projectFile{Go: "1.21"}, nil)
	if sel.Outcome != outcomeInstall || sel.Version != "1.21.0" {
		t.Fatalf("got %+v", sel)
	}
	sel = selectToolchain(projectFile{Go: "1.21", Toolchain: "go1.26.2"}, nil)
	if sel.Outcome != outcomeInstall || sel.Version != "1.26.2" {
		t.Fatalf("got %+v", sel)
	}
	// toolchain default with nothing to compare with cannot be shown to conflict.
	if sel = selectToolchain(projectFile{Go: "1.28", Toolchain: "default"}, nil); sel.Outcome != outcomeSatisfied {
		t.Fatalf("got %+v", sel)
	}
	if sel = selectToolchain(projectFile{}, nil); sel.Outcome != outcomeSatisfied {
		t.Fatalf("got %+v", sel)
	}
}

func TestParseToolchainSetting(t *testing.T) {
	cases := []struct {
		value    string
		wantWarn bool
		wantBase string
	}{
		{"", false, ""},
		{"auto", false, ""},
		{"path", false, ""},
		{"local+auto", false, ""},
		{"local+path", false, ""},
		{"local", true, ""},
		{"go1.29.1", true, ""},
		{"go1.28rc1", true, ""},
		{"go1.22.0+path", false, "1.22.0"},
		{"go1.29.1+auto", false, "1.29.1"},
		{"go1.22+path", false, "1.22"},
		{"go1.22.0+bogus", false, ""},
		{"nonsense", false, ""},
		{"gonope+path", false, ""},
	}
	for _, c := range cases {
		got := parseToolchainSetting(c.value)
		if (got.Warn != "") != c.wantWarn || got.Base != c.wantBase || got.Value != c.value {
			t.Errorf("parseToolchainSetting(%q) = %+v; want warn=%v base=%q", c.value, got, c.wantWarn, c.wantBase)
		}
	}
}

// stubGoOnPath makes goVersionOnPath report the given version (or none).
func stubGoOnPath(t *testing.T, version string, found bool) {
	t.Helper()
	old := goVersionOnPath
	goVersionOnPath = func() (string, bool) { return version, found }
	t.Cleanup(func() { goVersionOnPath = old })
}

func TestToolchainBaseOrder(t *testing.T) {
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(s.versions, "1.25.0", "bin"), 0755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(s.versions, "1.25.0", "bin", "go"), "stub")
	stubGoOnPath(t, "1.27.4", true)

	// 1. A named starting toolchain wins over everything.
	b := s.toolchainBase(parseToolchainSetting("go1.22.0+path"))
	if b == nil || b.Version != "1.22.0" || !strings.Contains(b.Describe, "GOTOOLCHAIN=go1.22.0+path") {
		t.Fatalf("named base: %+v", b)
	}
	// 2. Then the go-dist default.
	if err := s.use("1.25.0"); err != nil {
		t.Fatal(err)
	}
	b = s.toolchainBase(parseToolchainSetting(""))
	if b == nil || b.Version != "1.25.0" || !strings.Contains(b.Describe, "go-dist default") {
		t.Fatalf("default base: %+v", b)
	}
	// 3. Then the go on PATH, when there is no usable default.
	if err := os.Remove(s.activePath()); err != nil {
		t.Fatal(err)
	}
	b = s.toolchainBase(parseToolchainSetting(""))
	if b == nil || b.Version != "1.27.4" || !strings.Contains(b.Describe, "found on PATH") {
		t.Fatalf("PATH base: %+v", b)
	}
	// 4. A dangling default is not a default.
	if err := os.Symlink(filepath.Join(s.versions, "1.0.0"), s.activePath()); err != nil {
		t.Fatal(err)
	}
	if b = s.toolchainBase(parseToolchainSetting("")); b == nil || b.Version != "1.27.4" {
		t.Fatalf("dangling default base: %+v", b)
	}
	// 5. Nothing at all.
	stubGoOnPath(t, "", false)
	if b = s.toolchainBase(parseToolchainSetting("")); b != nil {
		t.Fatalf("expected no base, got %+v", b)
	}
}

func TestGoVersionOnPathAsksWithGOTOOLCHAINLocal(t *testing.T) {
	// A stub go that prints its GOTOOLCHAIN, proving the question cannot switch toolchains.
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go"), "#!/bin/sh\n[ \"$1 $2\" = \"env GOVERSION\" ] || exit 2\n[ \"$GOTOOLCHAIN\" = local ] || exit 3\necho go1.25.7\n")
	if err := os.Chmod(filepath.Join(dir, "go"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if v, ok := goVersionOnPath(); !ok || v != "1.25.7" {
		t.Fatalf("goVersionOnPath = %q, %v", v, ok)
	}
	// A go that fails, prints junk, or is absent yields no base.
	writeFile(t, filepath.Join(dir, "go"), "#!/bin/sh\necho devel +abc123\n")
	os.Chmod(filepath.Join(dir, "go"), 0755)
	if _, ok := goVersionOnPath(); ok {
		t.Fatal("junk output must not yield a version")
	}
	t.Setenv("PATH", t.TempDir())
	if _, ok := goVersionOnPath(); ok {
		t.Fatal("no go on PATH must yield no version")
	}
}
