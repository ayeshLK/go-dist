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
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// assertNoScratch fails if any scratch is left: tmp/ must be empty or absent,
// the root must hold no download files, and versions/ must hold no hidden entry.
func assertNoScratch(t *testing.T, s *store) {
	t.Helper()
	if entries, err := os.ReadDir(s.tmpPath()); err == nil && len(entries) > 0 {
		names := make([]string, len(entries))
		for i, e := range entries {
			names[i] = e.Name()
		}
		t.Errorf("tmp/ is not empty: %v", names)
	}
	rootEntries, err := os.ReadDir(s.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range rootEntries {
		if strings.HasPrefix(e.Name(), "download-") {
			t.Errorf("scratch file %s left in the root", e.Name())
		}
	}
	versionEntries, err := os.ReadDir(s.versions)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range versionEntries {
		if strings.HasPrefix(e.Name(), ".") {
			t.Errorf("hidden entry %s left in versions/", e.Name())
		}
	}
}

// serveArchive makes the store serve body for version v's archive and report
// the checksum of that body, so tests can feed it a corrupt or odd archive.
func serveArchive(s *store, v string, body []byte) {
	sum := sha256.Sum256(body)
	filename := fmt.Sprintf("go%s.%s-%s.tar.gz", v, runtime.GOOS, runtime.GOARCH)
	s.releases = []release{{Version: "go" + v, Stable: true, Files: []artifact{{Filename: filename, OS: runtime.GOOS, Arch: runtime.GOARCH, SHA256: hex.EncodeToString(sum[:])}}}}
	s.httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body)), Request: req}, nil
	})}
}

func tarGz(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range entries {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInstallLeavesNoScratchOnSuccess(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.7")
	mustInstall(t, s, "1.88.7")
	assertNoScratch(t, s)
	if _, err := s.provision("1.88.7"); err != nil {
		t.Fatal(err)
	}
	assertNoScratch(t, s)
}

func TestInstallLeavesNoScratchAfterEachFailure(t *testing.T) {
	good := tarGz(t, map[string]string{"go/bin/go": "x"})
	cases := []struct {
		name  string
		setup func(s *store)
		want  string
	}{
		{"download error", func(s *store) {
			s.httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return nil, errors.New("connection reset")
			})}
			s.releases = []release{{Version: "go1.88.7", Stable: true, Files: []artifact{{Filename: fmt.Sprintf("go1.88.7.%s-%s.tar.gz", runtime.GOOS, runtime.GOARCH), OS: runtime.GOOS, Arch: runtime.GOARCH}}}}
		}, "connection reset"},
		{"checksum mismatch", func(s *store) {
			serveArchive(s, "1.88.7", good)
			s.releases[0].Files[0].SHA256 = strings.Repeat("0", 64)
		}, "checksum"},
		{"bad archive", func(s *store) { serveArchive(s, "1.88.7", []byte("not a gzip stream")) }, ""},
		{"archive without a toolchain", func(s *store) { serveArchive(s, "1.88.7", tarGz(t, map[string]string{"go/readme": "x"})) }, "does not contain a Go toolchain"},
	}
	for _, tc := range cases {
		for _, via := range []string{"install", "provision"} {
			t.Run(tc.name+"/"+via, func(t *testing.T) {
				s := fakeReleaseStore(t, "1.88.7")
				tc.setup(s)
				var err error
				if via == "install" {
					_, err = s.install("1.88.7")
				} else {
					_, err = s.provision("1.88.7")
				}
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("err = %v, want it to contain %q", err, tc.want)
				}
				assertNoScratch(t, s)
				if s.isInstalled("1.88.7") {
					t.Fatal("a failed install left a version behind")
				}
			})
		}
	}
}

func TestScratchIsOwnerOnly(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.7")
	mustInstall(t, s, "1.88.7")
	fi, err := os.Stat(s.tmpPath())
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0700 {
		t.Fatalf("tmp/ mode = %v, want 0700", fi.Mode().Perm())
	}
}

// hookedBody serves data and runs onEOF when it is fully read.
type hookedBody struct {
	r     *bytes.Reader
	onEOF func()
}

func (b *hookedBody) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if err == io.EOF && b.onEOF != nil {
		b.onEOF()
	}
	return n, err
}
func (b *hookedBody) Close() error { return nil }

func TestCancelDuringDownloadStopsPromptlyAndLeavesNothing(t *testing.T) {
	for _, via := range []string{"install", "provision"} {
		t.Run(via, func(t *testing.T) {
			s := fakeReleaseStore(t, "1.88.7")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			s.ctx = ctx
			body := tarGz(t, map[string]string{"go/bin/go": "x"})
			serveArchive(s, "1.88.7", body)
			// The body delivers a first chunk, then blocks like a stalled
			// download until the request's context is cancelled.
			s.httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				pr, pw := io.Pipe()
				go func() {
					_, _ = pw.Write(body[:4])
					<-req.Context().Done()
					_ = pw.CloseWithError(req.Context().Err())
				}()
				return &http.Response{StatusCode: 200, Status: "200 OK", Header: make(http.Header), Body: pr, Request: req}, nil
			})}
			done := make(chan error, 1)
			go func() {
				var err error
				if via == "install" {
					_, err = s.install("1.88.7")
				} else {
					_, err = s.provision("1.88.7")
				}
				done <- err
			}()
			time.Sleep(50 * time.Millisecond)
			cancel()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("err = %v, want context.Canceled", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the download did not stop after cancellation")
			}
			assertNoScratch(t, s)
			if s.isInstalled("1.88.7") {
				t.Fatal("a cancelled install left a version behind")
			}
		})
	}
}

func TestCancelDuringExtractionLeavesNothing(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.7")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.ctx = ctx
	body := tarGz(t, map[string]string{"go/bin/go": "x", "go/a": "a", "go/b": "b"})
	serveArchive(s, "1.88.7", body)
	// Cancel the moment the download is complete, so extraction is what stops.
	s.httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: make(http.Header), Body: &hookedBody{r: bytes.NewReader(body), onEOF: cancel}, Request: req}, nil
	})}
	_, err := s.install("1.88.7")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	assertNoScratch(t, s)
	if s.isInstalled("1.88.7") {
		t.Fatal("a cancelled install left a version behind")
	}
}

func TestCommitAndActivationIgnoreCancellation(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.7")
	ctx, cancel := context.WithCancel(context.Background())
	s.ctx = ctx
	st, err := s.stage("1.88.7")
	if err != nil {
		t.Fatal(err)
	}
	cancel() // the signal arrives after staging, as the commit step begins
	if err := s.commit("1.88.7", st); err != nil {
		t.Fatalf("commit after cancellation: %v", err)
	}
	if err := s.use("1.88.7"); err != nil {
		t.Fatalf("activation after cancellation: %v", err)
	}
	if s.active() != "1.88.7" || !s.isInstalled("1.88.7") {
		t.Fatal("the install did not complete")
	}
	assertNoScratch(t, s)
}

func TestSignalDuringTheFinalDeleteAbandonsItAndLeavesASweepableLeftover(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	writeFile(t, filepath.Join(s.versions, "1.25.0", "pkg", "big"), "x")
	ctx, cancel := context.WithCancel(context.Background())
	s.ctx = ctx
	cancel() // the signal lands once the version is already out of versions/
	res, err := s.uninstall("1.25.0")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want it to wrap context.Canceled", err)
	}
	for _, want := range []string{"was uninstalled", "a later go-dist command removes the rest", filepath.Join(s.tmpPath(), "removed-1.25.0-")} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if !res.Removed || s.isInstalled("1.25.0") || exists(filepath.Join(s.bin, "go1.25.0")) {
		t.Fatalf("the version must stay uninstalled: %+v", res)
	}
	if s.active() != "1.26.2" {
		t.Fatalf("default = %q", s.active())
	}
	left, _ := filepath.Glob(filepath.Join(s.tmpPath(), "removed-1.25.0-*"))
	if len(left) != 1 {
		t.Fatalf("leftover = %v", left)
	}
	s.ctx = nil
	s.pidAlive = func(int) bool { return false }
	afterQuietPeriod(s)
	s.sweep()
	if left, _ := filepath.Glob(filepath.Join(s.tmpPath(), "removed-*")); len(left) != 0 {
		t.Fatalf("leftover not swept: %v", left)
	}
}

func TestSignalDuringUninstallStateChangesStillCompletesThem(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	ctx, cancel := context.WithCancel(context.Background())
	s.ctx = ctx
	cancel()
	res, err := s.uninstall("1.26.2") // removing the default switches to 1.25.0
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if !res.Removed || res.NewDefault != "1.25.0" || s.active() != "1.25.0" {
		t.Fatalf("state changes were cut short: %+v active=%q", res, s.active())
	}
}

func TestRemoveAllContextStopsWhenCancelled(t *testing.T) {
	dir := t.TempDir()
	tree := filepath.Join(dir, "tree")
	writeFile(t, filepath.Join(tree, "a", "f"), "x")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := removeAllContext(ctx, tree); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if !exists(filepath.Join(tree, "a", "f")) {
		t.Fatal("a cancelled delete removed files")
	}
	if err := removeAllContext(context.Background(), tree); err != nil || exists(tree) {
		t.Fatalf("uncancelled delete: %v", err)
	}
	if err := removeAllContext(context.Background(), tree); err != nil {
		t.Fatalf("missing path: %v", err)
	}
}
