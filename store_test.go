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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStoreListAndUse(t *testing.T) {
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err = s.list(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No managed Go distributions") {
		t.Fatalf("unexpected empty list: %q", out.String())
	}
	for _, v := range []string{"1.22.1", "1.23.0"} {
		p := filepath.Join(s.versions, v, "bin")
		if err = os.MkdirAll(p, 0755); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(p, "go"), []byte("stub"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.use("1.22.1"); err != nil {
		t.Fatal(err)
	}
	if got := s.active(); got != "1.22.1" {
		t.Fatalf("active = %q", got)
	}
	if got, err := os.Readlink(filepath.Join(s.bin, "go")); err != nil || got != filepath.Join(s.versions, "1.22.1", "bin", "go") {
		t.Fatalf("go link = %q, %v", got, err)
	}
	if got, err := os.Readlink(filepath.Join(s.bin, "go1.22.1")); err != nil || got != filepath.Join(s.versions, "1.22.1", "bin", "go") {
		t.Fatalf("version link = %q, %v", got, err)
	}
	if err = s.use("1.23.0"); err != nil {
		t.Fatal(err)
	}
	if got := s.active(); got != "1.23.0" {
		t.Fatalf("active after switch = %q", got)
	}
	if err = s.use("1.99.0"); err == nil {
		t.Fatal("expected missing version error")
	}
	if got := s.active(); got != "1.23.0" {
		t.Fatalf("failed switch changed active to %q", got)
	}
	out.Reset()
	if err = s.list(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "* go1.23.0") {
		t.Fatalf("active not marked: %q", out.String())
	}
}

func TestRunHelpAndInvalidInput(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := run([]string{"--help"}, &out, &errOut, "/bin"); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"install <version>", "list", "use <version>"} {
		if !strings.Contains(out.String(), command) {
			t.Fatalf("help missing %q", command)
		}
	}
	if err := run([]string{"unknown"}, &out, &errOut, "/bin"); err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := cleanVersion("../1.2"); err == nil {
		t.Fatal("expected invalid version error")
	}
}

func TestPathContains(t *testing.T) {
	dir := t.TempDir()
	if !pathContains("/usr/bin"+string(os.PathListSeparator)+dir, dir) {
		t.Fatal("expected manager bin on PATH")
	}
	if pathContains("/usr/bin", dir) {
		t.Fatal("unexpected manager bin on PATH")
	}
}

func TestSelectArtifact(t *testing.T) {
	releases := []release{{Version: "go1.23.4", Files: []artifact{
		{Filename: "go1.23.4.linux-amd64.tar.gz", OS: "linux", Arch: "amd64"},
		{Filename: "go1.23.4.darwin-arm64.tar.gz", OS: "darwin", Arch: "arm64"},
	}}}
	if got := selectArtifact(releases, "1.23.4", "linux", "amd64"); got == nil || got.Filename != "go1.23.4.linux-amd64.tar.gz" {
		t.Fatalf("unexpected Linux artifact: %#v", got)
	}
	if got := selectArtifact(releases, "1.23.4", "darwin", "arm64"); got == nil || got.Filename != "go1.23.4.darwin-arm64.tar.gz" {
		t.Fatalf("unexpected macOS artifact: %#v", got)
	}
	if got := selectArtifact(releases, "1.23.4", "freebsd", "amd64"); got != nil {
		t.Fatalf("expected unsupported platform, got %#v", got)
	}
	if got := selectArtifact(releases, "9.99", "linux", "amd64"); got != nil {
		t.Fatalf("expected unavailable version, got %#v", got)
	}
}

func TestInstallFromReleaseServer(t *testing.T) {
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tarWriter := tar.NewWriter(gz)
	contents := []byte("fake go executable")
	if err := tarWriter.WriteHeader(&tar.Header{Name: "go/bin/go", Mode: 0755, Size: int64(len(contents)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tarWriter.Write(contents); err != nil {
		t.Fatal(err)
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	checksum := sha256.Sum256(archive.Bytes())
	filename := fmt.Sprintf("go1.88.7.%s-%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	metadata, err := json.Marshal([]release{{Version: "go1.88.7", Files: []artifact{{Filename: filename, OS: runtime.GOOS, Arch: runtime.GOARCH, SHA256: hex.EncodeToString(checksum[:])}}}})
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := []byte("not found")
		status := http.StatusNotFound
		if req.URL.Path == "/releases" {
			body, status = metadata, http.StatusOK
		}
		if req.URL.Path == "/"+filename {
			body, status = archive.Bytes(), http.StatusOK
		}
		return &http.Response{StatusCode: status, Status: fmt.Sprintf("%d %s", status, http.StatusText(status)), Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body)), Request: req}, nil
	})}
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.releasesURL = "https://releases.invalid/releases"
	s.downloadBase = "https://downloads.invalid"
	s.httpClient = client
	if err := s.install("1.88.7"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(s.versions, "1.88.7", "bin", "go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, contents) {
		t.Fatalf("installed contents = %q", got)
	}
	if err := s.install("9.99.99"); err == nil {
		t.Fatal("expected unavailable version error")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
