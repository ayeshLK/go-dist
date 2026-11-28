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

import "testing"

func rel(version string, stable bool, platforms ...string) release {
	r := release{Version: version, Stable: stable}
	for _, p := range platforms {
		var goos, arch string
		switch p {
		case "linux/amd64":
			goos, arch = "linux", "amd64"
		case "darwin/arm64":
			goos, arch = "darwin", "arm64"
		}
		r.Files = append(r.Files, artifact{Filename: version + "." + goos + "-" + arch + ".tar.gz", OS: goos, Arch: arch})
	}
	return r
}

func TestParseGoVersion(t *testing.T) {
	cases := []struct {
		in    string
		want  [3]int
		parts int
		ok    bool
	}{
		{"go1.27.4", [3]int{1, 27, 4}, 3, true},
		{"1.27.4", [3]int{1, 27, 4}, 3, true},
		{"go1.21", [3]int{1, 21, 0}, 2, true},
		{"go1", [3]int{1, 0, 0}, 1, true},
		{"go1.27rc3", [3]int{}, 0, false},
		{"go1.27beta1", [3]int{}, 0, false},
		{"go1.2.3.4", [3]int{}, 0, false},
		{"go1..3", [3]int{}, 0, false},
		{"go", [3]int{}, 0, false},
		{"go-1.2", [3]int{}, 0, false},
		{"", [3]int{}, 0, false},
	}
	for _, c := range cases {
		got, parts, ok := parseGoVersion(c.in)
		if ok != c.ok || (ok && (got != c.want || parts != c.parts)) {
			t.Errorf("parseGoVersion(%q) = %v, %d, %v; want %v, %d, %v", c.in, got, parts, ok, c.want, c.parts, c.ok)
		}
	}
}

func TestResolveLatest(t *testing.T) {
	linux := "linux/amd64"
	mac := "darwin/arm64"
	cases := []struct {
		name     string
		releases []release
		want     string
		wantErr  bool
	}{
		{
			name:     "newest stable, ignoring a newer prerelease",
			releases: []release{rel("go1.28rc1", false, linux), rel("go1.27.4", true, linux), rel("go1.27.3", true, linux)},
			want:     "1.27.4",
		},
		{
			name:     "unordered list",
			releases: []release{rel("go1.26.2", true, linux), rel("go1.27.4", true, linux), rel("go1.25.9", true, linux), rel("go1.27.1", true, linux)},
			want:     "1.27.4",
		},
		{
			name:     "text order and numeric order disagree",
			releases: []release{rel("go1.9.2", true, linux), rel("go1.27.4", true, linux)},
			want:     "1.27.4",
		},
		{
			name:     "text order and numeric order disagree, patch level",
			releases: []release{rel("go1.27.9", true, linux), rel("go1.27.10", true, linux)},
			want:     "1.27.10",
		},
		{
			name:     "go1 and two-component versions",
			releases: []release{rel("go1", true, linux), rel("go1.21", true, linux), rel("go1.20", true, linux)},
			want:     "1.21",
		},
		{
			name:     "tie prefers the form with more components",
			releases: []release{rel("go1.21", true, linux), rel("go1.21.0", true, linux)},
			want:     "1.21.0",
		},
		{
			name:     "tie prefers more components regardless of order",
			releases: []release{rel("go1.21.0", true, linux), rel("go1.21", true, linux)},
			want:     "1.21.0",
		},
		{
			name:     "newest stable lacks a platform archive, older one has it",
			releases: []release{rel("go1.27.4", true, mac), rel("go1.27.3", true, mac), rel("go1.26.9", true, linux)},
			want:     "1.26.9",
		},
		{
			name:     "unparseable stable versions are skipped",
			releases: []release{rel("go1.27rc3", true, linux), rel("go1.26.2", true, linux)},
			want:     "1.26.2",
		},
		{
			name:     "only prereleases",
			releases: []release{rel("go1.28rc1", false, linux), rel("go1.28beta1", false, linux)},
			wantErr:  true,
		},
		{
			name:     "stable flag missing from the feed",
			releases: []release{rel("go1.27.4", false, linux), rel("go1.27.3", false, linux)},
			wantErr:  true,
		},
		{
			name:     "no archive for the platform",
			releases: []release{rel("go1.27.4", true, mac)},
			wantErr:  true,
		},
		{name: "empty list", releases: nil, wantErr: true},
	}
	for _, c := range cases {
		got, err := resolveLatest(c.releases, "linux", "amd64")
		if c.wantErr {
			if err == nil {
				t.Errorf("%s: got %q, want an error", c.name, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

func TestResolveLatestPlatformInErrorMessage(t *testing.T) {
	_, err := resolveLatest([]release{rel("go1.27.4", true, "darwin/arm64")}, "linux", "amd64")
	if err == nil || err.Error() != "no stable Go release is available for linux/amd64" {
		t.Fatalf("err = %v", err)
	}
}
