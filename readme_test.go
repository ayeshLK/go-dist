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

// agentCommands returns the go-dist commands in the fenced blocks under the
// "## For agents" heading.
func agentCommands(t *testing.T, readme string) []string {
	t.Helper()
	_, rest, ok := strings.Cut(readme, "\n## For agents\n")
	if !ok {
		t.Fatal("README has no For agents section")
	}
	section, _, _ := strings.Cut(rest, "\n## ")
	var cmds []string
	inBlock := false
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "```") {
			inBlock = !inBlock
			continue
		}
		if fields := strings.Fields(line); inBlock && len(fields) >= 2 && fields[0] == "go-dist" {
			cmds = append(cmds, fields[1])
		}
	}
	return cmds
}

func TestReadmeAgentCommandsHaveHelpPages(t *testing.T) {
	cmds := agentCommands(t, readmeText(t))
	if len(cmds) < 2 {
		t.Fatalf("the For agents section shows %d commands: %v", len(cmds), cmds)
	}
	for _, c := range cmds {
		if findHelpTopic(c) == nil {
			t.Errorf("the README For agents section uses %q, which is not a command with a help page", c)
		}
	}
}

func TestAgentsDocumentsTheExitStatusesTheHelpDocuments(t *testing.T) {
	b, err := os.ReadFile("AGENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	agents := string(b)
	var help strings.Builder
	printHelp(&help)
	for _, code := range []int{statusFailure, statusUsage, statusNotInstalled, statusUnavailable, statusProblem, statusNoRelease} {
		row := fmt.Sprintf("| %d |", code)
		if !strings.Contains(agents, row) {
			t.Errorf("AGENTS.md does not document exit status %d", code)
		}
		if !strings.Contains(help.String(), fmt.Sprintf("%d ", code)) {
			t.Errorf("the top-level help does not document exit status %d", code)
		}
	}
	for _, code := range []int{statusExecFailure, statusNotExecutable, statusNotFound} {
		if !strings.Contains(agents, fmt.Sprint(code)) {
			t.Errorf("AGENTS.md does not document exec status %d", code)
		}
	}
	for _, want := range []string{`"schema": 1`, "--for exec", "go-dist exec", "uninstall"} {
		if !strings.Contains(agents, want) {
			t.Errorf("AGENTS.md lacks %q", want)
		}
	}
	if !strings.Contains(agents, fmt.Sprintf(`"schema": %d`, jsonSchema)) {
		t.Errorf("AGENTS.md names a different JSON schema number than the code (%d)", jsonSchema)
	}
}

func TestAgentsNamesExactlyTheToolsTheServerCanOffer(t *testing.T) {
	b, err := os.ReadFile("AGENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	agents := string(b)
	found := map[string]bool{}
	for _, m := range regexp.MustCompile("`(go_dist_[a-z_]+)`").FindAllStringSubmatch(agents, -1) {
		found[m[1]] = true
	}
	offered := map[string]bool{}
	for _, tool := range mcpAllTools("/usr/bin", "") {
		offered[tool.name] = true
		if !found[tool.name] {
			t.Errorf("AGENTS.md does not mention the tool %s", tool.name)
		}
	}
	for name := range found {
		if !offered[name] {
			t.Errorf("AGENTS.md names %s, which the server does not offer", name)
		}
	}
	for _, want := range []string{"not a sandbox", "Do not auto-approve", "whole environment", "credentials", "code execution as you", "--enable go", "--execution-root", "refuses to start", "roots", "go test", "SIGKILL", "macOS", "--enable use,uninstall", `["mcp"]`, "2026-07-28", "2025-11-25"} {
		if !strings.Contains(agents, want) {
			t.Errorf("AGENTS.md lacks %q", want)
		}
	}
}

// go_dist_go is restricted but not a sandbox: go test runs the project's code
// with the server's whole environment. The README is where a reader decides
// whether to wire the MCP server up, so it has to say how to enable the tool,
// what bounds it, what it still cannot stop, and not to auto-approve it, not
// just point at AGENTS.md.
func TestReadmeWarnsWhatGoDistGoStillCannotStop(t *testing.T) {
	_, rest, ok := strings.Cut(readmeText(t), "\n## For agents\n")
	if !ok {
		t.Fatal("README has no For agents section")
	}
	section, _, _ := strings.Cut(rest, "\n## ")
	for _, want := range []string{"go_dist_go", "--enable go", "--execution-root", "not a sandbox", "go test", "credentials", "auto-approve"} {
		if !strings.Contains(section, want) {
			t.Errorf("the README For agents section does not mention %q; it must say how go_dist_go is enabled and what it still cannot stop", want)
		}
	}
}

// The README points at the project site, and the address must be the one the
// site declares as its own, so the two cannot drift apart.
func TestReadmeLinksToTheSite(t *testing.T) {
	home, err := os.ReadFile("site/index.html")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`<link rel="canonical" href="([^"]+)">`).FindSubmatch(home)
	if m == nil {
		t.Fatal("site/index.html declares no canonical address")
	}
	if want := "](" + string(m[1]) + ")"; !strings.Contains(readmeText(t), want) {
		t.Errorf("the README does not link to the site's canonical address %s", m[1])
	}
}
