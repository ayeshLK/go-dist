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
	"regexp"
	"strings"
	"testing"
)

// The README stays short by deferring detail to `go-dist help`, so it must not
// name a command or an environment variable that nothing documents.

func readmeText(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// quickStartCommands returns the go-dist commands in the fenced block under the
// "## Quick start" heading.
func quickStartCommands(t *testing.T, readme string) []string {
	t.Helper()
	_, rest, ok := strings.Cut(readme, "\n## Quick start\n")
	if !ok {
		t.Fatal("README has no Quick start section")
	}
	_, rest, ok = strings.Cut(rest, "```sh\n")
	if !ok {
		t.Fatal("the Quick start section has no sh block")
	}
	block, _, ok := strings.Cut(rest, "```")
	if !ok {
		t.Fatal("the Quick start block is not closed")
	}
	var cmds []string
	for _, line := range strings.Split(block, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "go-dist" {
			cmds = append(cmds, fields[1])
		}
	}
	return cmds
}

func TestReadmeQuickStartCommandsHaveHelpPages(t *testing.T) {
	cmds := quickStartCommands(t, readmeText(t))
	if len(cmds) < 4 {
		t.Fatalf("the quick start shows %d commands: %v", len(cmds), cmds)
	}
	for _, c := range cmds {
		if findHelpTopic(c) == nil {
			t.Errorf("the README quick start uses %q, which is not a command with a help page", c)
		}
	}
}

var envName = regexp.MustCompile("`(GODIST_[A-Z_]+)")

func TestReadmeEnvironmentVariablesAreDocumented(t *testing.T) {
	readme := readmeText(t)
	var help strings.Builder
	printHelp(&help)
	scripts := ""
	for _, f := range []string{"scripts/install.sh", "scripts/uninstall.sh"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		scripts += string(b)
	}
	names := map[string]bool{}
	for _, m := range envName.FindAllStringSubmatch(readme, -1) {
		names[m[1]] = true
	}
	if len(names) == 0 {
		t.Fatal("the README names no GODIST_ variables; this test would pass for nothing")
	}
	for name := range names {
		if !strings.Contains(help.String(), name) && !strings.Contains(scripts, name) {
			t.Errorf("the README names %s, which neither `go-dist help` nor the installer scripts document", name)
		}
	}
	// The variable the CLI itself reads must be in its help.
	if !names["GODIST_HOME"] || !strings.Contains(help.String(), "GODIST_HOME") {
		t.Error("GODIST_HOME must be named by the README and documented by go-dist help")
	}
}
