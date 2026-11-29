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
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// homeEnv names the variable that overrides where go-dist keeps its state.
const homeEnv = "GODIST_HOME"

// goDistHome returns the go-dist home: the directory all of go-dist's state
// (versions, links, scratch, lock) lives in.
//
// GODIST_HOME, when set and non-empty, must be an absolute path. Otherwise the
// home is .go-dist in the user's home directory, which must itself be known and
// absolute: os.UserHomeDir returns a relative HOME as it is, and filepath.Abs
// would then silently anchor the state at the working directory. An empty
// GODIST_HOME counts as unset. The result is cleaned, so a trailing slash is
// ignored. uninstall.sh applies the same rules, except that it does not
// normalise "." and ".." components or repeated slashes inside the path the way
// filepath.Clean does; with a symlink in such a path the two could name different
// directories, which at worst makes a purge refuse, because the marker is required.
func goDistHome() (string, error) {
	if dir := os.Getenv(homeEnv); dir != "" {
		if !filepath.IsAbs(dir) {
			return "", fmt.Errorf("%s must be an absolute path, got %q", homeEnv, dir)
		}
		return filepath.Clean(dir), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine the go-dist home: %w (set %s to an absolute path to choose one)", err, homeEnv)
	}
	if !filepath.IsAbs(home) {
		return "", errors.New("cannot determine the go-dist home: the home directory is not an absolute path (set " + homeEnv + " to an absolute path to choose one)")
	}
	return filepath.Join(home, ".go-dist"), nil
}

// homeMarker is the file that marks a directory as a go-dist home. go-dist
// writes it first, before anything else in the directory, and uninstall.sh
// purges only directories that carry it.
const (
	homeMarker     = ".go-dist-home"
	homeMarkerLine = "go-dist home"
)

// homeTestHook, when set by a test, runs between the first look for the marker
// and the directory listing in openHome.
var homeTestHook func()

// hasMarker reports whether root holds a valid marker: a regular file (not a
// link, and never opened if it is a FIFO or device) whose first line is exactly
// the marker line. The marker is published atomically (see writeMarker), so it
// is never seen half-written.
func hasMarker(root string) bool {
	path := filepath.Join(root, homeMarker)
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	first, _, _ := strings.Cut(string(b), "\n")
	return first == homeMarkerLine
}

// markerTempPrefix names the temporary files writeMarker uses. A crash can leave
// one behind; a directory holding only such files is as good as empty.
const markerTempPrefix = homeMarker + ".tmp-"

// writeMarker publishes the marker atomically: the complete content is written
// to a temporary file in the same directory, which is then hard-linked to the
// marker's name. The link fails if the marker exists, so an existing marker is
// never rewritten (another run having created it first is success), and no
// reader ever sees a marker that is empty or partly written. On a filesystem
// without hard links it falls back to an exclusive create, which is not atomic:
// there, a parallel first run can briefly see an empty marker and refuse the
// home (a rerun succeeds). Such filesystems are rare, and the marker is still
// never rewritten and never adopted over a non-empty unmarked directory.
func writeMarker(root string) error {
	marker := filepath.Join(root, homeMarker)
	f, err := os.CreateTemp(root, markerTempPrefix+"*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, werr := f.WriteString(homeMarkerLine + "\n")
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	err = os.Link(tmp, marker)
	switch {
	case err == nil || errors.Is(err, os.ErrExist):
		return nil
	case errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EPERM):
		g, cerr := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if cerr != nil {
			if errors.Is(cerr, os.ErrExist) {
				return nil
			}
			return cerr
		}
		_, werr := g.WriteString(homeMarkerLine + "\n")
		if cerr := g.Close(); werr == nil {
			werr = cerr
		}
		return werr
	default:
		return err
	}
}

// onlyMarkerTemps reports whether every entry is a leftover temporary marker
// file, so the directory holds nothing of anyone's.
func onlyMarkerTemps(entries []os.DirEntry) bool {
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), markerTempPrefix) {
			return false
		}
	}
	return true
}

// openHome makes root a usable, marked go-dist home, or refuses. The marker is
// the first thing written, and it is published atomically, so the procedure is
// safe against parallel first runs and against a crash at any point:
//
//  1. A directory that holds the marker is used.
//  2. Otherwise a missing directory is created (just the directory), and an
//     empty one, or one holding only leftover temporary marker files, is left as
//     it is; either way the marker is then published, an existing marker
//     counting as success.
//  3. A directory that was non-empty when it was read gets one more look for
//     the marker before it is refused: another run may have marked it between
//     step 1 and the listing. Because the marker is written before anything
//     else, a non-empty directory that go-dist is using always has it.
//
// A non-empty directory without the marker is never adopted, and nothing is
// created in it.
func openHome(root string) error {
	if hasMarker(root) {
		return nil
	}
	if _, err := os.Stat(root); os.IsNotExist(err) {
		if err := os.MkdirAll(root, 0755); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if fi, err := os.Stat(root); err != nil {
		return err
	} else if !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", root)
	}
	if homeTestHook != nil {
		homeTestHook() // lets a test play another run that acts after the first look
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	if len(entries) == 0 || onlyMarkerTemps(entries) {
		return writeMarker(root)
	}
	if hasMarker(root) {
		return nil
	}
	return fmt.Errorf("%s is not empty and is not a go-dist home (it has no %s file); choose another directory with %s or remove it", root, homeMarker, homeEnv)
}
