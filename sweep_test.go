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
