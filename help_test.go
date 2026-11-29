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

func runHelp(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err = run(args, &out, &errOut, "/usr/bin")
	return out.String(), errOut.String(), err
}

func TestTopLevelHelpListsEveryCommandAndTheEnvironment(t *testing.T) {
	for _, args := range [][]string{{}, {"help"}, {"--help"}, {"-h"}} {
		out, errOut, err := runHelp(t, args...)
		if err != nil || errOut != "" {
			t.Fatalf("run(%v): err = %v, stderr = %q", args, err, errOut)
		}
		for _, topic := range helpTopics {
			if !strings.Contains(out, "  "+topic.usage) {
				t.Errorf("run(%v): help does not list %q:\n%s", args, topic.usage, out)
			}
		}
		for _, want := range []string{"Environment:\n  GODIST_HOME", "go-dist help <command>", "go-dist help init"} {
			if !strings.Contains(out, want) {
				t.Errorf("run(%v): help does not mention %q", args, want)
			}
		}
		if strings.Contains(out, "Add its bin directory") {
			t.Errorf("run(%v): help still tells the user to edit PATH by hand", args)
		}
	}
}

func TestTheCommandListMatchesTheDispatcher(t *testing.T) {
	// Every command the CLI dispatches has a help topic, and every topic is a
	// command the CLI accepts (help is answered before dispatch).
	for _, name := range []string{"install", "list", "uninstall", "use", "version", "init", "status", "exec", "mcp", "help"} {
		if findHelpTopic(name) == nil {
			t.Errorf("command %q has no help topic", name)
		}
	}
	if len(helpTopics) != 10 {
		t.Errorf("%d help topics; a new command needs a dispatcher case and a test here", len(helpTopics))
	}
}

func TestEveryCommandHasAWellFormedPage(t *testing.T) {
	for _, topic := range helpTopics {
		out, errOut, err := runHelp(t, "help", topic.name)
		if err != nil || errOut != "" {
			t.Fatalf("help %s: err = %v, stderr = %q", topic.name, err, errOut)
		}
		if !strings.HasPrefix(out, "go-dist "+topic.name+": ") {
			t.Errorf("help %s: page does not start with the command and its summary:\n%s", topic.name, out)
		}
		for _, part := range []string{"Usage:\n  go-dist ", "Example:\n  "} {
			if !strings.Contains(out, part) {
				t.Errorf("help %s: page lacks %q", topic.name, part)
			}
		}
		if topic.name != "version" && topic.name != "help" && !strings.Contains(out, "Notes:") {
			t.Errorf("help %s: page lacks Notes", topic.name)
		}
		for _, line := range strings.Split(out, "\n") {
			if len(line) > 80 {
				t.Errorf("help %s: line over 80 columns (%d): %q", topic.name, len(line), line)
			}
		}
		if strings.Contains(out, "\t") {
			t.Errorf("help %s: page contains a tab", topic.name)
		}
	}
}

func TestTopLevelHelpFitsEightyColumns(t *testing.T) {
	out, _, _ := runHelp(t, "--help")
	for _, line := range strings.Split(out, "\n") {
		if len(line) > 80 {
			t.Errorf("line over 80 columns (%d): %q", len(line), line)
		}
	}
}

func TestHelpFlagAfterACommandPrintsItsPage(t *testing.T) {
	want, _, _ := runHelp(t, "help", "use")
	for _, args := range [][]string{{"use", "--help"}, {"use", "-h"}, {"use", "1.25.0", "--help"}} {
		out, errOut, err := runHelp(t, args...)
		if err != nil || errOut != "" || out != want {
			t.Errorf("run(%v): err = %v, stderr = %q, page differs from help use: %v", args, err, errOut, out != want)
		}
	}
	for _, args := range [][]string{{"install", "-h"}, {"list", "--help"}, {"init", "--help"}, {"version", "-h"}} {
		out, _, err := runHelp(t, args...)
		if err != nil || !strings.HasPrefix(out, "go-dist "+args[0]+": ") {
			t.Errorf("run(%v): err = %v, out = %q", args, err, out)
		}
	}
}

func TestHelpFlagDoesNotRunTheCommand(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	t.Setenv("GODIST_HOME", s.root)
	for _, args := range [][]string{{"uninstall", "1.25.0", "--help"}, {"use", "1.25.0", "-h"}} {
		if _, _, err := runHelp(t, args...); err != nil {
			t.Fatalf("run(%v): %v", args, err)
		}
	}
	if _, err := os.Stat(filepath.Join(s.versions, "1.25.0")); err != nil {
		t.Errorf("uninstall --help removed the version: %v", err)
	}
	if active := s.active(); active != "1.26.2" {
		t.Errorf("use --help changed the default to %q", active)
	}
}

func TestOnlyTheExactHelpFlagsAreHelp(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GODIST_HOME", "")
	for _, args := range [][]string{{"use", "--helpful"}, {"use", "--h"}, {"uninstall", "--HELP"}} {
		out, _, err := runHelp(t, args...)
		if strings.HasPrefix(out, "go-dist ") || err == nil {
			t.Errorf("run(%v) was treated as help: out = %q, err = %v", args, out, err)
		}
	}
}

func TestUnknownHelpTopicIsAnError(t *testing.T) {
	out, _, err := runHelp(t, "help", "frobnicate")
	if err == nil || out != "" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
	for _, want := range []string{`"frobnicate"`, "install", "list", "uninstall", "use", "version", "init", "help"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not mention %s: %v", want, err)
		}
	}
}

func TestHelpWithTooManyTopicsIsAUsageError(t *testing.T) {
	out, _, err := runHelp(t, "help", "use", "list")
	if err == nil || err.Error() != "usage: go-dist help [command]" || out != "" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestHelpCreatesNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GODIST_HOME", "")
	cwd := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(cwd); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	forms := [][]string{{}, {"help"}, {"--help"}, {"help", "use"}, {"use", "--help"}, {"install", "-h"}, {"list", "--help"}, {"init", "--help"}, {"help", "nope"}, {"help", "a", "b"}}
	for _, args := range forms {
		runHelp(t, args...)
	}
	for _, dir := range []string{home, cwd} {
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Fatalf("help created files in %s: %v", dir, entries)
		}
	}
}

func TestHelpWorksWhereTheGoDistHomeIsUnusable(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("GODIST_HOME", "relative/home")
	if _, _, err := runHelp(t, "help", "use"); err != nil {
		t.Fatalf("help should not need a go-dist home: %v", err)
	}
	if _, _, err := runHelp(t, "install", "--help"); err != nil {
		t.Fatalf("a help flag should not need a go-dist home: %v", err)
	}
}

func TestVersionPagesExplainVersionSyntax(t *testing.T) {
	for _, name := range []string{"install", "use", "uninstall"} {
		out, _, err := runHelp(t, "help", name)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"1.26.2", "go1.26.2", "patch number", "go-dist list"} {
			if !strings.Contains(out, want) {
				t.Errorf("help %s does not mention %q", name, want)
			}
		}
	}
}

func TestTopLevelHelpListsTheExitStatuses(t *testing.T) {
	out, _, err := runHelp(t, "--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Exit statuses", "0 success", "1 any other failure", "2 usage or invalid argument", "3 version not installed",
		"4 the network is unreachable", "5 status found a problem", "6 no such release for this platform", "130, 143",
		`"go-dist help exec"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("top-level help lacks %q:\n%s", want, out)
		}
	}
}

func TestTheExecAndStatusPagesStateTheirContracts(t *testing.T) {
	exec, _, _ := runHelp(t, "help", "exec")
	for _, want := range []string{"125", "126", "127", "GOTOOLCHAIN=local", "requires go >=", "--no-install", "sandboxed or offline",
		"uninstall a version while a command runs", "Standard output holds only the command's own output"} {
		if !strings.Contains(exec, want) {
			t.Errorf("help exec lacks %q", want)
		}
	}
	status, _, _ := runHelp(t, "help", "status")
	for _, want := range []string{"read-only", "creates no go-dist home", "5 means at least one", "--for exec", "shell_ok", "project_ok"} {
		if !strings.Contains(status, want) {
			t.Errorf("help status lacks %q", want)
		}
	}
	for _, name := range []string{"list", "version", "status"} {
		page, _, _ := runHelp(t, "help", name)
		if !strings.Contains(page, "--json") {
			t.Errorf("help %s does not mention --json", name)
		}
	}
}

func TestAHelpFlagAfterTheSeparatorBelongsToTheCommand(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GODIST_HOME", "")
	page, _, _ := runHelp(t, "help", "exec")
	for _, args := range [][]string{{"exec", "--help"}, {"exec", "-h"}, {"exec", "1.25.0", "--help"}, {"exec", "--no-install", "1.25.0", "-h", "--", "go"}} {
		if out, _, err := runHelp(t, args...); err != nil || out != page {
			t.Errorf("run(%v): err = %v, printed the exec page = %v", args, err, out == page)
		}
	}
	// After "--" the flags are the command's: this must reach exec (and fail there
	// because the version is not installed), not print help.
	for _, args := range [][]string{{"exec", "--no-install", "1.25.0", "--", "go", "--help"}, {"exec", "--no-install", "1.25.0", "--", "go", "-h"}} {
		out, _, err := runHelp(t, args...)
		if out != "" || err == nil || exitStatus(err) != statusExecFailure {
			t.Errorf("run(%v): stdout %q, err %v; want exec's own failure (125), not help", args, out, err)
		}
	}
}

func TestListAndUninstallPagesSayStraysAreIgnored(t *testing.T) {
	list, _, _ := runHelp(t, "help", "list")
	if !strings.Contains(list, "Only directories named like a Go version count as installed") {
		t.Error("help list does not say that other directories are ignored")
	}
	uninstall, _, _ := runHelp(t, "help", "uninstall")
	if !strings.Contains(uninstall, "not named like a Go version") || !strings.Contains(uninstall, "left for you to delete") {
		t.Error("help uninstall does not say that a stray directory is left alone")
	}
}
