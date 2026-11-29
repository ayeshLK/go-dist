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
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsVersionName(t *testing.T) {
	for _, name := range []string{"1.0", "1.9.2rc2", "1.20rc3", "1.21.0", "1.27rc1", "1.26.2", "1.25.0", "1.99.0"} {
		if !isVersionName(name) {
			t.Errorf("%q should have the form of a version", name)
		}
	}
	for _, name := range []string{"weird", "1", "go1.25.0", " 1.25.0", "1.26", "latest", "", "zeta", "1.25.0.1", "go1"} {
		if isVersionName(name) {
			t.Errorf("%q should be a stray", name)
		}
	}
}

func TestEveryRealHistoricalNameIsListedAndTheOldGo1IsAStray(t *testing.T) {
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real := []string{"1.0", "1.9.2rc2", "1.20rc3", "1.21.0", "1.27rc1", "1.26.2"}
	stubVersions(t, s, append([]string{"1"}, real...)...) // 1 is the 2012 go1, deliberately invalid
	names, err := s.installedNames()
	if err != nil || len(names) != len(real) {
		t.Fatalf("listed %v, %v; want %d real versions", names, err, len(real))
	}
	for _, n := range names {
		if n == "1" {
			t.Error("the 2012 go1 is an expected stray")
		}
	}
}

func TestAHandMadeVersionNamedDirectoryIsStillListedBecauseTheFilterIsSyntactic(t *testing.T) {
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stubVersions(t, s, "1.99.0")
	if names, _ := s.installedNames(); len(names) != 1 || names[0] != "1.99.0" {
		t.Fatalf("listed %v: go-dist checks how a directory is named, not what is in it", names)
	}
}

func TestStrayDirectoriesAreIgnoredEverywhere(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.26.2")
	stubVersions(t, s, "weird", "go1.25.0", "zeta")
	writeFile(t, filepath.Join(s.root, homeMarker), homeMarkerLine+"\n")
	t.Setenv("GODIST_HOME", s.root)
	t.Setenv(initEnv, "1")
	t.Setenv("GOWORK", "")
	t.Setenv("HOME", t.TempDir())

	// list, text and JSON
	var out, errOut bytes.Buffer
	if err := listCommandOpts(s, true, false, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	for _, stray := range []string{"weird", "zeta", "go1.25.0"} {
		if strings.Contains(out.String(), stray) {
			t.Errorf("list shows the stray %q:\n%s", stray, out.String())
		}
	}
	out.Reset()
	if err := listCommandOpts(s, true, true, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	var got listJSON
	decodeOnly(t, out.String(), &got)
	if strings.Join(got.Installed, " ") != "1.26.2" {
		t.Errorf("list --json installed = %v", got.Installed)
	}

	// status
	st, err := buildStatus(s, "/usr/bin", t.TempDir(), projectEnv{}, false)
	if err != nil || strings.Join(st.Installed, " ") != "1.26.2" {
		t.Errorf("status installed = %v, %v", st.Installed, err)
	}

	// uninstall refuses a stray and leaves it
	for _, name := range []string{"weird", "zeta", "go1.25.0"} {
		var o, e bytes.Buffer
		err := run([]string{"uninstall", name}, &o, &e, "/usr/bin")
		if name == "go1.25.0" { // the go prefix is cleaned to a version that is simply not installed
			if err != nil || !strings.Contains(e.String(), "is not installed") {
				t.Errorf("uninstall %s: err %v, stderr %q", name, err, e.String())
			}
		} else if exitStatus(err) != statusUsage || !strings.Contains(err.Error(), "invalid Go version") {
			t.Errorf("uninstall %s: err = %v", name, err)
		}
		if !exists(filepath.Join(s.versions, name)) {
			t.Errorf("uninstall %s removed the directory", name)
		}
	}

	// exec refuses a stray as an invalid argument, before looking at the disk
	var o, e bytes.Buffer
	err = run([]string{"exec", "weird", "--", "true"}, &o, &e, "/usr/bin")
	if exitStatus(err) != statusExecFailure || !strings.Contains(err.Error(), "invalid Go version") {
		t.Errorf("exec weird: status %d, err %v", exitStatus(err), err)
	}
}

func TestAStrayIsNeverTheFallbackDefaultAndDoesNotCountAsRemaining(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.26.2")
	stubVersions(t, s, "weird")
	res, err := s.uninstall("1.26.2")
	if err != nil || res.NewDefault != "" || s.active() != "" {
		t.Fatalf("result %+v, err %v, active %q", res, err, s.active())
	}
	if names, _ := s.installedNames(); len(names) != 0 {
		t.Fatalf("strays counted as installed: %v", names)
	}
	if !exists(filepath.Join(s.versions, "weird")) {
		t.Fatal("the stray was removed")
	}
}

func TestHiddenDirectoriesAndDirectoriesWithoutAGoStayExcluded(t *testing.T) {
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stubVersions(t, s, "1.25.0")
	if err := os.MkdirAll(filepath.Join(s.versions, ".install-1"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(s.versions, "1.24.0"), 0755); err != nil { // no bin/go
		t.Fatal(err)
	}
	if names, _ := s.installedNames(); len(names) != 1 || names[0] != "1.25.0" {
		t.Fatalf("listed %v", names)
	}
}
