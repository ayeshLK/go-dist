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
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeReleaseStore returns a store whose release metadata and downloads are
// served in memory for the given versions. Each fake toolchain's go binary
// contains "fake go <version>".
func fakeReleaseStore(t *testing.T, versions ...string) *store {
	t.Helper()
	archives := map[string][]byte{} // request path -> archive
	var releases []release
	for _, v := range versions {
		var archive bytes.Buffer
		gz := gzip.NewWriter(&archive)
		tw := tar.NewWriter(gz)
		contents := []byte("fake go " + v)
		if err := tw.WriteHeader(&tar.Header{Name: "go/bin/go", Mode: 0755, Size: int64(len(contents)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(contents); err != nil {
			t.Fatal(err)
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(archive.Bytes())
		filename := fmt.Sprintf("go%s.%s-%s.tar.gz", v, runtime.GOOS, runtime.GOARCH)
		archives["/"+filename] = archive.Bytes()
		releases = append(releases, release{Version: "go" + v, Files: []artifact{{Filename: filename, OS: runtime.GOOS, Arch: runtime.GOARCH, SHA256: hex.EncodeToString(sum[:])}}})
	}
	metadata, err := json.Marshal(releases)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body, status := []byte("not found"), http.StatusNotFound
		if req.URL.Path == "/releases" {
			body, status = metadata, http.StatusOK
		} else if a, ok := archives[req.URL.Path]; ok {
			body, status = a, http.StatusOK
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
	return s
}

func mustInstall(t *testing.T, s *store, version string) installResult {
	t.Helper()
	res, err := s.install(version)
	if err != nil {
		t.Fatalf("install %s: %v", version, err)
	}
	return res
}

func TestInstallMakesFreshVersionTheDefault(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.7")
	res := mustInstall(t, s, "1.88.7")
	if res.Version != "1.88.7" || res.Previous != "" {
		t.Fatalf("result = %+v", res)
	}
	got, err := os.ReadFile(filepath.Join(s.versions, "1.88.7", "bin", "go"))
	if err != nil || string(got) != "fake go 1.88.7" {
		t.Fatalf("installed contents = %q, %v", got, err)
	}
	if s.active() != "1.88.7" {
		t.Fatalf("active = %q", s.active())
	}
	for _, name := range []string{"go", "go1.88.7"} {
		b, err := os.ReadFile(filepath.Join(s.bin, name))
		if err != nil || string(b) != "fake go 1.88.7" {
			t.Fatalf("%s does not resolve to the installed toolchain: %q, %v", name, b, err)
		}
	}
}

func TestInstallReportsPreviousDefault(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.6", "1.88.7")
	mustInstall(t, s, "1.88.6")
	res := mustInstall(t, s, "1.88.7")
	if res.Previous != "1.88.6" || s.active() != "1.88.7" {
		t.Fatalf("result = %+v, active = %q", res, s.active())
	}
	// The earlier version stays installed and keeps its versioned command.
	if _, err := os.Stat(filepath.Join(s.bin, "go1.88.6")); err != nil {
		t.Fatalf("previous versioned command missing: %v", err)
	}
}

func TestInstallIgnoresDanglingPreviousDefault(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.7")
	if err := os.Symlink(filepath.Join(s.versions, "1.0.0"), s.activePath()); err != nil {
		t.Fatal(err)
	}
	res := mustInstall(t, s, "1.88.7")
	if res.Previous != "" || s.active() != "1.88.7" {
		t.Fatalf("result = %+v, active = %q", res, s.active())
	}
}

func TestInstallAlreadyInstalledChangesNothing(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.6", "1.88.7")
	mustInstall(t, s, "1.88.6")
	mustInstall(t, s, "1.88.7")
	_, err := s.install("1.88.6")
	if !errors.Is(err, errAlreadyInstalled) {
		t.Fatalf("err = %v, want errAlreadyInstalled", err)
	}
	if s.active() != "1.88.7" {
		t.Fatalf("re-install changed the default to %q", s.active())
	}
}

func TestInstallUnavailableVersionLeavesDefault(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.7")
	mustInstall(t, s, "1.88.7")
	if _, err := s.install("9.99.99"); err == nil || errors.Is(err, errAlreadyInstalled) {
		t.Fatalf("err = %v, want an unavailable-version error", err)
	}
	if s.active() != "1.88.7" {
		t.Fatalf("failed install changed the default to %q", s.active())
	}
}

func TestInstallActivationFailureKeepsVersionAndExplains(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.7")
	// A regular file where bin must be makes activation fail after a good download.
	if err := os.RemoveAll(s.bin); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.bin, []byte("not a directory"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := s.install("1.88.7")
	if err == nil {
		t.Fatal("expected an activation error")
	}
	for _, want := range []string{"was installed", "partly changed", "go-dist use 1.88.7"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not contain %q", err, want)
		}
	}
	if _, statErr := os.Stat(filepath.Join(s.versions, "1.88.7", "bin", "go")); statErr != nil {
		t.Fatalf("verified download was not kept: %v", statErr)
	}
}

func TestInstallCommandMessages(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.6", "1.88.7")
	var out, errOut bytes.Buffer

	// First install: no previous default, PATH guidance after the default message.
	if err := installCommand(s, "go1.88.6", &out, &errOut, "/usr/bin"); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, "Installed Go 1.88.6 in "+s.versions) || strings.Contains(text, "(was") {
		t.Fatalf("first install output = %q", text)
	}
	using := strings.Index(text, "Using Go 1.88.6 as the machine-wide default\n")
	guidance := strings.Index(text, "Add "+s.bin+" to PATH")
	if using < 0 || guidance < using {
		t.Fatalf("expected the default message before PATH guidance: %q", text)
	}
	if errOut.Len() != 0 {
		t.Fatalf("unexpected stderr %q", errOut.String())
	}

	// Second install names the previous default; no guidance when bin is on PATH.
	out.Reset()
	if err := installCommand(s, "1.88.7", &out, &errOut, s.bin); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Using Go 1.88.7 as the machine-wide default (was 1.88.6)") || strings.Contains(out.String(), "to PATH") {
		t.Fatalf("second install output = %q", out.String())
	}

	// Re-install: success, warning on stderr only, default unchanged.
	out.Reset()
	errOut.Reset()
	if err := installCommand(s, "1.88.6", &out, &errOut, s.bin); err != nil {
		t.Fatalf("re-install must succeed, got %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("re-install wrote to stdout: %q", out.String())
	}
	for _, want := range []string{"warning:", "already installed", "go-dist use 1.88.6"} {
		if !strings.Contains(errOut.String(), want) {
			t.Fatalf("warning %q does not contain %q", errOut.String(), want)
		}
	}
	if s.active() != "1.88.7" {
		t.Fatalf("re-install changed the default to %q", s.active())
	}

	// Other failures stay errors.
	if err := installCommand(s, "9.99.99", &out, &errOut, s.bin); err == nil {
		t.Fatal("unavailable version must return an error")
	}
}
