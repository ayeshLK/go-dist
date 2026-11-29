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
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// isolate points HOME at a fresh directory, clears GODIST_HOME, and moves into
// another fresh directory so a stray relative path would land somewhere visible.
func isolate(t *testing.T) (home, cwd string) {
	t.Helper()
	home, cwd = t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GODIST_HOME", "")
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(cwd); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	return home, cwd
}

func entriesOf(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(list))
	for i, e := range list {
		names[i] = e.Name()
	}
	return names
}

func TestGoDistHomeDefaultsToADotDirectoryInTheHome(t *testing.T) {
	home, _ := isolate(t)
	got, err := goDistHome()
	if err != nil || got != filepath.Join(home, ".go-dist") {
		t.Fatalf("goDistHome() = %q, %v", got, err)
	}
}

func TestGoDistHomeOverride(t *testing.T) {
	isolate(t)
	dir := filepath.Join(t.TempDir(), "elsewhere")
	t.Setenv("GODIST_HOME", dir)
	if got, err := goDistHome(); err != nil || got != dir {
		t.Fatalf("goDistHome() = %q, %v", got, err)
	}
}

func TestGoDistHomeIgnoresATrailingSlash(t *testing.T) {
	isolate(t)
	dir := filepath.Join(t.TempDir(), "elsewhere")
	for _, v := range []string{dir + "/", dir + "//", dir + "/./"} {
		t.Setenv("GODIST_HOME", v)
		if got, err := goDistHome(); err != nil || got != dir {
			t.Fatalf("GODIST_HOME=%q gave %q, %v; want %q", v, got, err, dir)
		}
	}
}

func TestAnEmptyOverrideCountsAsUnset(t *testing.T) {
	home, _ := isolate(t)
	t.Setenv("GODIST_HOME", "")
	if got, err := goDistHome(); err != nil || got != filepath.Join(home, ".go-dist") {
		t.Fatalf("goDistHome() = %q, %v", got, err)
	}
}

func TestARelativeOverrideIsRefusedAndNothingIsCreated(t *testing.T) {
	home, cwd := isolate(t)
	for _, v := range []string{"cfg", "./cfg", "../cfg", "a/b"} {
		t.Setenv("GODIST_HOME", v)
		if _, err := goDistHome(); err == nil || !strings.Contains(err.Error(), "GODIST_HOME") {
			t.Fatalf("GODIST_HOME=%q: err = %v, want one naming GODIST_HOME", v, err)
		}
		var out, errOut bytes.Buffer
		err := run([]string{"list", "--offline"}, &out, &errOut, "/usr/bin")
		if err == nil || !strings.Contains(err.Error(), "GODIST_HOME") {
			t.Fatalf("list with GODIST_HOME=%q: err = %v", v, err)
		}
	}
	if n := entriesOf(t, home); len(n) != 0 {
		t.Fatalf("a refused override created files in HOME: %v", n)
	}
	if n := entriesOf(t, cwd); len(n) != 0 {
		t.Fatalf("a refused override created files in the working directory: %v", n)
	}
}

func TestAnUnusableHomeDirectoryIsRefusedAndNothingIsCreated(t *testing.T) {
	_, cwd := isolate(t)
	cases := []struct {
		name string
		set  func()
		want string
	}{
		{"unset", func() { t.Setenv("HOME", "x"); _ = os.Unsetenv("HOME") }, "$HOME"},
		{"empty", func() { t.Setenv("HOME", "") }, "$HOME"},
		{"relative", func() { t.Setenv("HOME", "foo") }, "not an absolute path"},
		{"dot", func() { t.Setenv("HOME", ".") }, "not an absolute path"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.set()
			if _, err := goDistHome(); err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "GODIST_HOME") {
				t.Fatalf("err = %v, want it to contain %q and point at GODIST_HOME", err, c.want)
			}
			var out, errOut bytes.Buffer
			if err := run([]string{"list", "--offline"}, &out, &errOut, "/usr/bin"); err == nil {
				t.Fatal("list ran with an unusable home directory")
			}
			if n := entriesOf(t, cwd); len(n) != 0 {
				t.Fatalf("a relative HOME made go-dist create files under the working directory: %v", n)
			}
		})
	}
}

func TestAnOverrideNeedsNoHomeDirectory(t *testing.T) {
	isolate(t)
	t.Setenv("HOME", "")
	dir := filepath.Join(t.TempDir(), "elsewhere")
	t.Setenv("GODIST_HOME", dir)
	if got, err := goDistHome(); err != nil || got != dir {
		t.Fatalf("goDistHome() = %q, %v", got, err)
	}
}

func TestStateIsCreatedUnderTheDefaultHomeOnly(t *testing.T) {
	home, _ := isolate(t)
	s, err := newStoreContext(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.root != filepath.Join(home, ".go-dist") {
		t.Fatalf("root = %q", s.root)
	}
	for _, d := range []string{s.versions, s.bin} {
		if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
			t.Fatalf("%s was not created: %v", d, err)
		}
	}
	if n := entriesOf(t, home); len(n) != 1 || n[0] != ".go-dist" {
		t.Fatalf("HOME holds more than .go-dist: %v", n)
	}
}

func TestStateIsCreatedUnderTheOverrideOnly(t *testing.T) {
	home, _ := isolate(t)
	dir := filepath.Join(t.TempDir(), "elsewhere")
	t.Setenv("GODIST_HOME", dir)
	s, err := newStoreContext(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.root != dir {
		t.Fatalf("root = %q, want %q", s.root, dir)
	}
	if n := entriesOf(t, home); len(n) != 0 {
		t.Fatalf("the override still created %v under HOME", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "versions")); err != nil {
		t.Fatal(err)
	}
}

func TestHelpAndVersionCreateNothing(t *testing.T) {
	home, cwd := isolate(t)
	for _, args := range [][]string{{"--help"}, {"help"}, {}, {"version"}} {
		var out, errOut bytes.Buffer
		if err := run(args, &out, &errOut, "/usr/bin"); err != nil {
			t.Fatalf("run %v: %v", args, err)
		}
	}
	if len(entriesOf(t, home)) != 0 || len(entriesOf(t, cwd)) != 0 {
		t.Fatal("help or version created files")
	}
}

func markerPath(root string) string { return filepath.Join(root, homeMarker) }

func readMarkerFile(t *testing.T, root string) string {
	t.Helper()
	b, err := os.ReadFile(markerPath(root))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAFreshHomeGetsOnlyTheMarkerFirst(t *testing.T) {
	root := filepath.Join(t.TempDir(), "home")
	if err := openHome(root); err != nil {
		t.Fatal(err)
	}
	// Nothing but the marker exists until something else creates the rest.
	if n := entriesOf(t, root); len(n) != 1 || n[0] != homeMarker {
		t.Fatalf("a fresh home holds %v, want only the marker", n)
	}
	if got := readMarkerFile(t, root); got != "go-dist home\n" {
		t.Fatalf("marker = %q", got)
	}
	fi, err := os.Lstat(markerPath(root))
	if err != nil || !fi.Mode().IsRegular() {
		t.Fatalf("the marker is not a regular file: %v", err)
	}
}

func TestTheStoreMarksTheHomeBeforeCreatingAnythingElse(t *testing.T) {
	isolate(t)
	dir := filepath.Join(t.TempDir(), "home")
	t.Setenv("GODIST_HOME", dir)
	s, err := newStoreContext(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !hasMarker(s.root) {
		t.Fatal("the home was created without a marker")
	}
	got := entriesOf(t, s.root)
	if len(got) != 3 { // marker, versions, bin
		t.Fatalf("home holds %v", got)
	}
}

func TestAnEmptyExistingDirectoryIsAdopted(t *testing.T) {
	root := t.TempDir()
	if err := openHome(root); err != nil {
		t.Fatalf("an empty directory was refused: %v", err)
	}
	if !hasMarker(root) {
		t.Fatal("the adopted directory was not marked")
	}
}

func TestAMarkedHomeIsReusedAndTheMarkerIsNotRewritten(t *testing.T) {
	root := filepath.Join(t.TempDir(), "home")
	if err := openHome(root); err != nil {
		t.Fatal(err)
	}
	// Other contents, and an old modification time to notice any rewrite.
	if err := os.MkdirAll(filepath.Join(root, "versions", "1.2.3"), 0755); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(markerPath(root), old, old); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(markerPath(root))
	for i := 0; i < 3; i++ {
		if err := openHome(root); err != nil {
			t.Fatal(err)
		}
	}
	after, err := os.Stat(markerPath(root))
	if err != nil || !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("the marker was rewritten: %v -> %v (%v)", before.ModTime(), after.ModTime(), err)
	}
}

func TestANonEmptyUnmarkedDirectoryIsNeverAdopted(t *testing.T) {
	cases := map[string]func(dir string){
		"a bin of foreign scripts": func(d string) {
			os.MkdirAll(filepath.Join(d, "bin"), 0755)
			os.WriteFile(filepath.Join(d, "bin", "myscript"), []byte("x"), 0755)
		},
		"a single file": func(d string) { os.WriteFile(filepath.Join(d, "notes.txt"), []byte("x"), 0644) },
		"go-dist-like entries": func(d string) {
			os.MkdirAll(filepath.Join(d, "versions"), 0755)
			os.MkdirAll(filepath.Join(d, "bin"), 0755)
		},
		"a marker with other text": func(d string) { os.WriteFile(markerPath(d), []byte("something else\n"), 0644) },
		"a marker that is a link": func(d string) {
			os.WriteFile(filepath.Join(d, "real"), []byte("go-dist home\n"), 0644)
			os.Symlink("real", markerPath(d))
		},
		"an empty marker beside other entries": func(d string) {
			os.WriteFile(markerPath(d), nil, 0644)
			os.WriteFile(filepath.Join(d, "other"), []byte("x"), 0644)
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			setup(dir)
			before := entriesOf(t, dir)
			err := openHome(dir)
			if err == nil || !strings.Contains(err.Error(), "not empty and is not a go-dist home") || !strings.Contains(err.Error(), dir) {
				t.Fatalf("err = %v", err)
			}
			after := entriesOf(t, dir)
			if strings.Join(before, ",") != strings.Join(after, ",") {
				t.Fatalf("a refused directory was changed: %v -> %v", before, after)
			}
		})
	}
}

func TestTheCLIRefusesAForeignDirectoryAndCreatesNothingInIt(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "bin", "mine"), []byte("x"), 0755)
	t.Setenv("GODIST_HOME", dir)
	var out, errOut bytes.Buffer
	err := run([]string{"list", "--offline"}, &out, &errOut, "/usr/bin")
	if err == nil || !strings.Contains(err.Error(), "not a go-dist home") {
		t.Fatalf("err = %v", err)
	}
	if n := entriesOf(t, dir); len(n) != 1 || n[0] != "bin" {
		t.Fatalf("the foreign directory was changed: %v", n)
	}
	if n := entriesOf(t, filepath.Join(dir, "bin")); len(n) != 1 || n[0] != "mine" {
		t.Fatalf("the foreign bin was changed: %v", n)
	}
}

func TestAnInterruptedCreationIsRecovered(t *testing.T) {
	t.Run("directory created but not marked", func(t *testing.T) {
		root := t.TempDir() // empty, as after a crash before the marker
		if err := openHome(root); err != nil || !hasMarker(root) {
			t.Fatalf("err = %v, marked = %v", err, hasMarker(root))
		}
	})
	t.Run("only a leftover temporary marker file", func(t *testing.T) {
		root := t.TempDir() // a crash after writing the temporary file, before linking it
		if err := os.WriteFile(filepath.Join(root, markerTempPrefix+"12345"), []byte("go-dist home\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := openHome(root); err != nil || !hasMarker(root) {
			t.Fatalf("err = %v, marked = %v", err, hasMarker(root))
		}
	})
	t.Run("marked but nothing else yet", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "home")
		if err := openHome(root); err != nil {
			t.Fatal(err)
		}
		if err := openHome(root); err != nil { // a later run, before versions/ exists
			t.Fatal(err)
		}
	})
}

func TestParallelFirstRunsAllSucceedWithOneMarker(t *testing.T) {
	for round := 0; round < 40; round++ {
		isolate(t)
		dir := filepath.Join(t.TempDir(), "home")
		t.Setenv("GODIST_HOME", dir)
		const runners = 20
		errs := make(chan error, runners)
		start := make(chan struct{})
		for i := 0; i < runners; i++ {
			go func() {
				<-start
				s, err := newStoreContext(context.Background(), nil)
				if err == nil && (s.root != dir || !hasMarker(dir)) {
					err = fmt.Errorf("store root %q, marked %v", s.root, hasMarker(dir))
				}
				errs <- err
			}()
		}
		close(start)
		for i := 0; i < runners; i++ {
			if err := <-errs; err != nil {
				t.Fatalf("round %d: a parallel first run failed: %v", round, err)
			}
		}
		n := 0
		for _, name := range entriesOf(t, dir) {
			if name == homeMarker {
				n++
			}
		}
		if n != 1 || readMarkerFile(t, dir) != "go-dist home\n" {
			t.Fatalf("round %d: markers = %d, content %q", round, n, readMarkerFile(t, dir))
		}
	}
}

func TestAHomeThatIsAFileIsRefused(t *testing.T) {
	f := filepath.Join(t.TempDir(), "file")
	os.WriteFile(f, []byte("x"), 0644)
	if err := openHome(f); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("err = %v", err)
	}
}

func TestASymlinkedHomeIsUsable(t *testing.T) {
	// Dotfile setups often symlink ~/.go-dist; the CLI follows it (only purge refuses).
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "home")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := openHome(link); err != nil || !hasMarker(real) {
		t.Fatalf("err = %v, marked = %v", err, hasMarker(real))
	}
}

func TestTheRecheckAdoptsADirectoryMarkedBetweenTheFirstLookAndTheListing(t *testing.T) {
	root := filepath.Join(t.TempDir(), "home")
	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}
	// Another run marks the directory and starts filling it after this run
	// found no marker but before it lists the directory.
	homeTestHook = func() {
		writeMarker(root)
		os.MkdirAll(filepath.Join(root, "versions"), 0755)
		homeTestHook = nil
	}
	t.Cleanup(func() { homeTestHook = nil })
	if err := openHome(root); err != nil {
		t.Fatalf("a directory marked by another run was refused: %v", err)
	}
}

func TestWriteMarkerNeverRewritesAnExistingMarker(t *testing.T) {
	root := t.TempDir()
	if err := writeMarker(root); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-72 * time.Hour)
	os.Chtimes(markerPath(root), old, old)
	before, _ := os.Stat(markerPath(root))
	if err := writeMarker(root); err != nil {
		t.Fatalf("an existing marker is success, got %v", err)
	}
	after, _ := os.Stat(markerPath(root))
	if !after.ModTime().Equal(before.ModTime()) || readMarkerFile(t, root) != "go-dist home\n" {
		t.Fatalf("the marker was rewritten: %v -> %v", before.ModTime(), after.ModTime())
	}
}

func TestTheMarkerIsNeverSeenEmptyOrPartial(t *testing.T) {
	for round := 0; round < 30; round++ {
		root := filepath.Join(t.TempDir(), "home")
		os.MkdirAll(root, 0755)
		stop := make(chan struct{})
		bad := make(chan string, 1)
		go func() { // a reader looking at the marker as fast as it can
			for {
				select {
				case <-stop:
					return
				default:
				}
				if b, err := os.ReadFile(markerPath(root)); err == nil && string(b) != "go-dist home\n" {
					select {
					case bad <- string(b):
					default:
					}
					return
				}
			}
		}()
		done := make(chan struct{}, 8)
		for i := 0; i < 8; i++ {
			go func() { openHome(root); done <- struct{}{} }()
		}
		for i := 0; i < 8; i++ {
			<-done
		}
		close(stop)
		select {
		case got := <-bad:
			t.Fatalf("round %d: the marker was visible as %q", round, got)
		default:
		}
	}
}

func TestWriteMarkerLeavesNoTemporaryFile(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 3; i++ {
		if err := writeMarker(root); err != nil {
			t.Fatal(err)
		}
	}
	if n := entriesOf(t, root); len(n) != 1 || n[0] != homeMarker {
		t.Fatalf("entries: %v", n)
	}
}

func TestADirectoryWithTemporaryFilesAndOtherEntriesIsNotAdopted(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, markerTempPrefix+"1"), []byte("x"), 0644)
	os.WriteFile(filepath.Join(root, "mine.txt"), []byte("x"), 0644)
	if err := openHome(root); err == nil || !strings.Contains(err.Error(), "not a go-dist home") {
		t.Fatalf("err = %v", err)
	}
}

func TestHelpDescribesTheGoDistHome(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := run([]string{"--help"}, &out, &errOut, "/usr/bin"); err != nil {
		t.Fatal(err)
	}
	help := out.String()
	for _, want := range []string{"go-dist home", "~/.go-dist", "GODIST_HOME"} {
		if !strings.Contains(help, want) {
			t.Errorf("--help does not mention %q:\n%s", want, help)
		}
	}
	for _, stale := range []string{"config directory", "Application Support", ".config/go-dist"} {
		if strings.Contains(help, stale) {
			t.Errorf("--help still mentions the old location (%q):\n%s", stale, help)
		}
	}
}
