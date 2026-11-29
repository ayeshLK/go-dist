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

// processAlive reports whether a process with this pid exists. EPERM means it
// exists but belongs to someone else, which counts as alive. It cannot see
// processes in another PID namespace and treats a zombie as alive; both only
// make the sweep skip an entry, which is the safe direction.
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
//   - An entry under tmp/ is removed only when its owning process is gone.
//     Age is never used, so a clock that jumps forward cannot make a running
//     command's files look old.
//   - A temporary link left by a switch that was killed between writing it and
//     renaming it into place (active.tmp-<pid>, go.tmp-<pid>,
//     go<version>.tmp-<pid>) is removed when its owning process is gone. Only
//     symlinks with exactly those names are touched.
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
				_ = os.RemoveAll(filepath.Join(s.tmpPath(), e.Name()))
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
				_ = os.Remove(filepath.Join(dir, e.Name()))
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
