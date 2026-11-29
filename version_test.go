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
	"strings"
	"testing"
)

func TestVersionCommand(t *testing.T) {
	old := cliVersion
	defer func() { cliVersion = old }()

	cliVersion = "0.1.0"
	var out, errOut bytes.Buffer
	if err := run([]string{"version"}, &out, &errOut, "/bin"); err != nil {
		t.Fatal(err)
	}
	if out.String() != "go-dist 0.1.0\n" {
		t.Fatalf("release output = %q", out.String())
	}
}

func TestVersionDefaultsToDev(t *testing.T) {
	if cliVersion != "0.0.0-dev" {
		t.Fatalf("default version = %q", cliVersion)
	}
	var out, errOut bytes.Buffer
	if err := run([]string{"version"}, &out, &errOut, "/bin"); err != nil {
		t.Fatal(err)
	}
	if out.String() != "go-dist 0.0.0-dev\n" {
		t.Fatalf("dev output = %q", out.String())
	}
}

func TestVersionRejectsArguments(t *testing.T) {
	var out, errOut bytes.Buffer
	err := run([]string{"version", "extra"}, &out, &errOut, "/bin")
	if err == nil || !strings.Contains(err.Error(), "usage: go-dist version") {
		t.Fatalf("err = %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected output %q", out.String())
	}
}

func TestVersionHasNoSideEffects(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GODIST_HOME", "") // an empty value counts as unset
	var out, errOut bytes.Buffer
	if err := run([]string{"version"}, &out, &errOut, "/bin"); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("version created files in HOME: %v", entries)
	}
}
