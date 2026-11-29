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
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNextDefault(t *testing.T) {
	cases := []struct {
		name  string
		names []string
		want  string
		ok    bool
	}{
		{"newest stable by number, not by text", []string{"1.9.2", "1.27.4", "1.26.2"}, "1.27.4", true},
		{"unordered input", []string{"1.25.0", "1.26.2", "1.10.8"}, "1.26.2", true},
		{"stable preferred over a newer prerelease", []string{"1.25.0", "1.28rc1"}, "1.25.0", true},
		{"stable preferred over a newer beta", []string{"1.26.2", "1.28beta1", "1.27rc2"}, "1.26.2", true},
		{"prerelease only when nothing stable remains", []string{"1.27rc1", "1.28rc1", "1.28beta2"}, "1.28rc1", true},
		{"patch-less release counts as stable", []string{"1.20", "1.19.13"}, "1.20", true},
		{"names that are not versions are never chosen", []string{"weird", "zeta", "1.25.0"}, "1.25.0", true},
		{"only names that are not versions", []string{"weird", "zeta"}, "", false},
		{"empty", nil, "", false},
	}
	for _, c := range cases {
		input := append([]string(nil), c.names...)
		got, ok := nextDefault(c.names)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: nextDefault(%v) = %q, %v; want %q, %v", c.name, c.names, got, ok, c.want, c.ok)
		}
		for i := range input {
			if c.names[i] != input[i] {
				t.Errorf("%s: the caller's slice was reordered: %v", c.name, c.names)
			}
		}
	}
}

// installedStore returns a store with the given versions "installed" (a bin/go
// file each), with the first one the default as use sets it.
func installedStore(t *testing.T, defaultVersion string, names ...string) *store {
	t.Helper()
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stubVersions(t, s, names...)
	for _, n := range names {
		if err := s.use(n); err != nil { // creates bin/go<n> for each
			t.Fatal(err)
		}
	}
	if defaultVersion != "" {
		if err := s.use(defaultVersion); err != nil {
			t.Fatal(err)
		}
	} else {
		os.Remove(s.activePath())
		os.Remove(filepath.Join(s.bin, "go"))
	}
	return s
}

// unlockLeftovers makes any read-only directory inside tmp/removed-* writable
// so it can be deleted.
func unlockLeftovers(s *store) {
	locked, _ := filepath.Glob(filepath.Join(s.tmpPath(), "removed-*", "locked"))
	for _, l := range locked {
		os.Chmod(l, 0755)
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestUninstallRemovesANonDefaultVersionAndItsCommand(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	res, err := s.uninstall("1.25.0")
	if err != nil {
		t.Fatal(err)
	}
	if res.Version != "1.25.0" || !res.Removed || res.Incomplete {
		t.Fatalf("result = %+v", res)
	}
	if exists(filepath.Join(s.versions, "1.25.0")) || exists(filepath.Join(s.bin, "go1.25.0")) {
		t.Fatal("the version or its command is still there")
	}
	// The other version, its command, and the default are untouched.
	if s.active() != "1.26.2" || !exists(filepath.Join(s.bin, "go1.26.2")) || !s.isInstalled("1.26.2") {
		t.Fatalf("other state changed: active=%q", s.active())
	}
	if b, err := os.ReadFile(filepath.Join(s.bin, "go")); err != nil || string(b) != "stub 1.26.2" {
		t.Fatalf("bin/go = %q, %v", b, err)
	}
	// It is no longer listed as installed, and no hidden leftover remains.
	names, _ := s.installedNames()
	if len(names) != 1 || names[0] != "1.26.2" {
		t.Fatalf("installed = %v", names)
	}
	if entries, _ := os.ReadDir(s.versions); len(entries) != 1 {
		t.Fatalf("leftovers in versions/: %v", entries)
	}
}

func TestUninstallAcceptsAGoPrefix(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	if _, err := s.uninstall("go1.25.0"); err != nil || s.isInstalled("1.25.0") {
		t.Fatalf("err = %v", err)
	}
}

func TestUninstallVersionThatIsNotInstalledChangesNothing(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.26.2")
	_, err := s.uninstall("1.25.0")
	if !errors.Is(err, errNotInstalled) || !strings.Contains(err.Error(), "Go 1.25.0 is not installed") {
		t.Fatalf("err = %v", err)
	}
	if s.active() != "1.26.2" || !s.isInstalled("1.26.2") {
		t.Fatal("state changed")
	}
}

func TestUninstallRefusesNamesThatAreNotRemovable(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.26.2")
	// A hidden leftover and a staging directory must never be removable.
	stubVersions(t, s, ".install-123", ".uninstall-1.2.3-9")
	// A symlink to a real installed directory, and to something outside versions/.
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "precious"), "keep")
	if err := os.Symlink(filepath.Join(s.versions, "1.26.2"), filepath.Join(s.versions, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(s.versions, "escape")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(s.versions, "afile"), "not a directory")
	for _, name := range []string{".install-123", ".uninstall-1.2.3-9", ".", "..", "a/b", `a\b`, "../x", "", "link", "escape", "afile"} {
		if _, err := s.uninstall(name); err == nil || errors.Is(err, errNotInstalled) {
			t.Errorf("uninstall(%q) = %v, want an invalid-version error", name, err)
		}
	}
	for _, p := range []string{filepath.Join(s.versions, ".install-123"), filepath.Join(s.versions, ".uninstall-1.2.3-9"), filepath.Join(s.versions, "link"), filepath.Join(s.versions, "escape"), filepath.Join(s.versions, "afile"), filepath.Join(outside, "precious"), filepath.Join(s.versions, "1.26.2", "bin", "go")} {
		if !exists(p) {
			t.Errorf("%s was removed", p)
		}
	}
}

func TestUninstallRemovesAnIncompleteInstallation(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.26.2")
	// A directory with no toolchain: list never shows it.
	if err := os.MkdirAll(filepath.Join(s.versions, "1.99.0", "pkg"), 0755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(s.versions, "1.99.0", "pkg", "partial"), "x")
	res, err := s.uninstall("1.99.0")
	if err != nil || !res.Removed || !res.Incomplete {
		t.Fatalf("result = %+v, err = %v", res, err)
	}
	if exists(filepath.Join(s.versions, "1.99.0")) || s.active() != "1.26.2" {
		t.Fatal("unexpected state")
	}
}

func TestUninstallRejectsANameThatIsNotAGoVersion(t *testing.T) {
	// A stray directory in versions/ is not a Go version, so go-dist will not act
	// on it by name; it is left for the user to delete.
	s := installedStore(t, "1.26.2", "1.26.2")
	stubVersions(t, s, "weird")
	if _, err := s.uninstall("weird"); err == nil || !strings.Contains(err.Error(), "invalid Go version") {
		t.Fatalf("err = %v", err)
	}
	if !exists(filepath.Join(s.versions, "weird")) {
		t.Fatal("the stray directory was removed")
	}
}

func TestUninstallReportsTheLeftoverWhenDeletingFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a read-only directory does not stop root from deleting")
	}
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	// A read-only subdirectory makes deleting the renamed directory fail.
	locked := filepath.Join(s.versions, "1.25.0", "locked")
	writeFile(t, filepath.Join(locked, "file"), "x")
	if err := os.Chmod(locked, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unlockLeftovers(s); os.Chmod(locked, 0755) })

	res, err := s.uninstall("1.25.0")
	if err == nil {
		t.Fatal("expected a delete failure")
	}
	for _, want := range []string{"Go 1.25.0 was uninstalled", filepath.Join(s.tmpPath(), "removed-1.25.0-"), "safe to delete", "a later go-dist command removes it automatically"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if !res.Removed {
		t.Fatalf("the version is no longer installed even though cleanup failed: %+v", res)
	}
	// The default is valid, the removed version is not listed, and the leftover
	// is in tmp/, not versions/.
	if names, _ := s.installedNames(); len(names) != 1 || names[0] != "1.26.2" {
		t.Fatalf("installed = %v", names)
	}
	if s.active() != "1.26.2" || !s.isInstalled("1.26.2") || exists(filepath.Join(s.bin, "go1.25.0")) {
		t.Fatal("state is not valid")
	}
	if left, _ := filepath.Glob(filepath.Join(s.tmpPath(), "removed-1.25.0-*")); len(left) != 1 {
		t.Fatalf("leftover in tmp/ = %v", left)
	}
	if entries, _ := os.ReadDir(s.versions); len(entries) != 1 {
		t.Fatalf("versions/ holds more than the default: %v", entries)
	}
	// Once the failure is gone and the owner is dead, the next sweep removes it.
	unlockLeftovers(s)
	s.pidAlive = func(int) bool { return false }
	afterQuietPeriod(s)
	s.sweep()
	if left, _ := filepath.Glob(filepath.Join(s.tmpPath(), "removed-*")); len(left) != 0 {
		t.Fatalf("leftover not swept: %v", left)
	}
}

func TestUninstallRemovesLinksPointingIntoTheVersionOnly(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	// A stray link of a different name that points into the removed version is also removed;
	// other links, including ones to other versions, stay.
	if err := os.Symlink(filepath.Join(s.versions, "1.26.2", "bin", "go"), filepath.Join(s.bin, "go1.26.2-alias")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.uninstall("1.25.0"); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(s.bin, "go1.26.2-alias")) || !exists(filepath.Join(s.bin, "go1.26.2")) {
		t.Fatal("links to other versions must stay")
	}
}

func TestUninstallDefaultFallsBackToTheNewestRemaining(t *testing.T) {
	s := installedStore(t, "1.27.4", "1.9.2", "1.10.8", "1.26.2", "1.27.4")
	res, err := s.uninstall("1.27.4")
	if err != nil {
		t.Fatal(err)
	}
	if !res.WasDefault || res.NewDefault != "1.26.2" || !res.Removed {
		t.Fatalf("result = %+v", res)
	}
	if s.active() != "1.26.2" {
		t.Fatalf("active = %q", s.active())
	}
	if b, err := os.ReadFile(filepath.Join(s.bin, "go")); err != nil || string(b) != "stub 1.26.2" {
		t.Fatalf("bin/go = %q, %v", b, err)
	}
	for _, p := range []string{filepath.Join(s.bin, "go1.27.4"), filepath.Join(s.versions, "1.27.4")} {
		if exists(p) {
			t.Fatalf("%s should be gone", p)
		}
	}
	// The fallback is chosen by number: 1.26.2, not 1.9.2 or 1.10.8, and the others stay.
	if !s.isInstalled("1.9.2") || !s.isInstalled("1.10.8") || !exists(filepath.Join(s.bin, "go1.26.2")) {
		t.Fatal("other versions changed")
	}
}

func TestUninstallDefaultPrefersStableOverANewerPrerelease(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2", "1.28rc1")
	res, err := s.uninstall("1.26.2")
	if err != nil || res.NewDefault != "1.25.0" || s.active() != "1.25.0" {
		t.Fatalf("result = %+v, err = %v, active = %q", res, err, s.active())
	}
}

func TestUninstallDefaultFallsBackToAPrereleaseOnlyWhenNothingStableRemains(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.26.2", "1.28rc1", "1.27rc2")
	res, err := s.uninstall("1.26.2")
	if err != nil || res.NewDefault != "1.28rc1" || s.active() != "1.28rc1" {
		t.Fatalf("result = %+v, err = %v, active = %q", res, err, s.active())
	}
}

func TestUninstallTheLastVersionClearsTheDefault(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.26.2")
	res, err := s.uninstall("1.26.2")
	if err != nil {
		t.Fatal(err)
	}
	if !res.WasDefault || res.NewDefault != "" || !res.Removed {
		t.Fatalf("result = %+v", res)
	}
	// Back to the state before any go-dist Go was installed: no default, no go, no versioned command.
	for _, p := range []string{s.activePath(), filepath.Join(s.bin, "go"), filepath.Join(s.bin, "go1.26.2"), filepath.Join(s.versions, "1.26.2")} {
		if exists(p) {
			t.Errorf("%s should be gone", p)
		}
	}
	if s.active() != "" {
		t.Fatalf("active = %q", s.active())
	}
	if names, _ := s.installedNames(); len(names) != 0 {
		t.Fatalf("installed = %v", names)
	}
}

func TestUninstallDefaultWithOnlyNonVersionNamesLeftSetsNoDefault(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.26.2")
	stubVersions(t, s, "weird")
	res, err := s.uninstall("1.26.2")
	if err != nil || res.NewDefault != "" || s.active() != "" || exists(filepath.Join(s.bin, "go")) {
		t.Fatalf("result = %+v, err = %v, active = %q", res, err, s.active())
	}
	if !s.isInstalled("weird") {
		t.Fatal("the other directory must stay")
	}
}

func TestUninstallRemovesNothingWhenTheFallbackCannotBeActivated(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	// A regular file where bin must be makes activation fail.
	if err := os.RemoveAll(s.bin); err != nil {
		t.Fatal(err)
	}
	writeFile(t, s.bin, "not a directory")
	res, err := s.uninstall("1.26.2")
	if err == nil {
		t.Fatal("expected an activation error")
	}
	for _, want := range []string{"could not make Go 1.25.0 the default", "Go 1.26.2 was not removed", "the default is unchanged", "go-dist uninstall 1.26.2"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if res.Removed || !s.isInstalled("1.26.2") || !s.isInstalled("1.25.0") {
		t.Fatalf("nothing may be removed: %+v", res)
	}
}

func TestUninstallRepairsADefaultWhoseGoCommandPointedAtTheRemovedVersion(t *testing.T) {
	// active names 1.26.2 but bin/go points at 1.25.0, which is being removed.
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	if err := replaceSymlink(filepath.Join(s.versions, "1.25.0", "bin", "go"), filepath.Join(s.bin, "go")); err != nil {
		t.Fatal(err)
	}
	res, err := s.uninstall("1.25.0")
	if err != nil {
		t.Fatal(err)
	}
	if res.WasDefault || !res.Repaired || !res.Removed {
		t.Fatalf("result = %+v", res)
	}
	if s.active() != "1.26.2" {
		t.Fatalf("active = %q", s.active())
	}
	// The default works: bin/go exists and runs the default version, and it is now
	// exactly the new-layout link rather than the earlier layout's direct link.
	if b, err := os.ReadFile(filepath.Join(s.bin, "go")); err != nil || string(b) != "stub 1.26.2" {
		t.Fatalf("bin/go = %q, %v: the default must have a working go command", b, err)
	}
	if got, err := os.Readlink(filepath.Join(s.bin, "go")); err != nil || got != "../active/bin/go" {
		t.Fatalf("bin/go -> %q, %v: the repair must leave the new-layout link", got, err)
	}
	if exists(filepath.Join(s.bin, "go1.25.0")) || !exists(filepath.Join(s.bin, "go1.26.2")) {
		t.Fatal("versioned commands are wrong")
	}
}

func TestUninstallDoesNotRepairWhenNothingIsInconsistent(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	res, err := s.uninstall("1.25.0")
	if err != nil || res.Repaired || res.WasDefault {
		t.Fatalf("result = %+v, err = %v", res, err)
	}
}

func TestUninstallWithAStrayGoLinkAndNoUsableDefaultJustClearsIt(t *testing.T) {
	// bin/go points at the removed version and active names nothing installed: no default to repair.
	s := installedStore(t, "", "1.25.0", "1.26.2")
	if err := replaceSymlink(filepath.Join(s.versions, "1.25.0", "bin", "go"), filepath.Join(s.bin, "go")); err != nil {
		t.Fatal(err)
	}
	res, err := s.uninstall("1.25.0")
	if err != nil || res.Repaired || exists(filepath.Join(s.bin, "go")) {
		t.Fatalf("result = %+v, err = %v", res, err)
	}
}

func runUninstall(t *testing.T, s *store, version string) (stdout, stderr string, err error) {
	t.Helper()
	t.Setenv(initEnv, "1") // these tests are about the uninstall output, not the PATH guidance
	var out, errOut bytes.Buffer
	err = uninstallCommand(s, version, &out, &errOut, s.bin+":/usr/bin")
	return out.String(), errOut.String(), err
}

func TestUninstallCommandOutputForANonDefaultVersion(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	out, errOut, err := runUninstall(t, s, "1.25.0")
	if err != nil || out != "Removed Go 1.25.0\n" || errOut != "" {
		t.Fatalf("out = %q, stderr = %q, err = %v", out, errOut, err)
	}
}

func TestUninstallCommandOutputWhenTheDefaultFallsBack(t *testing.T) {
	s := installedStore(t, "1.27.4", "1.27.4", "1.26.2", "1.9.2")
	out, errOut, err := runUninstall(t, s, "1.27.4")
	want := "Removed Go 1.27.4\nUsing Go 1.26.2 as the machine-wide default (was 1.27.4)\n"
	if err != nil || out != want || errOut != "" {
		t.Fatalf("out = %q, stderr = %q, err = %v", out, errOut, err)
	}
}

func TestUninstallCommandOutputForTheLastVersion(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.26.2")
	out, errOut, err := runUninstall(t, s, "1.26.2")
	want := "Removed Go 1.26.2\nNo managed Go distributions remain; no default is set\n"
	if err != nil || out != want || errOut != "" {
		t.Fatalf("out = %q, stderr = %q, err = %v", out, errOut, err)
	}
}

func TestUninstallCommandOutputWhenOnlyStrayDirectoriesRemain(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.26.2")
	stubVersions(t, s, "weird")
	out, _, err := runUninstall(t, s, "1.26.2")
	// A stray directory does not count as a remaining distribution.
	want := "Removed Go 1.26.2\nNo managed Go distributions remain; no default is set\n"
	if err != nil || out != want {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestUninstallCommandOutputForAnIncompleteInstallation(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.26.2")
	if err := os.MkdirAll(filepath.Join(s.versions, "1.99.0"), 0755); err != nil {
		t.Fatal(err)
	}
	out, _, err := runUninstall(t, s, "1.99.0")
	if err != nil || out != "Removed incomplete Go 1.99.0\n" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestUninstallCommandRepairMessage(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	if err := replaceSymlink(filepath.Join(s.versions, "1.25.0", "bin", "go"), filepath.Join(s.bin, "go")); err != nil {
		t.Fatal(err)
	}
	out, _, err := runUninstall(t, s, "1.25.0")
	if err != nil || out != "Removed Go 1.25.0\nRepaired the machine-wide default (Go 1.26.2) so its go command works\n" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestUninstallCommandNotInstalledIsAWarning(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.26.2")
	for _, name := range []string{"1.25.0", "go1.25.0"} {
		out, errOut, err := runUninstall(t, s, name)
		if err != nil || out != "" || !strings.Contains(errOut, "warning: Go ") || !strings.Contains(errOut, "is not installed; nothing to remove") {
			t.Errorf("%s: out = %q, stderr = %q, err = %v", name, out, errOut, err)
		}
	}
	if s.active() != "1.26.2" || !s.isInstalled("1.26.2") {
		t.Fatal("state changed")
	}
}

func TestUninstallCommandInvalidNamesFailAndRemoveNothing(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.26.2")
	for _, name := range []string{".hidden", "a/b", "../x"} {
		out, _, err := runUninstall(t, s, name)
		if err == nil || out != "" {
			t.Errorf("%q: out = %q, err = %v", name, out, err)
		}
	}
	if !s.isInstalled("1.26.2") || s.active() != "1.26.2" {
		t.Fatal("state changed")
	}
}

func TestUninstallCommandActivationFailurePrintsNothingAndErrors(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	if err := os.RemoveAll(s.bin); err != nil {
		t.Fatal(err)
	}
	writeFile(t, s.bin, "not a directory")
	out, errOut, err := runUninstall(t, s, "1.26.2")
	if err == nil || !strings.Contains(err.Error(), "the default is unchanged") || strings.Contains(err.Error(), "partly") || out != "" || errOut != "" {
		t.Fatalf("out = %q, stderr = %q, err = %v", out, errOut, err)
	}
	if !s.isInstalled("1.26.2") {
		t.Fatal("nothing may be removed")
	}
}

func TestUninstallCommandReportsRemovalEvenWhenDeletingTheFilesFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a read-only directory does not stop root from deleting")
	}
	s := installedStore(t, "1.27.4", "1.26.2", "1.27.4")
	locked := filepath.Join(s.versions, "1.27.4", "locked")
	writeFile(t, filepath.Join(locked, "file"), "x")
	if err := os.Chmod(locked, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unlockLeftovers(s); os.Chmod(locked, 0755) })
	out, _, err := runUninstall(t, s, "1.27.4")
	if err == nil || !strings.Contains(err.Error(), "safe to delete") || !strings.Contains(err.Error(), filepath.Join(s.tmpPath(), "removed-1.27.4-")) {
		t.Fatalf("err = %v", err)
	}
	// The user is still told the version is gone and what the default is now.
	if out != "Removed Go 1.27.4\nUsing Go 1.26.2 as the machine-wide default (was 1.27.4)\n" {
		t.Fatalf("out = %q", out)
	}
}

func TestRunUninstallUsageErrorsCreateNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GODIST_HOME", "") // an empty value counts as unset
	for _, args := range [][]string{{"uninstall"}, {"uninstall", "1.2.3", "1.2.4"}, {"uninstall", "--all"}} {
		var out, errOut bytes.Buffer
		err := run(args, &out, &errOut, "/usr/bin")
		if err == nil || err.Error() != "usage: go-dist uninstall <version>" {
			t.Errorf("run(%v) err = %v", args, err)
		}
	}
	if entries, _ := os.ReadDir(home); len(entries) != 0 {
		t.Fatalf("a usage error created files: %v", entries)
	}
}

func TestRunUninstallOfAVersionThatIsNotInstalled(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GODIST_HOME", "") // an empty value counts as unset
	var out, errOut bytes.Buffer
	if err := run([]string{"uninstall", "1.25.0"}, &out, &errOut, "/usr/bin"); err != nil {
		t.Fatalf("err = %v", err)
	}
	if out.Len() != 0 || !strings.Contains(errOut.String(), "warning: Go 1.25.0 is not installed; nothing to remove") {
		t.Fatalf("out = %q, stderr = %q", out.String(), errOut.String())
	}
}

func TestUninstalledVersionIsAvailableAgainInList(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.6", "1.88.7")
	mustInstall(t, s, "1.88.6")
	mustInstall(t, s, "1.88.7") // the default, and the newest
	if _, _, err := runUninstall(t, s, "1.88.7"); err != nil {
		t.Fatal(err)
	}
	out, _, err := runList(t, s, false)
	if err != nil {
		t.Fatal(err)
	}
	// 1.88.7 left Installed (so is not marked there) and is offered again, still marked (latest).
	want := "Installed\n* go1.88.6\n\n" + platformHeader() + "  go1.88  1.88.7 (latest)\n"
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
}
