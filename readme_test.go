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

// compatibilitySection returns the README text under "## Behavior and
// compatibility", up to the next heading.
func compatibilitySection(t *testing.T) string {
	t.Helper()
	_, rest, ok := strings.Cut(readmeText(t), "\n## Behavior and compatibility\n")
	if !ok {
		t.Fatal("README has no Behavior and compatibility section")
	}
	section, _, _ := strings.Cut(rest, "\n## ")
	return section
}

// compatibilityBullet returns the bullet that starts with the given bold lead.
func compatibilityBullet(t *testing.T, lead string) string {
	t.Helper()
	for _, line := range strings.Split(compatibilitySection(t), "\n") {
		if strings.HasPrefix(line, "- **"+lead) {
			return line
		}
	}
	t.Fatalf("the compatibility section has no %q bullet", lead)
	return ""
}

func TestReadmeCompatibilitySectionIsLinked(t *testing.T) {
	readme := readmeText(t)
	if !strings.Contains(readme, "(#behavior-and-compatibility)") {
		t.Error("the README's link row does not link to the compatibility section")
	}
	if !strings.Contains(compatibilitySection(t), "(docs/stability.md)") {
		t.Error("the compatibility section does not link to docs/stability.md")
	}
	if _, err := os.Stat("docs/stability.md"); err != nil {
		t.Errorf("the stability policy is missing: %v", err)
	}
}

// fixHint matches the word "fix" as the hint carries it (a "fix:" line or a
// "fix" JSON key), not "prefix" or "fixed".
var fixHint = regexp.MustCompile(`(?i)\bfix\b`)

func TestReadmeStatesWhatHappensWithAMissingVersion(t *testing.T) {
	bullet := compatibilityBullet(t, "A missing version")
	for _, want := range []string{"go-dist exec", "installs it first", "--no-install", "exits 125", "go-dist use", "never installs", "exits 3", "`fix`"} {
		if !strings.Contains(bullet, want) {
			t.Errorf("the missing-version bullet does not mention %q", want)
		}
	}
	// The README promises neither command prints a fix hint; that stops being
	// true the moment one is added, so run both against a missing version.
	home := t.TempDir()
	for _, args := range [][]string{
		{"use", "1.99.0"},
		{"exec", "--no-install", "1.99.0", "--", "true"},
	} {
		r := runDist(t, home, nil, t.TempDir(), args...)
		if r.code == 0 {
			t.Errorf("%v succeeded for a version that is not installed", args)
		}
		if fixHint.MatchString(r.stdout + r.stderr) {
			t.Errorf("%v prints a fix hint, which the README says it does not:\n%s%s", args, r.stdout, r.stderr)
		}
	}
	if r := runDist(t, home, nil, t.TempDir(), "use", "1.99.0"); r.code != 3 {
		t.Errorf("use exits %d for a missing version, README says 3", r.code)
	}
	if r := runDist(t, home, nil, t.TempDir(), "exec", "--no-install", "1.99.0", "--", "true"); r.code != 125 {
		t.Errorf("exec --no-install exits %d for a missing version, README says 125", r.code)
	}
}

func TestReadmeStatesThePlatforms(t *testing.T) {
	bullet := compatibilityBullet(t, "Platforms")
	for _, want := range []string{"Linux", "macOS", "amd64", "arm64", "Windows is not supported", "not planned"} {
		if !strings.Contains(bullet, want) {
			t.Errorf("the platforms bullet does not mention %q", want)
		}
	}
}

func TestReadmeShellsMatchTheTool(t *testing.T) {
	bullet := compatibilityBullet(t, "Shells")
	installer, init, ok := strings.Cut(bullet, "`go-dist init`")
	if !ok {
		t.Fatal("the shells bullet does not separate the installer's shells from go-dist init's")
	}
	for _, shell := range []string{"zsh", "bash", "fish"} {
		if !strings.Contains(installer, shell) {
			t.Errorf("the installer part of the shells bullet does not name %s", shell)
		}
	}
	if strings.Contains(installer, "`sh`") {
		t.Error("the installer does not edit an sh startup file; the shells bullet must not say it does")
	}
	// The installer edits only these; init also supports the rest of
	// supportedShells, and each of those must be named (in backticks, since "sh"
	// is a substring of "zsh") in the init part.
	installerShells := map[string]bool{"zsh": true, "bash": true, "fish": true}
	for _, shell := range supportedShells {
		if !installerShells[shell] && !strings.Contains(init, "`"+shell+"`") {
			t.Errorf("go-dist init supports %s, which the init part of the shells bullet does not name", shell)
		}
	}
	for shell := range installerShells {
		if !isSupportedShell(shell) {
			t.Errorf("the installer edits %s's startup file, but go-dist init does not support it", shell)
		}
	}
	for _, want := range []string{"dash", "ksh", "no `go-dist` function", "nushell", "PowerShell", "not supported"} {
		if !strings.Contains(bullet, want) {
			t.Errorf("the shells bullet does not mention %q", want)
		}
	}
	// What the README says sh lacks must be what the code does.
	if code, err := shellInitCode("sh", "/b", "/e"); err != nil || strings.Contains(code, "go-dist()") || strings.Contains(code, "function go-dist") {
		t.Errorf("sh init code defines a go-dist function, or failed: %v", err)
	}
	if code, err := shellInitCode("bash", "/b", "/e"); err != nil || !strings.Contains(code, "go-dist") {
		t.Errorf("bash init code lost its go-dist function: %v", err)
	}
	// Each installer shell has a profile row in the README table.
	for _, want := range []string{"~/.zshrc", "~/.bashrc", "go-dist.fish"} {
		if !strings.Contains(readmeText(t), want) {
			t.Errorf("the install table no longer lists %s", want)
		}
	}
}

func TestReadmeStatesTheStabilityPolicy(t *testing.T) {
	bullet := compatibilityBullet(t, "Before 1.0")
	for _, want := range []string{"exit statuses", "`schema`", "MCP tool names", "BREAKING CHANGES", "(docs/stability.md)"} {
		if !strings.Contains(bullet, want) {
			t.Errorf("the stability bullet does not mention %q", want)
		}
	}
	b, err := os.ReadFile("docs/stability.md")
	if err != nil {
		t.Fatal(err)
	}
	policy := string(b)
	for _, want := range []string{"BREAKING CHANGE:", "go_dist_go", "a call that worked before now fails"} {
		if !strings.Contains(policy, want) {
			t.Errorf("docs/stability.md does not mention %q", want)
		}
	}
	// Every MCP tool the policy names must exist.
	for _, tool := range []string{"go_dist_status", "go_dist_list", "go_dist_install", "go_dist_go", "go_dist_use", "go_dist_uninstall"} {
		if !strings.Contains(policy, tool) {
			t.Errorf("docs/stability.md does not list the MCP tool %s", tool)
		}
	}
	defined := map[string]bool{}
	for _, tl := range mcpAllTools("", "") {
		defined[tl.name] = true
	}
	for _, m := range regexp.MustCompile("`(go_dist_[a-z]+)`").FindAllStringSubmatch(policy, -1) {
		if !defined[m[1]] {
			t.Errorf("the policy lists %s, which the server does not define", m[1])
		}
	}
	contributing := string(mustRead(t, "CONTRIBUTING.md"))
	for _, want := range []string{"(docs/stability.md)", "`BREAKING CHANGE:`", "compare the release pull request's changelog"} {
		if !strings.Contains(contributing, want) {
			t.Errorf("CONTRIBUTING.md does not mention %q", want)
		}
	}
}

func mustRead(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
