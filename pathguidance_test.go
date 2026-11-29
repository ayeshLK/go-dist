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
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// pinShell makes guidance deterministic: a chosen login shell, no shell
// integration marker, and no ZDOTDIR or XDG_CONFIG_HOME.
func pinShell(t *testing.T, shell string) {
	t.Helper()
	t.Setenv("SHELL", "/bin/"+shell)
	t.Setenv(initEnv, "")
	t.Setenv("ZDOTDIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")
}

func execFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho go\n"), 0755); err != nil {
		t.Fatal(err)
	}
}

func joinPath(dirs ...string) string { return strings.Join(dirs, string(os.PathListSeparator)) }

func TestDiagnosePath(t *testing.T) {
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	managed := func() { execFile(t, filepath.Join(s.bin, "go")) }
	other := t.TempDir()
	other2 := t.TempDir()
	execFile(t, filepath.Join(other, "go"))
	execFile(t, filepath.Join(other2, "go"))
	empty := t.TempDir()
	notExec := t.TempDir()
	os.WriteFile(filepath.Join(notExec, "go"), []byte("x"), 0644)
	dirNamedGo := t.TempDir()
	os.MkdirAll(filepath.Join(dirNamedGo, "go"), 0755)
	dangling := t.TempDir()
	os.Symlink("nowhere", filepath.Join(dangling, "go"))
	linked := t.TempDir()
	execFile(t, filepath.Join(other, "real-go"))
	os.Symlink(filepath.Join(other, "real-go"), filepath.Join(linked, "go"))

	managed()
	cases := []struct {
		name    string
		path    string
		want    pathState
		winner  string
		prepare func()
	}{
		{"managed first", joinPath(s.bin, other), pathOK, "", nil},
		{"managed first, another go later", joinPath(s.bin, other, other2), pathOK, "", nil},
		{"another go first, managed after", joinPath(other, s.bin), pathShadowed, filepath.Join(other, "go"), nil},
		{"the first of several wins", joinPath(other2, other, s.bin), pathShadowed, filepath.Join(other2, "go"), nil},
		{"managed not on PATH, another go", other, pathMissing, filepath.Join(other, "go"), nil},
		{"managed not on PATH, no go anywhere", empty, pathMissing, "", nil},
		{"PATH empty", "", pathMissing, "", nil},
		{"directories without go are skipped", joinPath(empty, s.bin, other), pathOK, "", nil},
		{"a go that is not executable is skipped", joinPath(notExec, s.bin), pathOK, "", nil},
		{"a directory named go is skipped", joinPath(dirNamedGo, s.bin), pathOK, "", nil},
		{"a dangling link is skipped", joinPath(dangling, s.bin), pathOK, "", nil},
		{"a link to an executable counts", joinPath(linked, s.bin), pathShadowed, filepath.Join(linked, "go"), nil},
		{"a non-executable go before another go", joinPath(notExec, other, s.bin), pathShadowed, filepath.Join(other, "go"), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state, winner := s.diagnosePath(c.path)
			if state != c.want || winner != c.winner {
				t.Fatalf("diagnosePath = %v, %q; want %v, %q", state, winner, c.want, c.winner)
			}
		})
	}
	// An empty entry means the current directory, as in a shell.
	t.Run("an empty entry is the current directory", func(t *testing.T) {
		cwd := t.TempDir()
		execFile(t, filepath.Join(cwd, "go"))
		old, _ := os.Getwd()
		if err := os.Chdir(cwd); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chdir(old) })
		state, winner := s.diagnosePath(joinPath("", s.bin))
		if state != pathShadowed || filepath.Base(winner) != "go" {
			t.Fatalf("diagnosePath = %v, %q", state, winner)
		}
	})
	// The managed bin on PATH with no go anywhere (no default is set) is not a PATH problem.
	t.Run("on PATH but no go anywhere", func(t *testing.T) {
		s2, _ := newStoreAt(t.TempDir())
		if state, _ := s2.diagnosePath(s2.bin); state != pathOK {
			t.Fatalf("state = %v", state)
		}
	})
}

func TestProfileFile(t *testing.T) {
	home := "/home/me"
	none := func(string) bool { return false }
	has := func(names ...string) func(string) bool {
		return func(p string) bool {
			for _, n := range names {
				if p == filepath.Join(home, n) {
					return true
				}
			}
			return false
		}
	}
	cases := []struct {
		name         string
		shell, goos  string
		zdotdir, xdg string
		exists       func(string) bool
		want         string
		wantOK       bool
	}{
		{"zsh", "zsh", "linux", "", "", none, "/home/me/.zshrc", true},
		{"zsh on macOS", "zsh", "darwin", "", "", none, "/home/me/.zshrc", true},
		{"zsh with ZDOTDIR", "zsh", "linux", "/home/me/zdot", "", none, "/home/me/zdot/.zshrc", true},
		{"bash on Linux", "bash", "linux", "", "", none, "/home/me/.bashrc", true},
		{"bash on Linux ignores existing profile files", "bash", "linux", "", "", has(".bash_profile", ".profile"), "/home/me/.bashrc", true},
		{"bash on macOS, only .profile exists", "bash", "darwin", "", "", has(".profile"), "/home/me/.profile", true},
		{"bash on macOS, .bash_profile exists", "bash", "darwin", "", "", has(".bash_profile"), "/home/me/.bash_profile", true},
		{"bash on macOS, only .bash_login exists", "bash", "darwin", "", "", has(".bash_login"), "/home/me/.bash_login", true},
		{"bash on macOS, .bash_login and .profile exist", "bash", "darwin", "", "", has(".bash_login", ".profile"), "/home/me/.bash_login", true},
		{"bash on macOS, all three exist", "bash", "darwin", "", "", has(".bash_profile", ".bash_login", ".profile"), "/home/me/.bash_profile", true},
		{"bash on macOS, none exists", "bash", "darwin", "", "", none, "/home/me/.bash_profile", true},
		{"fish", "fish", "linux", "", "", none, "/home/me/.config/fish/conf.d/go-dist.fish", true},
		{"fish with XDG_CONFIG_HOME", "fish", "linux", "", "/xdg", none, "/xdg/fish/conf.d/go-dist.fish", true},
		{"fish ignores a relative XDG_CONFIG_HOME", "fish", "linux", "", "rel", none, "/home/me/.config/fish/conf.d/go-dist.fish", true},
		{"sh", "sh", "linux", "", "", none, "", false},
		{"dash", "dash", "linux", "", "", none, "", false},
		{"unknown", "tcsh", "linux", "", "", none, "", false},
		{"unset", "", "linux", "", "", none, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := profileFile(c.shell, c.goos, home, c.zdotdir, c.xdg, c.exists)
			if got != c.want || ok != c.wantOK {
				t.Fatalf("profileFile = %q, %v; want %q, %v", got, ok, c.want, c.wantOK)
			}
		})
	}
}

func TestProfileBlock(t *testing.T) {
	zsh := profileBlock("zsh", "/home/me/.local/bin/go-dist", false)
	want := "# >>> go-dist >>>\n" +
		"# Managed by go-dist: the installer and uninstaller rewrite this block.\n" +
		"if [ -x '/home/me/.local/bin/go-dist' ]; then eval \"$('/home/me/.local/bin/go-dist' init zsh)\"; fi\n" +
		"# <<< go-dist <<<\n"
	if zsh != want {
		t.Fatalf("zsh block:\n%s\nwant:\n%s", zsh, want)
	}
	created := profileBlock("zsh", "/x/go-dist", true)
	if !strings.Contains(created, "\n"+createdNote+"\n") || strings.Contains(profileBlock("zsh", "/x/go-dist", false), createdNote) {
		t.Fatalf("the created-file note is not tied to the flag:\n%s", created)
	}
	// The note sits inside the markers, after the managed line.
	lines := strings.Split(created, "\n")
	if lines[0] != blockStart || lines[2] != createdNote || lines[len(lines)-2] != blockEnd {
		t.Fatalf("unexpected layout:\n%s", created)
	}
	if b := profileBlock("bash", "/x/go-dist", false); !strings.Contains(b, "init bash") || strings.Contains(b, "init zsh") {
		t.Fatalf("the shell name is not written into the block:\n%s", b)
	}
	if b := profileBlock("zsh", "/a b/it's/go-dist", false); !strings.Contains(b, `'/a b/it'\''s/go-dist'`) {
		t.Fatalf("the path is not quoted:\n%s", b)
	}
	fish := profileBlock("fish", "/home/me/.local/bin/go-dist", false)
	wantFish := "# >>> go-dist >>>\n" +
		"# Managed by go-dist: the installer and uninstaller rewrite this block.\n" +
		"if test -x '/home/me/.local/bin/go-dist'\n" +
		"    '/home/me/.local/bin/go-dist' init fish | source\n" +
		"end\n" +
		"# <<< go-dist <<<\n"
	if fish != wantFish {
		t.Fatalf("fish block:\n%s\nwant:\n%s", fish, wantFish)
	}
}

func TestHasBlock(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(content), 0644)
		return p
	}
	if !hasBlock(write("with", "export A=1\n"+profileBlock("zsh", "/x", false))) {
		t.Error("a file with the block was not recognised")
	}
	if hasBlock(write("without", "export A=1\n# >>> go-dist >>> but not on its own line\n")) {
		t.Error("a marker inside a longer line counted")
	}
	if hasBlock(filepath.Join(dir, "missing")) {
		t.Error("a missing file counted")
	}
}

func TestDisplayPath(t *testing.T) {
	cases := map[string]string{
		"/home/me/.zshrc":                  "~/.zshrc",
		"/home/me/.config/fish/conf.d/x.f": "~/.config/fish/conf.d/x.f",
		"/home/me/my dir/.zshrc":           "'/home/me/my dir/.zshrc'",
		"/home/me/it's/.zshrc":             `'/home/me/it'\''s/.zshrc'`,
		"/elsewhere/.zshrc":                "'/elsewhere/.zshrc'",
		"/home/me":                         "'/home/me'",
	}
	for in, want := range cases {
		if got := displayPath(in, "/home/me"); got != want {
			t.Errorf("displayPath(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestPosixPathPrefixSurvivesAShell(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	for _, dir := range []string{"/plain/bin", "/with space/bin", "/it's/bin", "/dollar$HOME/bin", "/back`tick`/bin", `/quote"d/bin`, `/back\slash/bin`} {
		cmd := exec.Command(sh, "-c", "printf %s "+posixPathPrefix(dir))
		cmd.Env = []string{"PATH=/x:/y"}
		out, err := cmd.Output()
		if err != nil || string(out) != dir+":/x:/y" {
			t.Errorf("posixPathPrefix(%q) evaluated to %q, %v", dir, out, err)
		}
	}
}

func guidanceFor(shell, goos string, state pathState, winner string, exists func(string) bool) string {
	return guidanceText(guidanceInput{
		mode: guidanceDefault, state: state, winner: winner, bin: "/home/me/.go-dist/bin", selected: "1.25.0",
		exe: "/home/me/.local/bin/go-dist", shell: shell, goos: goos, home: "/home/me", exists: exists,
	})
}

func TestGuidanceText(t *testing.T) {
	none := func(string) bool { return false }
	t.Run("zsh, not on PATH, no go anywhere", func(t *testing.T) {
		got := guidanceFor("zsh", "darwin", pathMissing, "", none)
		want := "This terminal cannot find go: /home/me/.go-dist/bin is not on your PATH.\n" +
			"\n" +
			"To fix it in every new terminal, add go-dist to your shell profile:\n" +
			"  cat >> ~/.zshrc <<'EOF'\n" +
			"# >>> go-dist >>>\n" +
			"# Managed by go-dist: the installer and uninstaller rewrite this block.\n" +
			createdNote + "\n" +
			"if [ -x '/home/me/.local/bin/go-dist' ]; then eval \"$('/home/me/.local/bin/go-dist' init zsh)\"; fi\n" +
			"# <<< go-dist <<<\n" +
			"EOF\n" +
			"Then open a new terminal, or run: source ~/.zshrc\n" +
			"For this terminal only: export PATH=\"/home/me/.go-dist/bin:$PATH\"\n"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
	})
	t.Run("another go wins", func(t *testing.T) {
		got := guidanceFor("zsh", "darwin", pathShadowed, "/opt/homebrew/bin/go", none)
		for _, want := range []string{"This terminal runs /opt/homebrew/bin/go, not the go that go-dist manages", "/home/me/.go-dist/bin comes after it on your PATH", "`go version` will not report Go 1.25.0", "cat >> ~/.zshrc"} {
			if !strings.Contains(got, want) {
				t.Errorf("missing %q in:\n%s", want, got)
			}
		}
	})
	t.Run("not on PATH while another go exists", func(t *testing.T) {
		got := guidanceFor("zsh", "linux", pathMissing, "/usr/local/go/bin/go", none)
		if !strings.Contains(got, "This terminal runs /usr/local/go/bin/go") || !strings.Contains(got, "is not on your PATH, so `go version` will not report Go 1.25.0") {
			t.Errorf("got:\n%s", got)
		}
	})
	t.Run("the version is not claimed when none is known", func(t *testing.T) {
		in := guidanceInput{mode: guidanceDefault, state: pathShadowed, winner: "/x/go", bin: "/b", exe: "/e", shell: "zsh", goos: "linux", home: "/h", exists: none}
		if got := guidanceText(in); !strings.Contains(got, "will not report the selected version") {
			t.Errorf("got:\n%s", got)
		}
	})
	t.Run("bash on macOS names the file bash reads", func(t *testing.T) {
		onlyProfile := func(p string) bool { return p == "/home/me/.profile" }
		got := guidanceFor("bash", "darwin", pathMissing, "", onlyProfile)
		if !strings.Contains(got, "cat >> ~/.profile <<'EOF'") || !strings.Contains(got, "source ~/.profile") || strings.Contains(got, ".bash_profile") {
			t.Errorf("got:\n%s", got)
		}
		got = guidanceFor("bash", "darwin", pathMissing, "", none)
		if !strings.Contains(got, "cat >> ~/.bash_profile <<'EOF'") {
			t.Errorf("got:\n%s", got)
		}
	})
	t.Run("bash on Linux", func(t *testing.T) {
		got := guidanceFor("bash", "linux", pathMissing, "", none)
		if !strings.Contains(got, "cat >> ~/.bashrc <<'EOF'") || !strings.Contains(got, "init bash") {
			t.Errorf("got:\n%s", got)
		}
	})
	t.Run("fish", func(t *testing.T) {
		got := guidanceFor("fish", "linux", pathMissing, "", none)
		for _, want := range []string{
			"  mkdir -p ~/.config/fish/conf.d\n",
			`  printf '%s\n' '# >>> go-dist >>>' '# Managed by go-dist: the installer and uninstaller rewrite this block.' '` + createdNote + `' 'if test -x \'/home/me/.local/bin/go-dist\'' `,
			`'    \'/home/me/.local/bin/go-dist\' init fish | source' 'end' '# <<< go-dist <<<' >> ~/.config/fish/conf.d/go-dist.fish` + "\n",
			"source ~/.config/fish/conf.d/go-dist.fish",
			"set -gx PATH '/home/me/.go-dist/bin' $PATH",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("missing %q in:\n%s", want, got)
			}
		}
		// fish has no heredocs and no export.
		if strings.Contains(got, "<<'EOF'") || strings.Contains(got, "export PATH") || strings.Contains(got, "cat ") {
			t.Errorf("fish guidance uses syntax fish does not have:\n%s", got)
		}
	})
	t.Run("unknown shell", func(t *testing.T) {
		got := guidanceFor("tcsh", "linux", pathMissing, "", none)
		if !strings.Contains(got, "add this line to your shell's startup file") || !strings.Contains(got, `eval "$('/home/me/.local/bin/go-dist' init sh)"`) || strings.Contains(got, "cat >>") {
			t.Errorf("got:\n%s", got)
		}
	})
	t.Run("the created-file note appears only when the profile does not exist", func(t *testing.T) {
		missing := guidanceFor("zsh", "linux", pathMissing, "", none)
		present := guidanceFor("zsh", "linux", pathMissing, "", func(p string) bool { return p == "/home/me/.zshrc" })
		if !strings.Contains(missing, createdNote) || strings.Contains(present, createdNote) {
			t.Errorf("missing profile:\n%s\nexisting profile:\n%s", missing, present)
		}
	})
	t.Run("a profile that already has the block is not appended to again", func(t *testing.T) {
		in := guidanceInput{
			mode: guidanceDefault, state: pathMissing, bin: "/home/me/.go-dist/bin", exe: "/e", shell: "zsh", goos: "linux", home: "/home/me",
			exists: func(string) bool { return true }, hasBlock: func(p string) bool { return p == "/home/me/.zshrc" },
		}
		got := guidanceText(in)
		for _, want := range []string{"go-dist is already set up in ~/.zshrc, but this terminal has not loaded it.", "Open a new terminal, or run: source ~/.zshrc", "For this terminal only: export PATH="} {
			if !strings.Contains(got, want) {
				t.Errorf("missing %q in:\n%s", want, got)
			}
		}
		if strings.Contains(got, "cat >>") || strings.Contains(got, blockStart) {
			t.Errorf("the block would be added a second time:\n%s", got)
		}
	})
	t.Run("project install", func(t *testing.T) {
		got := guidanceText(guidanceInput{mode: guidanceProject, state: pathMissing, bin: "/home/me/.go-dist/bin", exe: "/e", shell: "zsh", goos: "linux", home: "/home/me", exists: none})
		if !strings.HasPrefix(got, "Go finds this toolchain only through PATH, and /home/me/.go-dist/bin is not on your PATH.") {
			t.Errorf("got:\n%s", got)
		}
	})
}

// run use against a managed home whose versions are stubs.
func useWithPath(t *testing.T, pathEnv string, extra ...string) (string, error) {
	t.Helper()
	home := filepath.Join(t.TempDir(), "gh")
	t.Setenv("GODIST_HOME", home)
	s, err := newStoreContext(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range append([]string{"1.25.0", "1.26.2"}, extra...) {
		execFile(t, filepath.Join(s.versions, v, "bin", "go"))
	}
	var out, errOut bytes.Buffer
	err = run([]string{"use", "1.25.0"}, &out, &errOut, strings.ReplaceAll(pathEnv, "@BIN@", s.bin))
	return out.String(), err
}

func TestUsePrintsGuidanceOnlyWhenTheManagedGoDoesNotWin(t *testing.T) {
	isolate(t)
	pinShell(t, "zsh")
	other := t.TempDir()
	execFile(t, filepath.Join(other, "go"))
	empty := t.TempDir()

	out, err := useWithPath(t, empty)
	if err != nil || !strings.Contains(out, "Using Go 1.25.0 as the machine-wide default\nThis terminal cannot find go") {
		t.Fatalf("not on PATH: %v\n%s", err, out)
	}
	out, err = useWithPath(t, joinPath(other, "@BIN@"))
	if err != nil || !strings.Contains(out, "This terminal runs "+filepath.Join(other, "go")+", not the go that go-dist manages") {
		t.Fatalf("shadowed: %v\n%s", err, out)
	}
	out, err = useWithPath(t, joinPath("@BIN@", other))
	if err != nil || out != "Using Go 1.25.0 as the machine-wide default\n" {
		t.Fatalf("managed first should print nothing more: %v\n%q", err, out)
	}
	// Shell integration active: nothing is printed even though PATH is wrong, because
	// the function restores it after the command returns.
	t.Setenv(initEnv, "1")
	out, err = useWithPath(t, empty)
	if err != nil || out != "Using Go 1.25.0 as the machine-wide default\n" {
		t.Fatalf("integration active should print nothing more: %v\n%q", err, out)
	}
}

func TestInstallAndUninstallFallbackUseTheSameGuidance(t *testing.T) {
	pinShell(t, "zsh")
	other := t.TempDir()
	execFile(t, filepath.Join(other, "go"))

	// install that changes the default
	s := fakeReleaseStore(t, "1.88.7")
	var out, errOut bytes.Buffer
	if err := installCommand(s, "1.88.7", &out, &errOut, joinPath(other, s.bin)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "not the go that go-dist manages") {
		t.Fatalf("install did not warn about the shadowing go:\n%s", out.String())
	}
	// install that finds the version already installed changes nothing and says nothing about PATH
	out.Reset()
	errOut.Reset()
	if err := installCommand(s, "1.88.7", &out, &errOut, joinPath(other, s.bin)); err != nil || strings.Contains(out.String(), "PATH") {
		t.Fatalf("already installed: %v, %q", err, out.String())
	}

	// uninstall of the default activates a fallback
	u := installedStore(t, "1.26.2", "1.26.2", "1.25.0")
	execFile(t, filepath.Join(u.versions, "1.26.2", "bin", "go"))
	execFile(t, filepath.Join(u.versions, "1.25.0", "bin", "go"))
	out.Reset()
	if err := uninstallCommand(u, "1.26.2", &out, &errOut, joinPath(other, u.bin)); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, "Using Go 1.25.0 as the machine-wide default (was 1.26.2)") || !strings.Contains(text, "not the go that go-dist manages") {
		t.Fatalf("uninstall fallback did not print the guidance:\n%s", text)
	}
	// no fallback and a non-default removal print nothing about PATH
	v := installedStore(t, "1.26.2", "1.26.2", "1.25.0")
	out.Reset()
	if err := uninstallCommand(v, "1.25.0", &out, &errOut, "/nowhere"); err != nil || strings.Contains(out.String(), "PATH") {
		t.Fatalf("removing a non-default version: %v, %q", err, out.String())
	}
}

func TestProjectInstallGuidanceIgnoresAnotherGoOnPath(t *testing.T) {
	pinShell(t, "zsh")
	s, _ := fakeFeed(t, feedEntry{version: "1.88.6"}, feedEntry{version: "1.89.1"})
	mustInstall(t, s, "1.88.6")
	other := t.TempDir()
	execFile(t, filepath.Join(other, "go"))
	dir := projectDir(t, "module x\n\ngo 1.89.1\n")
	// bin is on PATH but behind another go: a project install only needs bin found, so no guidance.
	out, _, err := runProject(t, s, dir, projectEnv{}, joinPath(other, s.bin))
	if err != nil || strings.Contains(out, "PATH") {
		t.Fatalf("shadowing must not matter for a project install: %v\n%s", err, out)
	}
}

func TestSameDirResolvesSymbolicLinks(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.Mkdir(real, 0755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if !sameDir(link, real) {
		t.Error("a symlink to a directory should be the same directory")
	}
	if sameDir(real, filepath.Join(dir, "other")) {
		t.Error("different directories must differ")
	}
}
