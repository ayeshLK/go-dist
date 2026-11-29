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
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

func TestShellInitGolden(t *testing.T) {
	for _, shell := range supportedShells {
		t.Run(shell, func(t *testing.T) {
			got, err := shellInitCode(shell, "/home/me/.go-dist/bin", "/home/me/.local/bin/go-dist")
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("testdata", "shellinit", shell+".golden")
			if *update {
				if err := os.WriteFile(path, []byte(got), 0644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Fatalf("output for %s differs from %s (run go test -update to accept):\n%s", shell, path, got)
			}
		})
	}
}

func TestOnlyBashZshAndFishDefineTheFunction(t *testing.T) {
	for shell, want := range map[string]bool{"bash": true, "zsh": true, "sh": false, "fish": true} {
		code, _ := shellInitCode(shell, "/b", "/e")
		has := strings.Contains(code, "go-dist()") || strings.Contains(code, "function go-dist")
		if has != want {
			t.Errorf("%s: defines the go-dist function = %v, want %v", shell, has, want)
		}
		if !strings.Contains(code, "GODIST_INIT") {
			t.Errorf("%s: does not set GODIST_INIT", shell)
		}
	}
}

// hostile strings that a path could contain.
var quotingCases = []string{
	"plain", "with space", "it's", "''", "'", `$HOME`, "`echo hi`", "$(echo hi)", `"double"`, `back\slash`,
	"glob*?[x]", "new\nline", "tab\there", "unicode-é-日本", "~", "a;b&c|d", "#hash", "",
}

func TestPosixQuoteRoundTripsThroughRealShells(t *testing.T) {
	ran := 0
	for _, shell := range []string{"bash", "dash", "zsh", "sh"} {
		path, err := exec.LookPath(shell)
		if err != nil {
			continue
		}
		ran++
		for _, in := range quotingCases {
			out, err := exec.Command(path, "-c", "printf %s "+posixQuote(in)).Output()
			if err != nil || string(out) != in {
				t.Errorf("%s: posixQuote(%q) gave %q, %v", shell, in, out, err)
			}
		}
	}
	if ran == 0 {
		t.Skip("no POSIX shell found")
	}
}

func TestFishQuoteRoundTripsThroughFishWhenPresent(t *testing.T) {
	path, err := exec.LookPath("fish")
	if err != nil {
		t.Skip("fish is not installed")
	}
	for _, in := range quotingCases {
		out, err := exec.Command(path, "-c", "printf %s "+fishQuote(in)).Output()
		if err != nil || string(out) != in {
			t.Errorf("fishQuote(%q) gave %q, %v", in, out, err)
		}
	}
}

func TestQuotingProducesTheExpectedText(t *testing.T) {
	if got := posixQuote("it's"); got != `'it'\''s'` {
		t.Errorf("posixQuote = %s", got)
	}
	if got := fishQuote(`it's a\b`); got != `'it\'s a\\b'` {
		t.Errorf("fishQuote = %s", got)
	}
}

func initOutput(t *testing.T, shellEnv string, args ...string) (string, error) {
	t.Helper()
	t.Setenv("SHELL", shellEnv)
	var out, errOut bytes.Buffer
	err := run(append([]string{"init"}, args...), &out, &errOut, "/usr/bin")
	return out.String(), err
}

func TestInitPrintsCodeForEachShell(t *testing.T) {
	home, cwd := isolate(t)
	exe, _ := os.Executable()
	for _, shell := range supportedShells {
		out, err := initOutput(t, "", shell)
		if err != nil {
			t.Fatalf("init %s: %v", shell, err)
		}
		quote := posixQuote
		if shell == "fish" {
			quote = fishQuote
		}
		if !strings.Contains(out, "__godist_bin="+quote(filepath.Join(home, ".go-dist", "bin"))) && !strings.Contains(out, "__godist_bin "+quote(filepath.Join(home, ".go-dist", "bin"))) {
			t.Errorf("init %s does not embed the managed bin:\n%s", shell, out)
		}
		if !strings.Contains(out, quote(exe)) {
			t.Errorf("init %s does not embed the absolute path of the executable %s:\n%s", shell, exe, out)
		}
	}
	// It only prints: nothing is created in HOME (not even the go-dist home) or the working directory.
	if len(entriesOf(t, home)) != 0 || len(entriesOf(t, cwd)) != 0 {
		t.Fatalf("init created files: %v %v", entriesOf(t, home), entriesOf(t, cwd))
	}
}

func TestInitTakesTheDefaultShellFromTheEnvironment(t *testing.T) {
	isolate(t)
	for env, want := range map[string]string{
		"/bin/zsh": "printed by: go-dist init zsh", "/usr/bin/bash": "printed by: go-dist init bash",
		"/usr/local/bin/fish": "printed by: go-dist init fish", "/bin/sh": "printed by: go-dist init sh",
	} {
		out, err := initOutput(t, env)
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("SHELL=%s: err = %v, output starts %q, want %q", env, err, firstLine(out), want)
		}
	}
	// An explicit argument wins over $SHELL.
	out, err := initOutput(t, "/bin/zsh", "bash")
	if err != nil || !strings.Contains(out, "go-dist init bash") {
		t.Errorf("explicit shell ignored: %v %q", err, firstLine(out))
	}
}

func firstLine(s string) string { l, _, _ := strings.Cut(s, "\n"); return l }

func TestInitRefusesAnUnsupportedShellAndPrintsNothing(t *testing.T) {
	isolate(t)
	cases := []struct {
		shellEnv string
		args     []string
	}{
		{"", []string{"tcsh"}}, {"", []string{"powershell"}}, {"", []string{"BASH"}}, {"", []string{"/bin/bash"}},
		{"/bin/tcsh", nil}, {"/usr/bin/dash", nil}, {"", nil},
	}
	for _, c := range cases {
		out, err := initOutput(t, c.shellEnv, c.args...)
		if err == nil || out != "" {
			t.Errorf("SHELL=%q args=%v: err = %v, output = %q", c.shellEnv, c.args, err, out)
			continue
		}
		for _, s := range supportedShells {
			if !strings.Contains(err.Error(), s) {
				t.Errorf("SHELL=%q args=%v: the error does not list %q: %v", c.shellEnv, c.args, s, err)
			}
		}
	}
	if _, err := initOutput(t, "", "bash", "zsh"); err == nil || !strings.Contains(err.Error(), "usage: go-dist init") {
		t.Errorf("two arguments: err = %v", err)
	}
}

func TestInitFollowsTheGoDistHome(t *testing.T) {
	isolate(t)
	dir := filepath.Join(t.TempDir(), "elsewhere")
	t.Setenv("GODIST_HOME", dir)
	out, err := initOutput(t, "", "bash")
	if err != nil || !strings.Contains(out, "__godist_bin="+posixQuote(filepath.Join(dir, "bin"))) {
		t.Fatalf("err = %v\n%s", err, out)
	}
	if _, serr := os.Stat(dir); serr == nil {
		t.Fatal("init created the go-dist home")
	}
	t.Setenv("GODIST_HOME", dir+"/")
	if out2, _ := initOutput(t, "", "bash"); out2 != out {
		t.Fatal("a trailing slash changed the output")
	}
}

func TestInitPrintsNothingWhenTheGoDistHomeIsUnusable(t *testing.T) {
	_, cwd := isolate(t)
	cases := map[string]func(){
		"relative GODIST_HOME": func() { t.Setenv("GODIST_HOME", "rel/home") },
		"unset HOME":           func() { t.Setenv("HOME", "x"); _ = os.Unsetenv("HOME") },
		"empty HOME":           func() { t.Setenv("HOME", "") },
		"relative HOME":        func() { t.Setenv("HOME", "foo") },
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			set()
			for _, shell := range supportedShells {
				out, err := initOutput(t, "", shell)
				if err == nil || out != "" {
					t.Fatalf("init %s: err = %v, output = %q", shell, err, out)
				}
			}
			if len(entriesOf(t, cwd)) != 0 {
				t.Fatalf("a refused init created files: %v", entriesOf(t, cwd))
			}
		})
	}
}

func TestHelpMentionsInit(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := run([]string{"--help"}, &out, &errOut, "/usr/bin"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "init [shell]") {
		t.Fatalf("--help does not describe init:\n%s", out.String())
	}
}
