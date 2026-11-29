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
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// nextDefault chooses the version that becomes the default when the current
// default is removed: the newest stable version by Go's ordering, else the
// newest prerelease, else none. Names that are not Go versions are never chosen.
func nextDefault(names []string) (string, bool) {
	ordered := append([]string(nil), names...)
	sortNewestFirst(ordered)
	prerelease := ""
	for _, name := range ordered {
		v, ok := parseGoVersionOrdered(name)
		if !ok {
			continue // sorted last
		}
		if v.kind == "" {
			return name, true
		}
		if prerelease == "" {
			prerelease = name
		}
	}
	return prerelease, prerelease != ""
}

// errNotInstalled is matched with errors.Is when there is nothing to uninstall.
var errNotInstalled = errors.New("not installed")

type notInstalledError struct{ version string }

func (e *notInstalledError) Error() string        { return "Go " + e.version + " is not installed" }
func (e *notInstalledError) Is(target error) bool { return target == errNotInstalled }

// uninstallResult describes what uninstalling a version did.
type uninstallResult struct {
	Version    string
	Removed    bool   // the version is no longer installed (its files may still need deleting)
	Incomplete bool   // the directory had no toolchain in it
	WasDefault bool   // the version was the machine-wide default
	NewDefault string // the version the default switched to, "" if none
	Repaired   bool   // the default's links were re-pointed to its installed version
}

// pointsInto reports whether the symlink link has a target inside dir.
func pointsInto(link, dir string) bool {
	target, err := os.Readlink(link)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(link), target)
	}
	target = filepath.Clean(target)
	return target == dir || strings.HasPrefix(target, dir+string(os.PathSeparator))
}

// uninstall removes an installed version and its go<version> command, and any
// active or bin/go link that points into it. The directory is renamed into
// tmp/ before its files are deleted, so an interruption never leaves a
// half-deleted toolchain that looks installed. A version with no directory
// returns an error matching errNotInstalled and changes nothing.
func (s *store) uninstall(version string) (uninstallResult, error) {
	v, err := cleanVersion(version)
	if err != nil || strings.HasPrefix(v, ".") {
		return uninstallResult{}, fmt.Errorf("invalid Go version %q", strings.TrimPrefix(strings.TrimSpace(version), "go"))
	}
	s.sweep()
	release, err := s.lock()
	if err != nil {
		return uninstallResult{}, err
	}
	res, removed, err := s.uninstallLocked(v)
	release()
	if err != nil || removed == "" {
		return res, err
	}
	// The slow delete runs after the lock is released: the version is already out
	// of versions/ and nothing points at it.
	if err := removeAllContext(s.context(), removed); err != nil {
		if cerr := s.context().Err(); cerr != nil && errors.Is(err, cerr) {
			return res, fmt.Errorf("Go %s was uninstalled; deleting its files was interrupted, and a later go-dist command removes the rest (%s): %w", v, removed, cerr)
		}
		return res, fmt.Errorf("Go %s was uninstalled but deleting its files failed: %w; the leftover directory %s is safe to delete, and a later go-dist command removes it automatically", v, err, removed)
	}
	return res, nil
}

// uninstallLocked does every state change of an uninstall, for a command that
// holds the lock: validation, default handling, link removal, and the rename of
// the version into tmp/. It returns the renamed path, or "" if nothing was
// removed. It never takes the lock.
func (s *store) uninstallLocked(v string) (uninstallResult, string, error) {
	dir := filepath.Join(s.versions, v)
	fi, err := os.Lstat(dir)
	switch {
	case os.IsNotExist(err):
		return uninstallResult{}, "", &notInstalledError{version: v}
	case err != nil:
		return uninstallResult{}, "", err
	case fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir():
		return uninstallResult{}, "", fmt.Errorf("%q is not a valid installed version", v)
	}
	res := uninstallResult{Version: v, Incomplete: !s.isInstalled(v)}

	// A removed default must leave the machine usable, so the new default is
	// activated before anything is deleted. If that fails nothing is removed.
	if s.active() == v {
		res.WasDefault = true
		names, err := s.installedNames()
		if err != nil {
			return res, "", err
		}
		remaining := make([]string, 0, len(names))
		for _, name := range names {
			if name != v {
				remaining = append(remaining, name)
			}
		}
		if fallback, ok := nextDefault(remaining); ok {
			if err := s.useLocked(fallback); err != nil {
				var linkErr *goLinkError
				if errors.As(err, &linkErr) {
					return res, "", fmt.Errorf("Go %s was not removed: %w", v, err)
				}
				return res, "", fmt.Errorf("could not make Go %s the default, so Go %s was not removed: %w; the default is unchanged; run 'go-dist uninstall %s' to retry", fallback, v, err, v)
			}
			res.NewDefault = fallback
		}
		if res.NewDefault == "" {
			// No fallback: the machine returns to having no default. bin/go now
			// goes through active rather than pointing into the version, so it is
			// removed by name or it would dangle.
			for _, link := range []string{s.activePath(), filepath.Join(s.bin, "go")} {
				if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
					return res, "", err
				}
			}
		}
	} else if pointsInto(filepath.Join(s.bin, "go"), dir) {
		// An inconsistent state: bin/go points at this version while the default
		// is another installed version. Re-point bin/go before removing the stray
		// link, or the default would be left with no go command.
		if active := s.active(); active != "" && active != v && s.isInstalled(active) {
			if err := s.useLocked(active); err != nil {
				var linkErr *goLinkError
				if errors.As(err, &linkErr) {
					return res, "", fmt.Errorf("Go %s was not removed: %w", v, err)
				}
				return res, "", fmt.Errorf("could not repair the default, so Go %s was not removed: %w; the default is unchanged; run 'go-dist use %s' to retry", v, err, active)
			}
			res.Repaired = true
		}
	}

	// Nothing may point into the directory once it is gone.
	for _, link := range []string{s.activePath(), filepath.Join(s.bin, "go"), filepath.Join(s.bin, "go"+v)} {
		if pointsInto(link, dir) {
			if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
				return res, "", err
			}
		}
	}

	// Pick a unique name under tmp/ (reserved by creating and removing a
	// directory, since os.Rename will not replace a directory) and rename the
	// version to it, so versions/ never holds a half-removed toolchain and a
	// leftover is found and swept later by its owner's pid.
	removed, err := s.scratchDir("removed-" + v)
	if err != nil {
		return res, "", err
	}
	if err := os.Remove(removed); err != nil {
		return res, "", err
	}
	if err := os.Rename(dir, removed); err != nil {
		return res, "", err
	}
	res.Removed = true
	return res, removed, nil
}

// removeAllContext removes path like os.RemoveAll but checks ctx before each
// entry, so a signal stops a slow delete promptly. It returns ctx's error when
// cancelled, leaving the remainder in place; any other error is the first one
// met after trying every entry.
func removeAllContext(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	var first error
	for _, e := range entries {
		if err := removeAllContext(ctx, filepath.Join(path, e.Name())); err != nil {
			if ctx.Err() != nil {
				return err
			}
			if first == nil {
				first = err
			}
		}
	}
	if first != nil {
		return first
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
