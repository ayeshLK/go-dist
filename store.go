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
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const releasesURLDefault = "https://go.dev/dl/?mode=json&include=all"

type store struct {
	root, versions, bin       string
	releasesURL, downloadBase string
	httpClient                *http.Client
	releases                  []release        // the official release list, fetched at most once per run
	listDeadline              time.Duration    // total deadline for list's release-list request; zero means listReleaseTimeout
	ctx                       context.Context  // cancelled by a signal; nil means never cancelled
	now                       func() time.Time // injectable clock for the sweep; nil means time.Now
	pidAlive                  func(int) bool   // injectable liveness check for the sweep; nil means processAlive
	notice                    io.Writer        // where the lock-wait notice goes; nil means os.Stderr
	lockHeld                  bool             // this command holds the lock; guards against nested acquisition
	lockPoll, lockNotice      time.Duration    // injectable lock timings; zero means the defaults
	lockWait                  time.Duration
}

// context returns the store's context, never nil.
func (s *store) context() context.Context {
	if s.ctx == nil {
		return context.Background()
	}
	return s.ctx
}

// cancelled returns the context's error if the store's context is done, so an
// I/O error caused by cancellation reads as cancellation; otherwise err.
func (s *store) cancelled(err error) error {
	if cerr := s.context().Err(); cerr != nil {
		return cerr
	}
	return err
}

// newStoreContext returns the store for the user's config directory, whose
// long-running steps stop when ctx is cancelled.
func newStoreContext(ctx context.Context, notice io.Writer) (*store, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	root := filepath.Join(base, "go-dist")
	s, err := newStoreAt(root)
	if err != nil {
		return nil, err
	}
	s.ctx, s.notice = ctx, notice
	return s, nil
}
func newStoreAt(root string) (*store, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	s := &store{root: abs, versions: filepath.Join(abs, "versions"), bin: filepath.Join(abs, "bin")}
	if err = os.MkdirAll(s.versions, 0755); err != nil {
		return nil, err
	}
	if err = os.MkdirAll(s.bin, 0755); err != nil {
		return nil, err
	}
	return s, nil
}
func (s *store) activePath() string { return filepath.Join(s.root, "active") }
func (s *store) active() string {
	target, err := os.Readlink(s.activePath())
	if err != nil {
		return ""
	}
	return filepath.Base(target)
}

// Link layout. Every link is relative to the directory holding it, so the whole
// config directory can be moved:
//
//	active  -> versions/X               the only link a switch replaces
//	bin/go  -> ../active/bin/go         written once; follows the default
//	bin/goX -> ../versions/X/bin/go     per version; deliberately does not follow it
const goChainTarget = "../active/bin/go"

func activeTargetFor(v string) string  { return filepath.Join("versions", v) }
func commandTargetFor(v string) string { return filepath.Join("..", "versions", v, "bin", "go") }

// versionOfLink returns the name of the version directory that the symlink
// points into, or "" if it does not point into versions/. It resolves relative
// targets against the directory holding the link.
func (s *store) versionOfLink(link string) string {
	target, err := os.Readlink(link)
	if err != nil {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(link), target)
	}
	rel, err := filepath.Rel(s.versions, filepath.Clean(target))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return ""
	}
	return strings.Split(rel, string(os.PathSeparator))[0]
}

// goLinkPlan says when bin/go is brought to the new layout relative to the
// swap of active, so that a failure never breaks or changes what go runs.
type goLinkPlan int

const (
	goLinkCurrent      goLinkPlan = iota // already the new link
	goLinkRewriteFirst                   // safe to rewrite before the swap
	goLinkRewriteAfter                   // rewrite only after the swap succeeded
)

// planGoLink decides how to bring bin/go to the new layout. Missing is created
// first, since go was already unavailable. An earlier-layout link straight at a
// version is rewritten first only if active resolves to that same version, so
// the rewrite is invisible. Otherwise (the two disagree, or active is missing or
// dangling) rewriting first would change what go runs or break it, so the swap
// goes first.
func (s *store) planGoLink() goLinkPlan {
	link := filepath.Join(s.bin, "go")
	if target, err := os.Readlink(link); err == nil && target == goChainTarget {
		return goLinkCurrent
	}
	if _, err := os.Lstat(link); os.IsNotExist(err) {
		return goLinkRewriteFirst
	}
	if old := s.versionOfLink(link); old != "" && old == s.versionOfLink(s.activePath()) && s.isInstalled(old) {
		return goLinkRewriteFirst
	}
	return goLinkRewriteAfter
}

// goLinkError reports that active was switched but bin/go, still in an earlier
// layout, could not then be updated.
type goLinkError struct {
	version string
	err     error
}

func (e *goLinkError) Error() string {
	return fmt.Sprintf("Go %s is now the default, but its go command could not be updated: %v; run 'go-dist use %s' to retry", e.version, e.err, e.version)
}
func (e *goLinkError) Unwrap() error { return e.err }

// use makes an installed version the machine-wide default, under the lock. It prepares the
// version's go<version> command and bin/go, then switches by replacing active
// with a single rename, so the default is always the old version or the new one.
func (s *store) use(version string) error {
	v, err := cleanVersion(version)
	if err != nil {
		return err
	}
	release, err := s.lock()
	if err != nil {
		return err
	}
	defer release()
	return s.useLocked(v)
}

// useLocked is use for a cleaned version, run by a command that already holds
// the lock; it never takes it.
func (s *store) useLocked(v string) error {
	target := filepath.Join(s.versions, v)
	if st, err := os.Stat(filepath.Join(target, "bin", "go")); err != nil || st.IsDir() {
		return fmt.Errorf("Go %s is not installed", v)
	}
	if err := os.MkdirAll(s.bin, 0755); err != nil {
		return err
	}
	if _, err := s.ensureVersionedCommand(v); err != nil {
		return err
	}
	goLink := filepath.Join(s.bin, "go")
	plan := s.planGoLink()
	if plan == goLinkRewriteFirst {
		if err := replaceSymlink(goChainTarget, goLink); err != nil {
			return err
		}
	}
	if err := replaceSymlink(activeTargetFor(v), s.activePath()); err != nil {
		return err
	}
	if plan == goLinkRewriteAfter {
		if err := replaceSymlink(goChainTarget, goLink); err != nil {
			return &goLinkError{version: v, err: err}
		}
	}
	return nil
}

func replaceSymlink(target, link string) error {
	tmp := link + fmt.Sprintf(".tmp-%d", os.Getpid())
	_ = os.Remove(tmp)
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, link); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

type artifact struct{ Filename, OS, Arch, Version, SHA256 string }
type release struct {
	Version string
	Stable  bool
	Files   []artifact
}

// Limits on the release-list request. The transport limits apply to every
// request the default client makes and make a dead or blackholed network fail
// within seconds. The total deadlines depend on the caller: list is
// interactive and degrades quickly, while the install paths must keep working
// on slow links. Archive downloads keep the client's long timeout.
const (
	connectTimeout         = 10 * time.Second
	tlsHandshakeTimeout    = 10 * time.Second
	responseHeaderTimeout  = 15 * time.Second
	listReleaseTimeout     = 30 * time.Second
	installReleaseTimeout  = 2 * time.Minute
	archiveDownloadTimeout = 10 * time.Minute
)

// newTransport returns a clone of the default transport, so proxy settings and
// other defaults still apply, with limits that fail fast on a dead network.
func newTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = (&net.Dialer{Timeout: connectTimeout, KeepAlive: 30 * time.Second}).DialContext
	t.TLSHandshakeTimeout = tlsHandshakeTimeout
	t.ResponseHeaderTimeout = responseHeaderTimeout
	return t
}

func (s *store) client() *http.Client {
	if s.httpClient == nil {
		s.httpClient = &http.Client{Transport: newTransport(), Timeout: archiveDownloadTimeout}
	}
	return s.httpClient
}

// releaseList returns the official release list for the install paths,
// allowing a slow link up to installReleaseTimeout.
func (s *store) releaseList() ([]release, error) {
	return s.releaseListWithin(installReleaseTimeout)
}

// releaseListWithin returns the official release list, fetching it on first
// use only, so resolving "latest" and installing it share one request and one
// view of the feed. The deadline covers the whole request, headers and body.
func (s *store) releaseListWithin(d time.Duration) ([]release, error) {
	if s.releases != nil {
		return s.releases, nil
	}
	url := s.releasesURL
	if url == "" {
		url = releasesURLDefault
	}
	ctx, cancel := context.WithTimeout(s.context(), d)
	defer cancel()
	releases, err := fetchReleases(ctx, s.client(), url)
	if err != nil {
		return nil, s.cancelled(err)
	}
	s.releases = releases
	return releases, nil
}

// latest returns the newest stable Go version available for this platform.
func (s *store) latest() (string, error) {
	releases, err := s.releaseList()
	if err != nil {
		return "", err
	}
	return resolveLatest(releases, runtime.GOOS, runtime.GOARCH)
}

// errAlreadyInstalled is matched with errors.Is when a requested version is
// already installed. It is not a failure: nothing is changed.
var errAlreadyInstalled = errors.New("already installed")

type alreadyInstalledError struct{ version string }

func (e *alreadyInstalledError) Error() string        { return "Go " + e.version + " is already installed" }
func (e *alreadyInstalledError) Is(target error) bool { return target == errAlreadyInstalled }

// installResult describes a successful fresh install that is now the default.
type installResult struct {
	Version  string // cleaned version, now the machine-wide default
	Previous string // the earlier default if it is still installed, otherwise empty
}

// installedDefault returns the recorded default only if that version is still
// installed, so a dangling active link is never reported as the previous default.
func (s *store) installedDefault() string {
	active := s.active()
	if active == "" {
		return ""
	}
	if st, err := os.Stat(filepath.Join(s.versions, active, "bin", "go")); err != nil || st.IsDir() {
		return ""
	}
	return active
}

// checkInstallable validates a requested version and the platform, and returns
// the cleaned version.
func checkInstallable(version string) (string, error) {
	if err := ensureSupportedArch(); err != nil {
		return "", err
	}
	v, err := cleanVersion(version)
	if err != nil {
		return "", err
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return "", fmt.Errorf("unsupported operating system %q", runtime.GOOS)
	}
	return v, nil
}

// isInstalled reports whether a version's toolchain is present.
func (s *store) isInstalled(v string) bool {
	_, err := os.Stat(filepath.Join(s.versions, v, "bin", "go"))
	return err == nil
}

// tmpPath is the one directory all scratch lives in. It is on the same
// filesystem as versions/, so the final rename into versions/ stays atomic, and
// versions/ holds only versions. Entries are named <kind>-<pid>-<random> so a
// later run can tell whether the owning process is still alive.
func (s *store) tmpPath() string { return filepath.Join(s.root, "tmp") }

// scratchPrefix is the name prefix for a scratch entry of the given kind.
func scratchPrefix(kind string) string { return fmt.Sprintf("%s-%d-", kind, os.Getpid()) }

func (s *store) ensureTmp() error { return os.MkdirAll(s.tmpPath(), 0700) }

// scratchDir creates a new owner-only scratch directory under tmp/.
func (s *store) scratchDir(kind string) (string, error) {
	if err := s.ensureTmp(); err != nil {
		return "", err
	}
	return os.MkdirTemp(s.tmpPath(), scratchPrefix(kind))
}

// stagedToolchain is a downloaded, verified, extracted toolchain waiting under
// tmp/ to be committed into versions/.
type stagedToolchain struct {
	root    string // the extracted go directory
	scratch string // the directory that owns root; removed by discard
}

// discard removes whatever of the staged copy is left.
func (st *stagedToolchain) discard() { _ = os.RemoveAll(st.scratch) }

// stage downloads a version from the official release list, verifies its
// checksum, and extracts it under tmp/. It needs no lock: it touches nothing
// but scratch. The caller commits the result or discards it.
func (s *store) stage(v string) (*stagedToolchain, error) {
	client := s.client()
	releases, err := s.releaseList()
	if err != nil {
		return nil, err
	}
	selected := selectArtifact(releases, v, runtime.GOOS, runtime.GOARCH)
	if selected == nil {
		return nil, fmt.Errorf("Go %s is unavailable for %s/%s", v, runtime.GOOS, runtime.GOARCH)
	}
	base := s.downloadBase
	if base == "" {
		base = "https://go.dev/dl/"
	}
	url := strings.TrimRight(base, "/") + "/" + selected.Filename
	req, err := http.NewRequestWithContext(s.context(), http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, s.cancelled(fmt.Errorf("download %s: %w", url, err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	if err = s.ensureTmp(); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(s.tmpPath(), scratchPrefix("download"))
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	h := sha256.New()
	if _, err = io.Copy(io.MultiWriter(tmp, h), resp.Body); err != nil {
		tmp.Close()
		return nil, s.cancelled(err)
	}
	if err = tmp.Close(); err != nil {
		return nil, err
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), selected.SHA256) {
		return nil, errors.New("download checksum does not match official release metadata")
	}
	scratch, err := s.scratchDir("extract")
	if err != nil {
		return nil, err
	}
	st := &stagedToolchain{root: filepath.Join(scratch, "go"), scratch: scratch}
	if strings.HasSuffix(selected.Filename, ".zip") {
		err = extractZip(s.context(), tmpName, scratch)
	} else {
		err = extractTarGz(s.context(), tmpName, scratch)
	}
	if err != nil {
		st.discard()
		return nil, s.cancelled(err)
	}
	if fi, e := os.Stat(filepath.Join(st.root, "bin", "go")); e != nil || fi.IsDir() {
		st.discard()
		return nil, errors.New("release archive does not contain a Go toolchain")
	}
	return st, nil
}

// commit renames a staged toolchain into versions/<v>. The caller holds the
// lock and has checked that the version is not installed.
func (s *store) commit(v string, st *stagedToolchain) error {
	if err := os.Rename(st.root, filepath.Join(s.versions, v)); err != nil {
		return err
	}
	st.discard()
	return nil
}

// install downloads and installs a version and makes it the machine-wide
// default, exactly as use does. An already-installed version returns an error
// matching errAlreadyInstalled and changes nothing.
func (s *store) install(version string) (installResult, error) {
	v, err := checkInstallable(version)
	if err != nil {
		return installResult{}, err
	}
	s.sweep()
	if s.isInstalled(v) {
		return installResult{}, &alreadyInstalledError{version: v}
	}
	st, err := s.stage(v)
	if err != nil {
		return installResult{}, err
	}
	defer st.discard()
	// Commit and activate under one acquisition of the lock. Another command may
	// have installed the same version while this one downloaded; the loser
	// discards its staged copy and reports the normal already-installed outcome.
	release, err := s.lock()
	if err != nil {
		return installResult{}, err
	}
	defer release()
	if s.isInstalled(v) {
		return installResult{}, &alreadyInstalledError{version: v}
	}
	if err := s.commit(v, st); err != nil {
		return installResult{}, err
	}
	previous := s.installedDefault()
	if err = s.useLocked(v); err != nil {
		// The verified download stays installed; use is idempotent, so retrying repairs any mixed state.
		// The verified download stays installed. A failed activation leaves the
		// default as it was, unless only the final go-command rewrite failed after
		// the switch, which the error then says.
		var linkErr *goLinkError
		if errors.As(err, &linkErr) {
			return installResult{}, fmt.Errorf("Go %s was installed: %w", v, err)
		}
		return installResult{}, fmt.Errorf("Go %s was installed but could not be set as the default: %w; the default is unchanged; run 'go-dist use %s' to retry", v, err, v)
	}
	return installResult{Version: v, Previous: previous}, nil
}

// ensureVersionedCommand makes bin/go<v> the relative link to the installed
// toolchain, recreating it if it is missing or stale, and reports whether it
// had to fix a link that did not already resolve to the right file. An absolute
// link from an earlier layout that already resolves correctly is rewritten to
// the relative form without being reported. It never touches the default.
func (s *store) ensureVersionedCommand(v string) (bool, error) {
	link := filepath.Join(s.bin, "go"+v)
	want := commandTargetFor(v)
	if current, err := os.Readlink(link); err == nil && current == want {
		return false, nil
	}
	file := filepath.Join(s.versions, v, "bin", "go")
	fixed := true
	if a, errA := filepath.EvalSymlinks(link); errA == nil {
		if b, errB := filepath.EvalSymlinks(file); errB == nil && a == b {
			fixed = false
		}
	}
	if err := os.MkdirAll(s.bin, 0755); err != nil {
		return false, err
	}
	if err := replaceSymlink(want, link); err != nil {
		return false, err
	}
	return fixed, nil
}

// provisionResult describes what provisioning a version did.
type provisionResult struct {
	Version string
	Fetched bool // the toolchain was downloaded and installed
	Linked  bool // the go<version> command was created or repaired
}

// provision makes a version available as a go<version> command without
// changing the machine-wide default: it downloads the toolchain only if it is
// not installed, and creates or repairs only bin/go<version>, never the active
// link or bin/go. Go finds the command through PATH when a project needs it.
func (s *store) provision(version string) (provisionResult, error) {
	v, err := checkInstallable(version)
	if err != nil {
		return provisionResult{}, err
	}
	s.sweep()
	res := provisionResult{Version: v}
	var st *stagedToolchain
	if !s.isInstalled(v) {
		if st, err = s.stage(v); err != nil {
			return provisionResult{}, err
		}
		defer st.discard()
	}
	// Commit and link under one acquisition of the lock, re-checking first: the
	// version may have been installed (or removed) while this one downloaded.
	release, err := s.lock()
	if err != nil {
		return provisionResult{}, err
	}
	defer release()
	if !s.isInstalled(v) {
		if st == nil {
			return provisionResult{}, fmt.Errorf("Go %s was uninstalled by another go-dist command; run the command again", v)
		}
		if err := s.commit(v, st); err != nil {
			return provisionResult{}, err
		}
		res.Fetched = true
	}
	if res.Linked, err = s.ensureVersionedCommand(v); err != nil {
		return provisionResult{}, fmt.Errorf("Go %s is installed but its go%s command could not be created: %w", v, v, err)
	}
	return res, nil
}

// archiveFor returns the release's installable archive for the platform, if any.
func archiveFor(r release, goos, arch string) *artifact {
	for i := range r.Files {
		f := &r.Files[i]
		if f.OS == goos && f.Arch == arch && (strings.HasSuffix(f.Filename, ".tar.gz") || strings.HasSuffix(f.Filename, ".zip")) {
			return f
		}
	}
	return nil
}

func selectArtifact(releases []release, version, goos, arch string) *artifact {
	for _, r := range releases {
		if strings.TrimPrefix(r.Version, "go") != version {
			continue
		}
		return archiveFor(r, goos, arch)
	}
	return nil
}
func fetchReleases(ctx context.Context, c *http.Client, url string) ([]release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	r, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("fetch release list: %s", r.Status)
	}
	var out []release
	err = json.NewDecoder(r.Body).Decode(&out)
	return out, err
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
			return errors.New("unsafe archive path")
		}
		p := filepath.Join(dest, name)
		if !strings.HasPrefix(p, dest+string(filepath.Separator)) {
			return errors.New("unsafe archive path")
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if e = os.MkdirAll(p, os.FileMode(h.Mode)); e != nil {
				return e
			}
		case tar.TypeReg, tar.TypeRegA:
			if e = os.MkdirAll(filepath.Dir(p), 0755); e != nil {
				return e
			}
			out, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, os.FileMode(h.Mode))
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
				return errors.New("unsafe archive symlink")
			}
			if e = os.MkdirAll(filepath.Dir(p), 0755); e != nil {
				return e
			}
			if e = os.Symlink(h.Linkname, p); e != nil {
				return e
			}
		default:
			return fmt.Errorf("unsupported archive entry type %d", h.Typeflag)
		}
	}
	return nil
}
func extractZip(ctx context.Context, file, dest string) error {
	z, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		if err = ctx.Err(); err != nil {
			return err
		}
		name := filepath.Clean(filepath.FromSlash(f.Name))
		if name == "." || filepath.IsAbs(name) || name == ".." || strings.HasPrefix(name, ".."+string(filepath.Separator)) {
			return errors.New("unsafe archive path")
		}
		p := filepath.Join(dest, name)
		if !strings.HasPrefix(p, dest+string(filepath.Separator)) {
			return errors.New("unsafe archive path")
		}
		if f.FileInfo().IsDir() {
			if err = os.MkdirAll(p, 0755); err != nil {
				return err
			}
			continue
		}
		if err = os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return err
		}
		in, e := f.Open()
		if e != nil {
			return e
		}
		out, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, f.Mode())
		if e != nil {
			in.Close()
			return e
		}
		_, copyErr := io.Copy(out, in)
		in.Close()
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
