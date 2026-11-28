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
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const chain = "../active/bin/go"

// denyWrites makes dir read-only for the test, so creating or replacing
// anything directly inside it fails.
func denyWrites(t *testing.T, dir string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("a read-only directory does not stop root from writing")
	}
	if err := os.Chmod(dir, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0755) })
}

// legacyGoLink points bin/go straight at a version with an absolute link, the
// way an earlier layout did.
func legacyGoLink(t *testing.T, s *store, version string) {
	t.Helper()
	if err := replaceSymlink(filepath.Join(s.versions, version, "bin", "go"), filepath.Join(s.bin, "go")); err != nil {
		t.Fatal(err)
	}
}

func runsAs(t *testing.T, s *store) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(s.bin, "go")) // follows the links, as running go would
	if err != nil {
		return "ERROR: " + err.Error()
	}
	return strings.TrimPrefix(string(b), "stub ")
}

func readlink(t *testing.T, path string) string {
	t.Helper()
	target, err := os.Readlink(path)
	if err != nil {
		t.Fatalf("readlink %s: %v", path, err)
	}
	return target
}

func TestActivationLinksAreRelative(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	if got := readlink(t, s.activePath()); got != "versions/1.26.2" {
		t.Errorf("active -> %q", got)
	}
	if got := readlink(t, filepath.Join(s.bin, "go")); got != chain {
		t.Errorf("bin/go -> %q", got)
	}
	for _, v := range []string{"1.25.0", "1.26.2"} {
		if got := readlink(t, filepath.Join(s.bin, "go"+v)); got != "../versions/"+v+"/bin/go" {
			t.Errorf("bin/go%s -> %q", v, got)
		}
	}
	if runsAs(t, s) != "1.26.2" {
		t.Fatalf("go runs %q", runsAs(t, s))
	}
}

func TestSwitchingTheDefaultLeavesGoUntouched(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	goLink := filepath.Join(s.bin, "go")
	before, err := os.Lstat(goLink)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.use("1.25.0"); err != nil {
		t.Fatal(err)
	}
	after, err := os.Lstat(goLink)
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("bin/go was replaced by a switch: %v", err)
	}
	if readlink(t, goLink) != chain || s.active() != "1.25.0" || runsAs(t, s) != "1.25.0" {
		t.Fatalf("active = %q, go runs %q", s.active(), runsAs(t, s))
	}
	// And back, to show the same link serves every switch.
	if err := s.use("1.26.2"); err != nil || runsAs(t, s) != "1.26.2" {
		t.Fatalf("err = %v, go runs %q", err, runsAs(t, s))
	}
}

func TestTheWholeDirectoryCanBeMoved(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	moved := filepath.Join(t.TempDir(), "elsewhere", "go-dist")
	if err := os.MkdirAll(filepath.Dir(moved), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(s.root, moved); err != nil {
		t.Fatal(err)
	}
	ms, err := newStoreAt(moved)
	if err != nil {
		t.Fatal(err)
	}
	if runsAs(t, ms) != "1.26.2" {
		t.Fatalf("go runs %q after the move", runsAs(t, ms))
	}
	if b, err := os.ReadFile(filepath.Join(ms.bin, "go1.25.0")); err != nil || string(b) != "stub 1.25.0" {
		t.Fatalf("the versioned command does not resolve after the move: %q, %v", b, err)
	}
	if ms.active() != "1.26.2" {
		t.Fatalf("active = %q", ms.active())
	}
	// It is not only readable: switching still works in the new place.
	if err := ms.use("1.25.0"); err != nil || runsAs(t, ms) != "1.25.0" {
		t.Fatalf("err = %v, go runs %q", err, runsAs(t, ms))
	}
}

func TestAFailedSwitchLeavesThePreviousDefaultIntact(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	denyWrites(t, s.root) // active lives here, so replacing it fails
	if err := s.use("1.25.0"); err == nil {
		t.Fatal("expected the switch to fail")
	}
	names, _ := s.installedNames()
	if s.active() != "1.26.2" || runsAs(t, s) != "1.26.2" || readlink(t, filepath.Join(s.bin, "go")) != chain {
		t.Fatalf("the default changed: active = %q, go runs %q", s.active(), runsAs(t, s))
	}
	// list, active, and go all agree on the old default.
	if out := renderInstalled(names, s.active(), ""); !strings.Contains(out, "* go1.26.2") || strings.Contains(out, "* go1.25.0") {
		t.Fatalf("list disagrees: %q", out)
	}
}

func TestUseCreatesTheGoLinkWhenThereIsNone(t *testing.T) {
	s := installedStore(t, "", "1.25.0", "1.26.2") // no default, no bin/go
	if err := s.use("1.25.0"); err != nil {
		t.Fatal(err)
	}
	if readlink(t, filepath.Join(s.bin, "go")) != chain || s.active() != "1.25.0" || runsAs(t, s) != "1.25.0" {
		t.Fatalf("active = %q, go runs %q", s.active(), runsAs(t, s))
	}
}

// --- states left by an earlier layout

func TestEarlierLayoutWithNoActiveKeepsGoRunningWhenTheSwitchFails(t *testing.T) {
	s := installedStore(t, "1.25.0", "1.25.0", "1.26.2")
	if err := os.Remove(s.activePath()); err != nil { // active gone, bin/go straight at 1.25.0
		t.Fatal(err)
	}
	legacyGoLink(t, s, "1.25.0")
	denyWrites(t, s.root)
	if err := s.use("1.26.2"); err == nil {
		t.Fatal("expected the switch to fail")
	}
	// Rewriting bin/go first would have pointed it through a missing active; it must be untouched.
	if got := readlink(t, filepath.Join(s.bin, "go")); got != filepath.Join(s.versions, "1.25.0", "bin", "go") {
		t.Fatalf("bin/go was rewritten to %q", got)
	}
	if runsAs(t, s) != "1.25.0" {
		t.Fatalf("go runs %q, want it to keep running 1.25.0", runsAs(t, s))
	}
}

func TestEarlierLayoutThatDisagreesIsNotChangedBeforeAFailedSwitch(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2", "1.27.0")
	legacyGoLink(t, s, "1.25.0") // go runs 1.25.0 while active names 1.26.2
	denyWrites(t, s.root)
	if err := s.use("1.27.0"); err == nil {
		t.Fatal("expected the switch to fail")
	}
	if runsAs(t, s) != "1.25.0" {
		t.Fatalf("go runs %q: rewriting bin/go first must not have moved it to 1.26.2", runsAs(t, s))
	}
}

func TestConsistentEarlierLayoutIsRewrittenWithoutChangingWhatRuns(t *testing.T) {
	s := installedStore(t, "1.25.0", "1.25.0", "1.26.2")
	legacyGoLink(t, s, "1.25.0") // bin/go and active agree
	denyWrites(t, s.root)
	if err := s.use("1.26.2"); err == nil {
		t.Fatal("expected the switch to fail")
	}
	// It was safe to rewrite first, and doing so changed nothing observable.
	if got := readlink(t, filepath.Join(s.bin, "go")); got != chain {
		t.Fatalf("bin/go -> %q, want the new layout", got)
	}
	if runsAs(t, s) != "1.25.0" || s.active() != "1.25.0" {
		t.Fatalf("go runs %q, active %q", runsAs(t, s), s.active())
	}
}

func TestASuccessfulSwitchRepairsEveryEarlierLayoutState(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, s *store)
	}{
		{"consistent", func(t *testing.T, s *store) { legacyGoLink(t, s, "1.25.0") }},
		{"disagrees with active", func(t *testing.T, s *store) {
			if err := s.use("1.26.2"); err != nil {
				t.Fatal(err)
			}
			legacyGoLink(t, s, "1.25.0")
		}},
		{"active missing", func(t *testing.T, s *store) {
			legacyGoLink(t, s, "1.25.0")
			os.Remove(s.activePath())
		}},
		{"active dangling", func(t *testing.T, s *store) {
			legacyGoLink(t, s, "1.25.0")
			os.Remove(s.activePath())
			if err := os.Symlink("versions/9.9.9", s.activePath()); err != nil {
				t.Fatal(err)
			}
		}},
		{"bin/go missing", func(t *testing.T, s *store) { os.Remove(filepath.Join(s.bin, "go")) }},
	}
	for _, c := range cases {
		s := installedStore(t, "1.25.0", "1.25.0", "1.26.2", "1.27.0")
		c.setup(t, s)
		if err := s.use("1.27.0"); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := readlink(t, filepath.Join(s.bin, "go")); got != chain {
			t.Errorf("%s: bin/go -> %q, want the new layout", c.name, got)
		}
		if s.active() != "1.27.0" || runsAs(t, s) != "1.27.0" {
			t.Errorf("%s: active = %q, go runs %q", c.name, s.active(), runsAs(t, s))
		}
	}
}

func TestADeferredRewriteFailureSaysTheSwitchHappened(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2", "1.27.0")
	legacyGoLink(t, s, "1.25.0") // disagrees with active, so bin/go is rewritten after the swap
	denyWrites(t, s.bin)         // go1.27.0 already exists, so only that rewrite needs bin to be writable
	err := s.use("1.27.0")
	var linkErr *goLinkError
	if !errors.As(err, &linkErr) {
		t.Fatalf("err = %v, want a goLinkError", err)
	}
	for _, want := range []string{"Go 1.27.0 is now the default", "its go command could not be updated", "go-dist use 1.27.0"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if s.active() != "1.27.0" {
		t.Fatalf("the swap should have happened, active = %q", s.active())
	}
	if got := readlink(t, filepath.Join(s.bin, "go")); got != filepath.Join(s.versions, "1.25.0", "bin", "go") {
		t.Fatalf("bin/go = %q, want the earlier-layout link unchanged", got)
	}
}

func TestVersionedCommandIsNormalizedQuietlyWhenItAlreadyResolves(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	link := filepath.Join(s.bin, "go1.25.0")
	// An absolute link from an earlier layout that resolves correctly.
	if err := replaceSymlink(filepath.Join(s.versions, "1.25.0", "bin", "go"), link); err != nil {
		t.Fatal(err)
	}
	changed, err := s.ensureVersionedCommand("1.25.0")
	if err != nil || changed {
		t.Fatalf("changed = %v, err = %v: a link that already resolves must not be reported", changed, err)
	}
	if got := readlink(t, link); got != "../versions/1.25.0/bin/go" {
		t.Fatalf("link = %q, want the relative form", got)
	}
	// A link that resolves to the wrong place is reported as fixed.
	if err := replaceSymlink("../versions/1.26.2/bin/go", link); err != nil {
		t.Fatal(err)
	}
	if changed, err = s.ensureVersionedCommand("1.25.0"); err != nil || !changed {
		t.Fatalf("changed = %v, err = %v: a stale link must be reported", changed, err)
	}
	if b, _ := os.ReadFile(link); string(b) != "stub 1.25.0" {
		t.Fatalf("link runs %q", b)
	}
}

func TestVersionOfLink(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	cases := map[string]string{
		filepath.Join(s.bin, "go1.25.0"): "1.25.0", // relative into versions/
		s.activePath():                   "1.26.2", // relative from the root
		filepath.Join(s.bin, "go"):       "",       // the chain goes through active, not into versions/
	}
	for link, want := range cases {
		if got := s.versionOfLink(link); got != want {
			t.Errorf("versionOfLink(%s) = %q, want %q", filepath.Base(link), got, want)
		}
	}
	// An absolute link, and one that points outside versions/.
	abs := filepath.Join(s.bin, "abs")
	if err := os.Symlink(filepath.Join(s.versions, "1.25.0", "bin", "go"), abs); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(s.bin, "outside")
	if err := os.Symlink(t.TempDir(), outside); err != nil {
		t.Fatal(err)
	}
	if s.versionOfLink(abs) != "1.25.0" || s.versionOfLink(outside) != "" || s.versionOfLink(filepath.Join(s.bin, "missing")) != "" {
		t.Fatal("unexpected versionOfLink results")
	}
}

// --- the wording of activation failures

func fakeRuns(t *testing.T, s *store) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(s.bin, "go"))
	if err != nil {
		return "ERROR: " + err.Error()
	}
	return strings.TrimPrefix(string(b), "fake go ")
}

func TestInstallActivationFailureLeavesTheDefaultUnchanged(t *testing.T) {
	s, _ := fakeFeed(t, feedEntry{version: "1.88.6"}, feedEntry{version: "1.88.7"})
	mustInstall(t, s, "1.88.6") // the default
	// An unreplaceable active (a non-empty directory where the link must go) fails the swap
	// after the download succeeded; the root stays writable so the download itself works.
	if err := os.Remove(s.activePath()); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(s.activePath(), "keep"), "x")
	_, err := s.install("1.88.7")
	if err == nil {
		t.Fatal("expected the activation to fail")
	}
	for _, want := range []string{"Go 1.88.7 was installed but could not be set as the default", "the default is unchanged", "go-dist use 1.88.7"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "partly") {
		t.Errorf("error %q must not claim the default is partly changed", err)
	}
	if !s.isInstalled("1.88.7") {
		t.Fatal("the verified download must stay installed")
	}
	if fi, err := os.Lstat(s.activePath()); err != nil || !fi.IsDir() {
		t.Fatalf("active was touched: %v", err)
	}
}

func TestInstallSaysWhenTheSwitchHappenedButTheGoCommandCouldNotBeUpdated(t *testing.T) {
	s, _ := fakeFeed(t, feedEntry{version: "1.88.5"}, feedEntry{version: "1.88.6"}, feedEntry{version: "1.88.7"})
	mustInstall(t, s, "1.88.5")
	mustInstall(t, s, "1.88.6")  // the default
	legacyGoLink(t, s, "1.88.5") // earlier layout: go runs 1.88.5 while active names 1.88.6
	// The new version's command already exists, so only the final bin/go rewrite needs bin to be writable.
	if err := os.Symlink("../versions/1.88.7/bin/go", filepath.Join(s.bin, "go1.88.7")); err != nil {
		t.Fatal(err)
	}
	denyWrites(t, s.bin)
	_, err := s.install("1.88.7")
	if err == nil {
		t.Fatal("expected the final rewrite to fail")
	}
	for _, want := range []string{"Go 1.88.7 was installed:", "Go 1.88.7 is now the default", "its go command could not be updated", "go-dist use 1.88.7"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	for _, wrong := range []string{"the default is unchanged", "could not be set as the default"} {
		if strings.Contains(err.Error(), wrong) {
			t.Errorf("error %q must not say %q after the switch happened", err, wrong)
		}
	}
	if s.active() != "1.88.7" {
		t.Fatalf("the switch happened, active = %q", s.active())
	}
}

func TestUninstallFallbackFailureLeavesTheDefaultUnchangedAndSaysSo(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	denyWrites(t, s.root) // active lives here, so switching to the fallback fails
	res, err := s.uninstall("1.26.2")
	if err == nil || res.Removed {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	for _, want := range []string{"could not make Go 1.25.0 the default", "Go 1.26.2 was not removed", "the default is unchanged", "go-dist uninstall 1.26.2"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "partly") {
		t.Errorf("error %q must not claim the default is partly changed", err)
	}
	if s.active() != "1.26.2" || runsAs(t, s) != "1.26.2" || !s.isInstalled("1.26.2") {
		t.Fatalf("nothing may change: active = %q, go runs %q", s.active(), runsAs(t, s))
	}
}

func TestUninstallSaysWhenTheFallbackWasActivatedButTheGoCommandCouldNotBeUpdated(t *testing.T) {
	s := installedStore(t, "1.27.0", "1.25.0", "1.26.2", "1.27.0")
	legacyGoLink(t, s, "1.25.0") // earlier layout: go runs 1.25.0 while active names 1.27.0
	denyWrites(t, s.bin)         // go1.26.2 already exists, so only the final bin/go rewrite fails
	res, err := s.uninstall("1.27.0")
	if err == nil || res.Removed {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	for _, want := range []string{"Go 1.27.0 was not removed", "Go 1.26.2 is now the default", "its go command could not be updated", "go-dist use 1.26.2"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	// The switch stands, so the message must not claim the default is unchanged.
	for _, wrong := range []string{"the default is unchanged", "could not make"} {
		if strings.Contains(err.Error(), wrong) {
			t.Errorf("error %q must not say %q after the switch happened", err, wrong)
		}
	}
	if !s.isInstalled("1.27.0") || s.active() != "1.26.2" {
		t.Fatalf("1.27.0 must stay installed and the switch stands: active = %q", s.active())
	}
}

// --- uninstall with the new layout

func TestUninstallingTheDefaultSwitchesWithoutTouchingTheGoLink(t *testing.T) {
	s := installedStore(t, "1.27.0", "1.25.0", "1.26.2", "1.27.0")
	goLink := filepath.Join(s.bin, "go")
	before, _ := os.Lstat(goLink)
	if _, err := s.uninstall("1.27.0"); err != nil {
		t.Fatal(err)
	}
	after, err := os.Lstat(goLink)
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("bin/go must be untouched by the fallback switch: %v", err)
	}
	if s.active() != "1.26.2" || runsAs(t, s) != "1.26.2" || readlink(t, goLink) != chain {
		t.Fatalf("active = %q, go runs %q", s.active(), runsAs(t, s))
	}
}

func TestUninstallingTheDefaultOnAnEarlierLayoutReplacesTheGoLink(t *testing.T) {
	// A consistent earlier layout: bin/go straight at the default, which is then removed
	// while a fallback exists. Activating the fallback must leave the new-layout link.
	s := installedStore(t, "1.27.0", "1.26.2", "1.27.0")
	legacyGoLink(t, s, "1.27.0")
	res, err := s.uninstall("1.27.0")
	if err != nil || res.NewDefault != "1.26.2" {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if got := readlink(t, filepath.Join(s.bin, "go")); got != chain {
		t.Fatalf("bin/go -> %q, want the new-layout link", got)
	}
	if runsAs(t, s) != "1.26.2" || s.active() != "1.26.2" {
		t.Fatalf("go runs %q, active %q", runsAs(t, s), s.active())
	}
}

func TestUninstallingTheLastVersionRemovesBothLinksEvenOnAnEarlierLayout(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		s := installedStore(t, "1.26.2", "1.26.2")
		if legacy {
			legacyGoLink(t, s, "1.26.2")
		}
		if _, err := s.uninstall("1.26.2"); err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{s.activePath(), filepath.Join(s.bin, "go"), filepath.Join(s.bin, "go1.26.2")} {
			if exists(p) {
				t.Errorf("legacy=%v: %s should be gone (a dangling go command must not be left behind)", legacy, p)
			}
		}
	}
}

func TestUninstallingANonDefaultVersionDoesNotRewriteTheGoLink(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	goLink := filepath.Join(s.bin, "go")
	before, _ := os.Lstat(goLink)
	if _, err := s.uninstall("1.25.0"); err != nil {
		t.Fatal(err)
	}
	after, err := os.Lstat(goLink)
	if err != nil || !os.SameFile(before, after) || runsAs(t, s) != "1.26.2" {
		t.Fatalf("err = %v, go runs %q", err, runsAs(t, s))
	}
}
