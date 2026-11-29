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
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// entry is one archive member for building hostile or odd archives.
type entry struct {
	h    tar.Header
	body string
}

func file(name string, mode int64, body string) entry {
	return entry{h: tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: mode}, body: body}
}
func dirEntry(name string, mode int64) entry {
	return entry{h: tar.Header{Name: name, Typeflag: tar.TypeDir, Mode: mode}}
}
func link(name, target string) entry {
	return entry{h: tar.Header{Name: name, Typeflag: tar.TypeSymlink, Linkname: target, Mode: 0777}}
}

// writeArchive writes the entries, in order, to a gzip-compressed tar file in
// a fresh directory and returns its path.
func writeArchive(t *testing.T, entries ...entry) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := e.h
		h.Size = int64(len(e.body))
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "a.tar.gz")
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

// extractInto extracts the archive into a fresh directory and returns it with
// the error.
func extractInto(t *testing.T, archive string) (string, error) {
	t.Helper()
	dest := t.TempDir()
	return dest, extractTarGz(context.Background(), archive, dest)
}

func TestExtractNormalizesModes(t *testing.T) {
	old := syscall.Umask(0) // so only the extractor decides the modes
	t.Cleanup(func() { syscall.Umask(old) })
	cases := []struct {
		name string
		mode int64
		want os.FileMode
	}{
		{"plain executable", 0755, 0755},
		{"plain data file", 0644, 0644},
		{"setuid", 0o4755, 0755},
		{"setgid", 0o2755, 0755},
		{"sticky", 0o1755, 0755},
		{"all special bits", 0o7777, 0755},
		{"high bit that Go would read as setuid", 1<<23 | 0755, 0755},
		{"world writable", 0777, 0755},
		{"group writable", 0664, 0644},
		{"no permissions", 0, 0600},
		{"read-only", 0444, 0644},
	}
	for _, c := range cases {
		t.Run("file/"+c.name, func(t *testing.T) {
			dest, err := extractInto(t, writeArchive(t, file("go/f", c.mode, "x")))
			if err != nil {
				t.Fatal(err)
			}
			fi, err := os.Lstat(filepath.Join(dest, "go", "f"))
			if err != nil {
				t.Fatal(err)
			}
			if fi.Mode() != c.want {
				t.Fatalf("mode = %v, want %v", fi.Mode(), c.want)
			}
		})
	}
	dirCases := []struct {
		name string
		mode int64
		want os.FileMode
	}{
		{"plain", 0755, 0755},
		{"world writable", 0777, 0755},
		{"sticky world writable", 0o1777, 0755},
		{"setgid", 0o2755, 0755},
		{"no permissions", 0, 0700},
		{"read-only", 0444, 0744},
	}
	for _, c := range dirCases {
		t.Run("dir/"+c.name, func(t *testing.T) {
			dest, err := extractInto(t, writeArchive(t, dirEntry("go/d", c.mode)))
			if err != nil {
				t.Fatal(err)
			}
			fi, err := os.Lstat(filepath.Join(dest, "go", "d"))
			if err != nil {
				t.Fatal(err)
			}
			if got := fi.Mode(); got != os.ModeDir|c.want {
				t.Fatalf("mode = %v, want %v", got, os.ModeDir|c.want)
			}
		})
	}
}

func TestExtractedDirectoryWithNoPermissionsStaysUsable(t *testing.T) {
	// A mode-0 directory followed by entries inside it must extract, and the
	// whole tree must be removable afterwards (as scratch cleanup needs).
	dest, err := extractInto(t, writeArchive(t,
		dirEntry("go", 0755),
		dirEntry("go/locked", 0),
		file("go/locked/inner", 0, "x"),
		dirEntry("go/locked/sub", 0),
		file("go/locked/sub/deep", 0, "y"),
	))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "go", "locked", "sub", "deep")); err != nil || string(got) != "y" {
		t.Fatalf("deep file = %q, %v", got, err)
	}
	if err := os.RemoveAll(dest); err != nil {
		t.Fatalf("the extracted tree could not be removed: %v", err)
	}
}

func TestExtractLeavesNoSpecialBits(t *testing.T) {
	dest, err := extractInto(t, writeArchive(t,
		dirEntry("go", 0o7777),
		file("go/a", 0o7777, "x"),
		file("go/b", 1<<23|1<<22|0755, "x"),
	))
	if err != nil {
		t.Fatal(err)
	}
	special := os.ModeSetuid | os.ModeSetgid | os.ModeSticky
	filepath.WalkDir(dest, func(p string, d os.DirEntry, err error) error {
		if err != nil || p == dest {
			return nil
		}
		fi, _ := d.Info()
		if fi.Mode()&special != 0 {
			t.Errorf("%s carries special bits: %v", p, fi.Mode())
		}
		if fi.Mode().Perm()&0o022 != 0 {
			t.Errorf("%s is writable by group or other: %v", p, fi.Mode())
		}
		return nil
	})
}

func TestSafeMode(t *testing.T) {
	cases := []struct {
		mode int64
		dir  bool
		want os.FileMode
	}{
		{0755, false, 0755},
		{0644, false, 0644},
		{0, false, 0600},
		{0o4755, false, 0755},
		{0o2755, true, 0755},
		{0o1777, true, 0755},
		{1<<23 | 0755, false, 0755}, // Go's own setuid bit, smuggled in a large field
		{1<<31 | 0777, true, 0755},  // Go's directory bit
		{-1, false, 0755},           // all bits set
		{0, true, 0700},
		{0444, true, 0744},
	}
	for _, c := range cases {
		if got := safeMode(c.mode, c.dir); got != c.want {
			t.Errorf("safeMode(%#o, dir=%v) = %v, want %v", c.mode, c.dir, got, c.want)
		}
	}
}

// extractContained extracts into <base>/dest and reports the error, failing
// the test if anything at all appears in base outside dest.
func extractContained(t *testing.T, archive string) (dest string, err error) {
	t.Helper()
	base := t.TempDir()
	dest = filepath.Join(base, "dest")
	if e := os.Mkdir(dest, 0755); e != nil {
		t.Fatal(e)
	}
	err = extractTarGz(context.Background(), archive, dest)
	entries, e := os.ReadDir(base)
	if e != nil {
		t.Fatal(e)
	}
	for _, en := range entries {
		if en.Name() != "dest" {
			t.Errorf("%q was written outside the extraction directory", en.Name())
		}
	}
	return dest, err
}

func TestExtractRejectsUnsafeLayoutAndWritesThroughLinks(t *testing.T) {
	cases := []struct {
		name    string
		entries []entry
	}{
		{"absolute name", []entry{file("/tmp/x", 0644, "x")}},
		{"parent climb", []entry{file("go/../../x", 0644, "x")}},
		{"parent only", []entry{file("..", 0644, "x")}},
		{"top-level file outside go", []entry{file("x", 0644, "x")}},
		{"top-level dir outside go", []entry{dirEntry("other", 0755), file("other/x", 0644, "x")}},
		{"name that only starts with go", []entry{file("gopher/x", 0644, "x")}},
		{"go is a file", []entry{file("go", 0644, "x")}},
		{"go is a link to a sibling", []entry{link("go", "other"), file("other/bin/go", 0755, "x")}},
		{"link then file", []entry{link("go/l", "../.."), file("go/l/PWNED", 0644, "x")}},
		{"link then dir", []entry{link("go/l", "../.."), dirEntry("go/l/sub", 0755)}},
		{"link then deeper path", []entry{link("go/l", "../.."), file("go/l/a/b/c", 0644, "x")}},
		{"link then link", []entry{link("go/l", "../.."), link("go/l/m", "x")}},
		{"directory entry onto a contained link", []entry{link("go/l", "."), dirEntry("go/l", 0755)}},
		{"file through a contained link", []entry{dirEntry("go/bin", 0755), link("go/l", "bin"), file("go/l/x", 0644, "x")}},
		{"file through a chain of links", []entry{dirEntry("go/bin", 0755), link("go/a", "bin"), link("go/b", "a"), file("go/b/x", 0644, "x")}},
		{"absolute link target", []entry{link("go/l", "/etc")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := extractContained(t, writeArchive(t, c.entries...))
			if err == nil {
				t.Fatal("the archive was accepted")
			}
		})
	}
}

func TestExtractReportsWhichRuleFailed(t *testing.T) {
	_, err := extractContained(t, writeArchive(t, link("go/l", "../.."), file("go/l/PWNED", 0644, "x")))
	if err == nil || !strings.Contains(err.Error(), "unsafe archive") || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("err = %v", err)
	}
	_, err = extractContained(t, writeArchive(t, file("other/x", 0644, "x")))
	if err == nil || !strings.Contains(err.Error(), "outside the go directory") {
		t.Fatalf("err = %v", err)
	}
	_, err = extractContained(t, writeArchive(t, file("go/f", 0644, "x"), file("go/f/x", 0644, "y")))
	if err == nil || !strings.Contains(err.Error(), "beneath the file") {
		t.Fatalf("err = %v", err)
	}
	_, err = extractContained(t, writeArchive(t, file("go", 0644, "x")))
	if err == nil || !strings.Contains(err.Error(), "the go entry must be a directory") {
		t.Fatalf("err = %v", err)
	}
}

func TestExtractAcceptsAGoodArchive(t *testing.T) {
	dest, err := extractContained(t, writeArchive(t,
		dirEntry("go", 0755),
		dirEntry("go/bin", 0755),
		file("go/bin/go", 0755, "binary"),
		file("go/VERSION", 0644, "go1.2.3"),
		dirEntry("go/src", 0755),
		file("go/src/a/b/c.go", 0644, "package c"), // parent directories made implicitly
	))
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"go/bin/go": "binary", "go/VERSION": "go1.2.3", "go/src/a/b/c.go": "package c"} {
		if got, err := os.ReadFile(filepath.Join(dest, path)); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v", path, got, err)
		}
	}
}

func TestExtractRejectsADuplicateFile(t *testing.T) {
	if _, err := extractContained(t, writeArchive(t, file("go/f", 0644, "a"), file("go/f", 0644, "b"))); err == nil {
		t.Fatal("a file written twice was accepted")
	}
}

func TestExtractRejectsLinksThatLeaveTheToolchain(t *testing.T) {
	cases := []struct {
		name    string
		entries []entry
		want    string
	}{
		{"escaping link", []entry{dirEntry("go", 0755), link("go/l", "../..")}, "points outside the go directory"},
		{"link to the extraction directory", []entry{dirEntry("go", 0755), link("go/l", "..")}, "points outside the go directory"},
		{"chained links", []entry{link("go/s", "."), link("go/t", "s/../..")}, "points outside the go directory"},
		{"chain through a directory link", []entry{dirEntry("go/d", 0755), link("go/s", "d"), link("go/t", "s/../../..")}, "points outside the go directory"},
		{"dangling link", []entry{dirEntry("go", 0755), link("go/l", "missing")}, "does not resolve"},
		{"link loop", []entry{link("go/a", "b"), link("go/b", "a")}, "does not resolve"},
		{"self loop", []entry{link("go/a", "a")}, "does not resolve"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := extractContained(t, writeArchive(t, c.entries...))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to contain %q", err, c.want)
			}
		})
	}
}

func TestExtractKeepsLinksThatStayInsideTheToolchain(t *testing.T) {
	dest, err := extractContained(t, writeArchive(t,
		dirEntry("go", 0755),
		dirEntry("go/bin", 0755),
		file("go/bin/go", 0755, "binary"),
		link("go/gocmd", "bin/go"),     // to a file
		link("go/binlink", "bin"),      // to a directory
		link("go/self", "."),           // to the toolchain directory itself
		link("go/bin/up", "../bin/go"), // climbs and returns
		link("go/chain", "gocmd"),      // to another link
	))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []string{"gocmd", "chain", "bin/up"} {
		if got, err := os.ReadFile(filepath.Join(dest, "go", l)); err != nil || string(got) != "binary" {
			t.Errorf("link %s = %q, %v", l, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "go", "binlink", "go")); err != nil {
		t.Errorf("directory link does not work: %v", err)
	}
}

func TestVerifyLinksIgnoresATargetThatExistsOutsideGo(t *testing.T) {
	// A link into a sibling of go/ is rejected even though its target exists,
	// including a sibling whose name merely starts with "go".
	for _, sibling := range []string{"other", "gopher"} {
		t.Run(sibling, func(t *testing.T) {
			base := t.TempDir()
			for _, d := range []string{"go", sibling} {
				if err := os.MkdirAll(filepath.Join(base, d), 0755); err != nil {
					t.Fatal(err)
				}
			}
			writeFile(t, filepath.Join(base, sibling, "x"), "x")
			if err := os.Symlink("../"+sibling+"/x", filepath.Join(base, "go", "l")); err != nil {
				t.Fatal(err)
			}
			err := verifyLinks(filepath.Join(base, "go"))
			if err == nil || !strings.Contains(err.Error(), "points outside the go directory") {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestExtractWorksWhenTheExtractionDirectoryIsBehindALink(t *testing.T) {
	// As on macOS, where the temporary directory is reached through a link.
	base := t.TempDir()
	real := filepath.Join(base, "real")
	if err := os.Mkdir(real, 0755); err != nil {
		t.Fatal(err)
	}
	via := filepath.Join(base, "via")
	if err := os.Symlink(real, via); err != nil {
		t.Fatal(err)
	}
	good := writeArchive(t, dirEntry("go", 0755), dirEntry("go/bin", 0755), file("go/bin/go", 0755, "x"), link("go/gocmd", "bin/go"))
	if err := extractTarGz(context.Background(), good, via); err != nil {
		t.Fatalf("a contained link was rejected: %v", err)
	}
	bad := writeArchive(t, dirEntry("go", 0755), link("go/l", "../.."))
	dest2 := filepath.Join(base, "real2")
	if err := os.Mkdir(dest2, 0755); err != nil {
		t.Fatal(err)
	}
	via2 := filepath.Join(base, "via2")
	if err := os.Symlink(dest2, via2); err != nil {
		t.Fatal(err)
	}
	if err := extractTarGz(context.Background(), bad, via2); err == nil {
		t.Fatal("an escaping link was accepted")
	}
}

func TestExtractRejectsUnsupportedEntryTypes(t *testing.T) {
	for name, typeflag := range map[string]byte{
		"hard link": tar.TypeLink, "character device": tar.TypeChar, "block device": tar.TypeBlock, "fifo": tar.TypeFifo,
	} {
		t.Run(name, func(t *testing.T) {
			e := entry{h: tar.Header{Name: "go/x", Typeflag: typeflag, Linkname: "go/bin/go", Mode: 0644}}
			_, err := extractContained(t, writeArchive(t, dirEntry("go", 0755), file("go/bin/go", 0755, "x"), e))
			if err == nil || !strings.Contains(err.Error(), "unsupported archive entry type") {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestOnlyTarArchivesAreInstallable(t *testing.T) {
	zip := artifact{Filename: "go1.88.7." + runtime.GOOS + "-" + runtime.GOARCH + ".zip", OS: runtime.GOOS, Arch: runtime.GOARCH}
	tgz := artifact{Filename: "go1.88.7." + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz", OS: runtime.GOOS, Arch: runtime.GOARCH}
	if got := archiveFor(release{Version: "go1.88.7", Files: []artifact{zip}}, runtime.GOOS, runtime.GOARCH); got != nil {
		t.Fatalf("a zip-only release has an archive: %+v", got)
	}
	if got := archiveFor(release{Version: "go1.88.7", Files: []artifact{zip, tgz}}, runtime.GOOS, runtime.GOARCH); got == nil || got.Filename != tgz.Filename {
		t.Fatalf("the tar archive was not chosen: %+v", got)
	}
	// Through install, a release with only a zip is reported unavailable.
	s := fakeReleaseStore(t, "1.88.7")
	s.releases = []release{{Version: "go1.88.7", Stable: true, Files: []artifact{zip}}}
	_, err := s.install("1.88.7")
	if err == nil || !strings.Contains(err.Error(), "is unavailable for") {
		t.Fatalf("err = %v", err)
	}
	assertNoScratch(t, s)
}

func archiveBytes(t *testing.T, entries ...entry) []byte {
	t.Helper()
	b, err := os.ReadFile(writeArchive(t, entries...))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// storeInBase returns a store at <base>/store serving body as version 1.88.7,
// and base, so tests can check that nothing lands beside the store.
func storeInBase(t *testing.T, body []byte) (*store, string) {
	t.Helper()
	base := t.TempDir()
	s, err := newStoreAt(filepath.Join(base, "store"))
	if err != nil {
		t.Fatal(err)
	}
	serveArchive(s, "1.88.7", body)
	return s, base
}

func TestHostileArchivesInstallNothingAndLeaveNothing(t *testing.T) {
	hostile := []struct {
		name    string
		entries []entry
	}{
		{"parent climb", []entry{file("go/../../x", 0644, "x")}},
		{"outside go", []entry{file("go/bin/go", 0755, "x"), file("other/x", 0644, "x")}},
		{"go is a link", []entry{link("go", "other"), file("other/bin/go", 0755, "x")}},
		{"link then file, shallow", []entry{link("go/l", "../.."), file("go/l/PWNED", 0644, "x")}},
		{"link then file, deep", []entry{link("go/l", "../../../.."), file("go/l/PWNED", 0644, "x")}},
		{"escaping link beside a good toolchain", []entry{file("go/bin/go", 0755, "x"), link("go/escape", "../..")}},
		{"chained links", []entry{file("go/bin/go", 0755, "x"), link("go/s", "."), link("go/t", "s/../..")}},
		{"dangling link", []entry{file("go/bin/go", 0755, "x"), link("go/l", "missing")}},
		{"link into a sibling", []entry{file("go/bin/go", 0755, "x"), link("go/l", "../other/x")}},
		{"hard link", []entry{file("go/bin/go", 0755, "x"), {h: tar.Header{Name: "go/h", Typeflag: tar.TypeLink, Linkname: "go/bin/go"}}}},
		{"device", []entry{file("go/bin/go", 0755, "x"), {h: tar.Header{Name: "go/dev", Typeflag: tar.TypeChar}}}},
	}
	for _, c := range hostile {
		for _, via := range []string{"install", "provision"} {
			t.Run(c.name+"/"+via, func(t *testing.T) {
				s, base := storeInBase(t, archiveBytes(t, c.entries...))
				var err error
				if via == "install" {
					_, err = s.install("1.88.7")
				} else {
					_, err = s.provision("1.88.7")
				}
				if err == nil {
					t.Fatal("a hostile archive was installed")
				}
				if s.isInstalled("1.88.7") || exists(filepath.Join(s.versions, "1.88.7")) {
					t.Fatal("a version was left behind")
				}
				if s.active() != "" {
					t.Fatalf("the default changed to %q", s.active())
				}
				assertNoScratch(t, s)
				outside, _ := os.ReadDir(base)
				if len(outside) != 1 || outside[0].Name() != "store" {
					t.Fatalf("something was written beside the store: %v", outside)
				}
			})
		}
	}
}

func TestGoodArchiveWithAContainedLinkInstalls(t *testing.T) {
	s, _ := storeInBase(t, archiveBytes(t,
		dirEntry("go", 0755),
		dirEntry("go/bin", 0755),
		file("go/bin/go", 0755, "fake go 1.88.7"),
		link("go/gocmd", "bin/go"),
	))
	if _, err := s.install("1.88.7"); err != nil {
		t.Fatalf("install: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(s.versions, "1.88.7", "gocmd")); err != nil || string(got) != "fake go 1.88.7" {
		t.Fatalf("the contained link does not work after install: %q, %v", got, err)
	}
	if s.active() != "1.88.7" {
		t.Fatalf("active = %q", s.active())
	}
	assertNoScratch(t, s)
}

func TestErrorsAreUniform(t *testing.T) {
	cases := []struct {
		name    string
		entries []entry
		want    string
	}{
		{"absolute entry name", []entry{file("/tmp/x", 0644, "x")}, "unsafe archive: entry \"/tmp/x\" has an unsafe path"},
		{"parent-climbing name", []entry{file("go/../../x", 0644, "x")}, "unsafe archive: entry \"go/../../x\" has an unsafe path"},
		{"absolute link target", []entry{dirEntry("go", 0755), link("go/l", "/etc")}, "unsafe archive: symbolic link \"go/l\" has an absolute target"},
		{"link that leaves go in its text", []entry{dirEntry("go", 0755), link("go/l", "../..")}, "unsafe archive: symbolic link \"go/l\" points outside the go directory"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := extractContained(t, writeArchive(t, c.entries...))
			if err == nil || err.Error() != c.want {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestAnObviouslyEscapingLinkIsNeverCreated(t *testing.T) {
	dest, err := extractContained(t, writeArchive(t, dirEntry("go", 0755), link("go/l", "../..")))
	if err == nil {
		t.Fatal("the archive was accepted")
	}
	if _, err := os.Lstat(filepath.Join(dest, "go", "l")); err == nil {
		t.Fatal("the escaping link was created before being refused")
	}
}

func TestALinkWhoseTextLeavesGoIsRefusedEvenIfItResolvesInside(t *testing.T) {
	// go/s -> d/sub, so go/t -> s/../../x resolves physically to go/x, inside
	// the toolchain, but its text climbs out of go/ before coming back. The
	// early lexical check refuses it; no real release has such a link.
	entries := []entry{
		dirEntry("go/d/sub", 0755),
		file("go/x", 0644, "x"),
		link("go/s", "d/sub"),
		link("go/t", "s/../../x"),
	}
	_, err := extractContained(t, writeArchive(t, entries...))
	if err == nil || !strings.Contains(err.Error(), "points outside the go directory") {
		t.Fatalf("err = %v", err)
	}
}

func TestResolvesInside(t *testing.T) {
	base := t.TempDir()
	mk := func(p string) {
		if err := os.MkdirAll(filepath.Join(base, p), 0755); err != nil {
			t.Fatal(err)
		}
	}
	mk("go/bin")
	mk("other")
	mk("gopher")
	writeFile(t, filepath.Join(base, "go", "bin", "go"), "x")
	writeFile(t, filepath.Join(base, "other", "x"), "x")
	symlink(t, "../other", filepath.Join(base, "go", "out"))        // to a sibling
	symlink(t, "../gopher", filepath.Join(base, "go", "lookalike")) // to a sibling sharing the prefix
	symlink(t, "bin", filepath.Join(base, "go", "in"))              // inside
	real, err := filepath.EvalSymlinks(filepath.Join(base, "go"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		path string
		want bool
	}{
		{"the root itself", "go", true},
		{"a file inside", "go/bin/go", true},
		{"through an inside link", "go/in/go", true},
		{"through a link to a sibling", "go/out/x", false},
		{"to a sibling directory", "go/out", false},
		{"a lookalike sibling", "go/lookalike", false},
		{"a path that does not exist yet", "go/missing/x", true},
	}
	for _, c := range cases {
		if got := resolvesInside(real, filepath.Join(base, c.path)); got != c.want {
			t.Errorf("%s: resolvesInside(%q) = %v, want %v", c.name, c.path, got, c.want)
		}
	}
}

func TestALinkThatClimbsThroughAnotherLinkIsRejected(t *testing.T) {
	// go/s -> . and go/t -> s/../x: the text stays inside go/, but physically
	// go/t points above it (and nothing is there), so the archive is refused.
	_, err := extractContained(t, writeArchive(t, dirEntry("go", 0755), link("go/s", "."), link("go/t", "s/../x")))
	if err == nil {
		t.Fatal("the archive was accepted")
	}
}

func TestAnEntryWithTheOldRegularFileTypeflagExtracts(t *testing.T) {
	// tar.TypeRegA is deprecated: readers report such an entry as tar.TypeReg, so
	// extraction needs no case for it.
	dest, err := extractInto(t, writeArchive(t, entry{h: tar.Header{Name: "go/old", Typeflag: tar.TypeRegA, Mode: 0644}, body: "x"}))
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "go", "old")); err != nil || string(b) != "x" {
		t.Fatalf("content = %q, err = %v", b, err)
	}
}

func TestExtractedFilesGetTheTimeTheyAreWrittenNotTheArchiveTime(t *testing.T) {
	// The sweep judges a live extraction by the newest modification time in its
	// tree. Release archives carry old header times, so if extraction ever
	// preserved them, a running extraction would look ancient and be swept.
	old := time.Date(2012, 3, 28, 0, 0, 0, 0, time.UTC)
	dest, err := extractInto(t, writeArchive(t,
		entry{h: tar.Header{Name: "go/f", Typeflag: tar.TypeReg, Mode: 0644, ModTime: old}, body: "x"},
		entry{h: tar.Header{Name: "go/d", Typeflag: tar.TypeDir, Mode: 0755, ModTime: old}},
	))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"f", "d"} {
		info, err := os.Stat(filepath.Join(dest, "go", name))
		if err != nil {
			t.Fatal(err)
		}
		if time.Since(info.ModTime()) > time.Minute {
			t.Errorf("go/%s has the archive's time %v, not the time it was written", name, info.ModTime())
		}
	}
}
