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
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// deadPid returns the pid of a process that has exited.
func deadPid(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

// afterQuietPeriod moves the store's clock past scratchQuietPeriod, so scratch
// created now counts as quiet without the test waiting or ageing every file.
func afterQuietPeriod(s *store) {
	s.now = func() time.Time { return time.Now().Add(scratchQuietPeriod + time.Minute) }
}

func mkScratch(t *testing.T, path string, age time.Duration) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(path, "inner"), 0755); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-age)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

func TestSweepRemovesEntriesOfDeadOwnersOnly(t *testing.T) {
	s := fakeReleaseStore(t)
	dead := deadPid(t)
	if err := s.ensureTmp(); err != nil {
		t.Fatal(err)
	}
	deadDir := filepath.Join(s.tmpPath(), fmt.Sprintf("extract-%d-1", dead))
	deadRemoved := filepath.Join(s.tmpPath(), fmt.Sprintf("removed-1.2.3-%d-77", dead))
	liveDir := filepath.Join(s.tmpPath(), fmt.Sprintf("extract-%d-2", os.Getpid()))
	odd := filepath.Join(s.tmpPath(), "unrelated")
	for _, p := range []string{deadDir, deadRemoved, liveDir, odd} {
		mkScratch(t, p, 0)
	}
	afterQuietPeriod(s)
	s.sweep()
	if exists(deadDir) || exists(deadRemoved) {
		t.Error("an entry of a dead owner was not swept")
	}
	if !exists(liveDir) {
		t.Error("an entry of a live owner was removed")
	}
	if !exists(odd) {
		t.Error("an entry without a pid was removed")
	}
}

func TestSweepNeverUsesAgeForPidNamedEntries(t *testing.T) {
	s := fakeReleaseStore(t)
	if err := s.ensureTmp(); err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(s.tmpPath(), fmt.Sprintf("download-%d-9", os.Getpid()))
	mkScratch(t, live, 72*time.Hour)
	// A clock that has jumped far forward must not matter either.
	s.now = func() time.Time { return time.Now().Add(400 * 24 * time.Hour) }
	s.sweep()
	if !exists(live) {
		t.Fatal("a live command's old-looking scratch was removed")
	}
}

func TestSweepTreatsPermissionDeniedAsAlive(t *testing.T) {
	s := fakeReleaseStore(t)
	if err := s.ensureTmp(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(s.tmpPath(), "extract-424242-1")
	mkScratch(t, p, 0)
	s.pidAlive = func(int) bool { return true }
	s.sweep()
	if !exists(p) {
		t.Fatal("entry removed although its owner counts as alive")
	}
	if processAlive(1) != true {
		t.Fatal("pid 1 must count as alive (EPERM or success)")
	}
}

func TestSweepRemovesOldLegacyLeftoversOnly(t *testing.T) {
	s := fakeReleaseStore(t)
	oldDL := filepath.Join(s.root, "download-111")
	newDL := filepath.Join(s.root, "download-222")
	oldInstall := filepath.Join(s.versions, ".install-111")
	newInstall := filepath.Join(s.versions, ".install-222")
	oldUninstall := filepath.Join(s.versions, ".uninstall-1.2.3-111")
	real := filepath.Join(s.versions, "1.2.3")
	mkScratch(t, oldDL, 30*time.Hour)
	mkScratch(t, newDL, time.Hour)
	mkScratch(t, oldInstall, 30*time.Hour)
	mkScratch(t, newInstall, time.Hour)
	mkScratch(t, oldUninstall, 30*time.Hour)
	mkScratch(t, real, 30*time.Hour)
	s.sweep()
	for _, p := range []string{oldDL, oldInstall, oldUninstall} {
		if exists(p) {
			t.Errorf("old leftover %s was not swept", p)
		}
	}
	for _, p := range []string{newDL, newInstall, real} {
		if !exists(p) {
			t.Errorf("%s was removed", p)
		}
	}
}

func TestSweepToleratesVanishedEntryAndMissingDirs(t *testing.T) {
	s := fakeReleaseStore(t)
	s.sweep() // no tmp/ yet
	if err := s.ensureTmp(); err != nil {
		t.Fatal(err)
	}
	dead := deadPid(t)
	p := filepath.Join(s.tmpPath(), fmt.Sprintf("extract-%d-1", dead))
	mkScratch(t, p, 0)
	// The entry disappears between listing and removal: model it with a
	// liveness check that removes the entry itself.
	s.pidAlive = func(int) bool { _ = os.RemoveAll(p); return false }
	s.sweep()
}

func TestCommandsSweepFirst(t *testing.T) {
	dead := deadPid(t)
	for _, name := range []string{"install", "provision", "uninstall"} {
		t.Run(name, func(t *testing.T) {
			s := fakeReleaseStore(t, "1.88.7")
			mustInstall(t, s, "1.88.7")
			p := filepath.Join(s.tmpPath(), fmt.Sprintf("extract-%d-1", dead))
			mkScratch(t, p, 0)
			afterQuietPeriod(s)
			switch name {
			case "install":
				_, _ = s.install("1.88.7")
			case "provision":
				_, _ = s.provision("1.88.7")
			default:
				_, _ = s.uninstall("1.88.7")
			}
			if exists(p) {
				t.Fatalf("%s did not sweep", name)
			}
		})
	}
}

func TestLeftoverLinkNames(t *testing.T) {
	cases := []struct {
		name  string
		inBin bool
		pid   int
		ok    bool
	}{
		{"active.tmp-123", false, 123, true},
		{"go.tmp-123", true, 123, true},
		{"go1.26.2.tmp-45", true, 45, true},
		{"go1.27rc1.tmp-7", true, 7, true},
		{"active.tmp-123", true, 0, false}, // active is only a root link
		{"go.tmp-123", false, 0, false},    // go is only a bin link
		{"gofmt.tmp-123", true, 0, false},  // not go<digit>
		{"go.tmp-abc", true, 0, false},
		{"go.tmp-", true, 0, false},
		{"go.tmp--5", true, 0, false},
		{"go.tmp-+5", true, 0, false},
		{"go.tmp-0", true, 0, false},
		{"go", true, 0, false},
		{"active", false, 0, false},
		{"other.tmp-123", false, 0, false},
	}
	for _, c := range cases {
		pid, ok := leftoverLinkPid(c.name, c.inBin)
		if pid != c.pid || ok != c.ok {
			t.Errorf("leftoverLinkPid(%q, bin=%v) = %d, %v; want %d, %v", c.name, c.inBin, pid, ok, c.pid, c.ok)
		}
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestSweepRemovesDeadOwnersLinkLeftovers(t *testing.T) {
	s := fakeReleaseStore(t)
	dead := deadPid(t)
	d := fmt.Sprintf(".tmp-%d", dead)
	links := []string{
		filepath.Join(s.root, "active"+d),
		filepath.Join(s.bin, "go"+d),
		filepath.Join(s.bin, "go1.26.2"+d),
	}
	for _, l := range links {
		symlink(t, "versions/nowhere", l) // dangling, as an interrupted switch leaves it
	}
	afterQuietPeriod(s)
	s.sweep()
	for _, l := range links {
		if _, err := os.Lstat(l); err == nil {
			t.Errorf("dead owner's link %s was not removed", l)
		}
	}
}

func TestSweepKeepsLiveOwnersAndUnrelatedEntries(t *testing.T) {
	s := fakeReleaseStore(t)
	dead := deadPid(t)
	live := fmt.Sprintf(".tmp-%d", os.Getpid())
	deadSuffix := fmt.Sprintf(".tmp-%d", dead)
	keep := []string{
		filepath.Join(s.root, "active"+live),           // live owner
		filepath.Join(s.bin, "go"+live),                // live owner
		filepath.Join(s.bin, "go1.26.2"+live),          // live owner
		filepath.Join(s.bin, "gofmt"+deadSuffix),       // not go<digit>
		filepath.Join(s.bin, "active"+deadSuffix),      // active is a root-only link
		filepath.Join(s.root, "go"+deadSuffix),         // go is a bin-only link
		filepath.Join(s.bin, "go.tmp-notapid"),         // suffix is not a pid
		filepath.Join(s.bin, "tool"+deadSuffix),        // other name
		filepath.Join(s.versions, "active"+deadSuffix), // wrong directory
	}
	for _, k := range keep {
		symlink(t, "x", k)
	}
	// A regular file and a directory with a matching name are never removed.
	regular := filepath.Join(s.bin, "go"+deadSuffix)
	writeFile(t, regular, "user data")
	dir := filepath.Join(s.root, "active"+deadSuffix)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	keep = append(keep, regular, dir)
	s.sweep()
	for _, k := range keep {
		if _, err := os.Lstat(k); err != nil {
			t.Errorf("%s was removed", k)
		}
	}
}

func TestSweepTreatsLinkOwnerPermissionDeniedAsAlive(t *testing.T) {
	s := fakeReleaseStore(t)
	l := filepath.Join(s.bin, "go.tmp-424242")
	symlink(t, "x", l)
	s.pidAlive = func(int) bool { return true }
	s.sweep()
	if _, err := os.Lstat(l); err != nil {
		t.Fatal("link removed although its owner counts as alive")
	}
}

func TestSweepToleratesAVanishedLink(t *testing.T) {
	s := fakeReleaseStore(t)
	l := filepath.Join(s.bin, fmt.Sprintf("go.tmp-%d", deadPid(t)))
	symlink(t, "x", l)
	s.pidAlive = func(int) bool { _ = os.Remove(l); return false }
	s.sweep()
}

func TestCommandsSweepLinkLeftoversFirst(t *testing.T) {
	dead := deadPid(t)
	for _, name := range []string{"install", "provision", "uninstall"} {
		t.Run(name, func(t *testing.T) {
			s := fakeReleaseStore(t, "1.88.7")
			mustInstall(t, s, "1.88.7")
			l := filepath.Join(s.bin, fmt.Sprintf("go.tmp-%d", dead))
			symlink(t, "x", l)
			afterQuietPeriod(s)
			switch name {
			case "install":
				_, _ = s.install("1.88.7")
			case "provision":
				_, _ = s.provision("1.88.7")
			default:
				_, _ = s.uninstall("1.88.7")
			}
			if _, err := os.Lstat(l); err == nil {
				t.Fatalf("%s did not remove the leftover link", name)
			}
		})
	}
}

// setTreeTimes sets the modification time of path and everything under it.
func setTreeTimes(t *testing.T, path string, when time.Time) {
	t.Helper()
	var paths []string
	_ = filepath.WalkDir(path, func(p string, _ os.DirEntry, _ error) error { paths = append(paths, p); return nil })
	for i := len(paths) - 1; i >= 0; i-- { // children first, so a directory keeps its time
		if err := os.Chtimes(paths[i], when, when); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSweepKeepsADeadLookingOwnersRecentlyWrittenFiles(t *testing.T) {
	// A process in another PID namespace cannot be seen, so its pid looks dead.
	s := fakeReleaseStore(t)
	if err := s.ensureTmp(); err != nil {
		t.Fatal(err)
	}
	s.pidAlive = func(int) bool { return false }
	p := filepath.Join(s.tmpPath(), "extract-424242-1")
	deep := filepath.Join(p, "go", "pkg", "tool")
	if err := os.MkdirAll(deep, 0755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(deep, "compile"), "x")
	setTreeTimes(t, p, time.Now().Add(-time.Hour))
	// The directories are old; only a file deep inside was written just now.
	if err := os.Chtimes(filepath.Join(deep, "compile"), time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	s.sweep()
	if !exists(p) {
		t.Fatal("an entry still being written was swept")
	}
	// Once that file goes quiet too, the entry is removed.
	setTreeTimes(t, p, time.Now().Add(-time.Hour))
	s.sweep()
	if exists(p) {
		t.Fatal("an entry quiet for an hour was not swept")
	}
}

func TestSweepNeedsBothADeadOwnerAndAQuietEntry(t *testing.T) {
	s := fakeReleaseStore(t)
	if err := s.ensureTmp(); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		alive bool
		age   time.Duration
		swept bool
	}{
		{"dead and quiet", false, scratchQuietPeriod + time.Minute, true},
		{"dead but recent", false, scratchQuietPeriod - time.Minute, false},
		{"alive and quiet", true, 72 * time.Hour, false},
		{"alive and recent", true, 0, false},
	}
	for i, c := range cases {
		p := filepath.Join(s.tmpPath(), fmt.Sprintf("extract-%d-%d", 424200+i, i))
		mkScratch(t, p, 0)
		setTreeTimes(t, p, time.Now().Add(-c.age))
		alive := c.alive
		s.pidAlive = func(int) bool { return alive }
		s.sweep()
		if exists(p) == c.swept {
			t.Errorf("%s: exists = %v, want swept = %v", c.name, exists(p), c.swept)
		}
		_ = os.RemoveAll(p)
	}
}

func TestSweepKeepsARecentLinkOfADeadLookingOwner(t *testing.T) {
	s := fakeReleaseStore(t)
	l := filepath.Join(s.bin, "go.tmp-424242")
	symlink(t, "x", l)
	s.pidAlive = func(int) bool { return false }
	s.sweep() // the link was created just now
	if _, err := os.Lstat(l); err != nil {
		t.Fatal("a recent link of a dead-looking owner was removed")
	}
	afterQuietPeriod(s)
	s.sweep()
	if _, err := os.Lstat(l); err == nil {
		t.Fatal("a link older than the quiet period was kept")
	}
}

func TestSweepIsFooledByAForeignClockThatLags(t *testing.T) {
	// The documented limit of the quiet period: it compares the writer's file
	// times with this machine's clock. A writer whose clock is more than the
	// quiet period behind (a virtual machine that has just resumed) looks idle
	// although it is writing, and its entry is swept. This test pins that limit.
	s := fakeReleaseStore(t)
	if err := s.ensureTmp(); err != nil {
		t.Fatal(err)
	}
	s.pidAlive = func(int) bool { return false }
	p := filepath.Join(s.tmpPath(), "extract-424242-1")
	mkScratch(t, p, 0)
	laggingNow := time.Now().Add(-(scratchQuietPeriod + 5*time.Minute))
	setTreeTimes(t, p, laggingNow) // stamped by the lagging clock, "just now" for the writer
	s.sweep()
	if exists(p) {
		t.Fatal("the documented clock-skew limit no longer holds; update the design and README")
	}
}

func TestSweepKeepsALiveOwnersLinksEvenWhenOld(t *testing.T) {
	s := fakeReleaseStore(t)
	l := filepath.Join(s.bin, fmt.Sprintf("go.tmp-%d", os.Getpid()))
	symlink(t, "x", l)
	afterQuietPeriod(s)
	s.sweep()
	if _, err := os.Lstat(l); err != nil {
		t.Fatal("an old link of a live owner was removed")
	}
}

func TestTheQuietPeriodIsTenMinutes(t *testing.T) {
	// The spec, the README, and go-dist help all say ten minutes.
	if scratchQuietPeriod != 10*time.Minute {
		t.Fatalf("scratchQuietPeriod = %v; the documented value is ten minutes", scratchQuietPeriod)
	}
}
