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
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// safeMode reduces an archive mode to what extraction may apply: only the
// permission bits (so no setuid, setgid, sticky, or high bits smuggled into the
// field), no group or other write, and the owner always able to read and write
// files and read, write, and search directories, so a hostile mode can neither
// grant privilege nor make an entry that extraction or cleanup cannot handle.
func safeMode(mode int64, dir bool) os.FileMode {
	m := os.FileMode(mode&0o777) &^ 0o022
	if dir {
		return m | 0o700
	}
	return m | 0o600
}

// errUnsafe is the error for an archive that breaks an extraction rule.
func errUnsafe(format string, a ...any) error {
	return fmt.Errorf("unsafe archive: "+format, a...)
}

// checkNoLinkBeneath rejects an entry whose parent chain, from the extraction
// root down, already contains a symlink or a non-directory, since creating
// anything beneath a link would follow it. With self set, the entry's own path
// is checked too (a directory entry onto an existing link). Components that do
// not exist yet are created by the caller and so cannot be links.
func checkNoLinkBeneath(dest, p string, self bool) error {
	target := filepath.Dir(p)
	if self {
		target = p
	}
	rel, err := filepath.Rel(dest, target)
	if err != nil {
		return errUnsafe("entry outside the extraction directory")
	}
	if rel == "." {
		return nil
	}
	cur := dest
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return errUnsafe("entry beneath the symbolic link %q", strings.TrimPrefix(cur, dest+string(filepath.Separator)))
		}
		if !fi.IsDir() {
			return errUnsafe("entry beneath the file %q", strings.TrimPrefix(cur, dest+string(filepath.Separator)))
		}
	}
	return nil
}

// resolvesInside reports whether path, resolved physically through any links
// already on disk, lies inside root (itself already resolved). A path that does
// not exist yet cannot be resolved and is reported as inside: verifyLinks
// resolves every link once everything is written, which is what catches it.
func resolvesInside(root, path string) bool {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return true
	}
	return resolved == root || strings.HasPrefix(resolved, root+string(filepath.Separator))
}

// verifyLinks requires every symlink under goDir to resolve, physically and
// through any chain of other links, to a path inside goDir itself, the
// directory that gets installed. A lexical check of the target string is not
// enough: it cannot see that s/../.. leaves the tree when s is itself a link.
// goDir is resolved first, since the extraction directory may sit behind a link
// (on macOS the temporary directory is behind /var). A link that cannot be
// resolved (missing target or a loop) is rejected too.
func verifyLinks(goDir string) error {
	root, err := filepath.EvalSymlinks(goDir)
	if err != nil {
		return err
	}
	return filepath.WalkDir(goDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink == 0 {
			return nil
		}
		rel, _ := filepath.Rel(goDir, path)
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return errUnsafe("symbolic link %q does not resolve", rel)
		}
		if resolved != root && !strings.HasPrefix(resolved, root+string(filepath.Separator)) {
			return errUnsafe("symbolic link %q points outside the go directory", rel)
		}
		return nil
	})
}

func extractTarGz(ctx context.Context, file, dest string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		if e := ctx.Err(); e != nil {
			return e
		}
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		name := filepath.Clean(h.Name)
		if name == "." || filepath.IsAbs(name) || name == ".." || strings.HasPrefix(name, ".."+string(filepath.Separator)) {
			return errUnsafe("entry %q has an unsafe path", h.Name)
		}
		p := filepath.Join(dest, name)
		if !strings.HasPrefix(p, dest+string(filepath.Separator)) {
			return errUnsafe("entry %q has an unsafe path", h.Name)
		}
		// Only the go directory is installed, and it must be a real directory.
		if name != "go" && !strings.HasPrefix(name, "go"+string(filepath.Separator)) {
			return errUnsafe("entry %q is outside the go directory", h.Name)
		}
		if name == "go" && h.Typeflag != tar.TypeDir {
			return errUnsafe("the go entry must be a directory")
		}
		if e = checkNoLinkBeneath(dest, p, h.Typeflag == tar.TypeDir); e != nil {
			return e
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if e = os.MkdirAll(p, safeMode(h.Mode, true)); e != nil {
				return e
			}
		case tar.TypeReg, tar.TypeRegA:
			if e = os.MkdirAll(filepath.Dir(p), 0755); e != nil {
				return e
			}
			out, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, safeMode(h.Mode, false))
			if e != nil {
				return e
			}
			_, copyErr := io.Copy(out, tr)
			closeErr := out.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		case tar.TypeSymlink:
			if filepath.IsAbs(h.Linkname) {
				return errUnsafe("symbolic link %q has an absolute target", h.Name)
			}
			// An early, lexical check that the target stays inside the go
			// directory. It is not sufficient on its own (verifyLinks resolves the
			// links physically afterwards), but it refuses an obvious escape before
			// the link exists.
			goDir := filepath.Join(dest, "go")
			if t := filepath.Join(filepath.Dir(p), h.Linkname); t != goDir && !strings.HasPrefix(t, goDir+string(filepath.Separator)) {
				return errUnsafe("symbolic link %q points outside the go directory", h.Name)
			}
			if e = os.MkdirAll(filepath.Dir(p), 0755); e != nil {
				return e
			}
			// Resolve, through the links already on disk, both where the link
			// will live and (when it already exists) what it points at.
			goReal, e := filepath.EvalSymlinks(goDir)
			if e != nil {
				return e
			}
			if !resolvesInside(goReal, filepath.Dir(p)) || !resolvesInside(goReal, filepath.Join(filepath.Dir(p), h.Linkname)) {
				return errUnsafe("symbolic link %q points outside the go directory", h.Name)
			}
			if e = os.Symlink(h.Linkname, p); e != nil {
				return e
			}
		default:
			return fmt.Errorf("unsupported archive entry type %d", h.Typeflag)
		}
	}
	goDir := filepath.Join(dest, "go")
	fi, err := os.Lstat(goDir)
	if err != nil {
		return nil // no go directory; the caller reports a missing toolchain
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return errUnsafe("the go entry is not a real directory")
	}
	return verifyLinks(goDir)
}
