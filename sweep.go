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
	"strconv"
	"strings"
	"syscall"
	"time"
)

// legacyLeftoverAge is how old an unowned leftover from an earlier build must
// be before the sweep removes it.
const legacyLeftoverAge = 24 * time.Hour

// scratchQuietPeriod is how long a scratch entry whose owner looks dead must
// have gone without a modification before the sweep removes it. Downloads and
// extractions write continuously and the lock wait is far shorter, so a live
// command, in any PID namespace sharing a clock with this one, never goes quiet
// for this long.
const scratchQuietPeriod = 10 * time.Minute

// recentlyModified reports whether anything in path, or path itself, was
// modified after cutoff. It does not follow links and stops at the first recent
// file. A directory's own time changes only when its direct children do, so the
// whole tree is looked at.
func recentlyModified(path string, cutoff time.Time) bool {
	recent := false
	_ = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // vanished or unreadable: judge by what can be seen
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(cutoff) {
			recent = true
			return filepath.SkipAll
		}
		return nil
	})
	return recent
}

// processAlive reports whether a process with this pid exists. EPERM means it
// exists but belongs to someone else, which counts as alive. A zombie counts as
// alive, which only makes the sweep skip an entry. A process in another PID
// namespace, for example a container sharing the go-dist home, cannot be seen
// and reports ESRCH like a dead one, so "not alive" is never enough to remove
// anything: the sweep also requires the entry to have been quiet for
// scratchQuietPeriod, which a live command's writes prevent.
func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return !errors.Is(err, syscall.ESRCH)
}

// ownerPid extracts the pid from a scratch name of the form
// <kind>-<pid>-<random>, where kind may itself contain hyphens (for example
// removed-<version>-<pid>-<random>).
func ownerPid(name string) (int, bool) {
	parts := strings.Split(name, "-")
	if len(parts) < 3 {
		return 0, false
	}
	pid, err := strconv.Atoi(parts[len(parts)-2])
	if err != nil || pid <= 0 {
		return 0, false
	}
	return pid, true
}

// leftoverLinkPid parses the name of a temporary link that replaceSymlink
// creates beside the link it is about to replace: <base>.tmp-<pid>. In the
// config root the only base is "active"; in bin/ it is "go" or a versioned
// command, "go" followed by a digit (so unrelated names that merely start with
// "go" never match). The pid must be all digits.
func leftoverLinkPid(name string, inBin bool) (int, bool) {
	i := strings.LastIndex(name, ".tmp-")
	if i < 0 {
		return 0, false
	}
	base, digits := name[:i], name[i+len(".tmp-"):]
	if digits == "" || strings.Trim(digits, "0123456789") != "" {
		return 0, false
	}
	switch {
	case !inBin && base == "active":
	case inBin && base == "go":
	case inBin && len(base) > 2 && strings.HasPrefix(base, "go") && base[2] >= '0' && base[2] <= '9':
	default:
		return 0, false
	}
	pid, err := strconv.Atoi(digits)
	if err != nil || pid <= 0 {
		return 0, false
	}
	return pid, true
}

// sweep removes scratch that nothing is using. It is best effort, takes no
// lock, and ignores every error, so it can never make a command fail. Three
// rules, applied to different entries so a live command's files are never
// removed:
//
//   - An entry under tmp/ is removed only when its owning process appears to be
//     gone and nothing in it has changed for scratchQuietPeriod. Both are
//     required: the pid test alone cannot see a process in another PID
//     namespace, and the quiet period alone would let a clock that jumps
//     forward remove a running command's files.
//   - A temporary link left by a switch that was killed between writing it and
//     renaming it into place (active.tmp-<pid>, go.tmp-<pid>,
//     go<version>.tmp-<pid>) is removed when its owning process appears to be
//     gone and the link is older than scratchQuietPeriod. Only symlinks with
//     exactly those names are touched.
//   - Leftovers from earlier builds carry no pid (<root>/download-*,
//     versions/.install-*, versions/.uninstall-*) and are removed when more than
//     a day old.
func (s *store) sweep() {
	alive := s.pidAlive
	if alive == nil {
		alive = processAlive
	}
	now := time.Now
	if s.now != nil {
		now = s.now
	}
	if entries, err := os.ReadDir(s.tmpPath()); err == nil {
		for _, e := range entries {
			if pid, ok := ownerPid(e.Name()); ok && !alive(pid) {
				p := filepath.Join(s.tmpPath(), e.Name())
				if !recentlyModified(p, now().Add(-scratchQuietPeriod)) {
					_ = os.RemoveAll(p)
				}
			}
		}
	}
	links := func(dir string, inBin bool) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.Type()&os.ModeSymlink == 0 {
				continue
			}
			if pid, ok := leftoverLinkPid(e.Name(), inBin); ok && !alive(pid) {
				if info, err := e.Info(); err == nil && now().Sub(info.ModTime()) > scratchQuietPeriod {
					_ = os.Remove(filepath.Join(dir, e.Name()))
				}
			}
		}
	}
	links(s.root, false)
	links(s.bin, true)
	legacy := func(dir string, match func(string) bool) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !match(e.Name()) {
				continue
			}
			info, err := e.Info()
			if err != nil || now().Sub(info.ModTime()) <= legacyLeftoverAge {
				continue
			}
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
	legacy(s.root, func(n string) bool { return strings.HasPrefix(n, "download-") })
	legacy(s.versions, func(n string) bool { return strings.HasPrefix(n, ".install-") || strings.HasPrefix(n, ".uninstall-") })
}
