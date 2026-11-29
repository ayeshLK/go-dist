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
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreListAndUse(t *testing.T) {
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if err = listCommand(s, true, &out, &errOut); err != nil {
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
	if got, err := os.Readlink(filepath.Join(s.bin, "go")); err != nil || got != "../active/bin/go" {
		t.Fatalf("go link = %q, %v", got, err)
	}
	if got, err := os.Readlink(filepath.Join(s.bin, "go1.22.1")); err != nil || got != "../versions/1.22.1/bin/go" {
		t.Fatalf("version link = %q, %v", got, err)
	}
	if got, err := os.Readlink(s.activePath()); err != nil || got != "versions/1.22.1" {
		t.Fatalf("active link = %q, %v", got, err)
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
	if err = listCommand(s, true, &out, &errOut); err != nil {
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
	if _, err := parseVersion("../1.2"); err == nil {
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

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
