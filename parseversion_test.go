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
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseVersionAccepts(t *testing.T) {
	for in, want := range map[string]string{
		"1.25.0":      "1.25.0",
		"go1.25.0":    "1.25.0",
		"  1.25.0\n":  "1.25.0",
		" go1.25.0 ":  "1.25.0",
		"1.20":        "1.20", // before Go 1.21 a release has no patch
		"1.0":         "1.0",
		"1.27rc1":     "1.27rc1",
		"1.21rc3":     "1.21rc3",
		"1.9.2rc2":    "1.9.2rc2", // a patch together with a prerelease
		"1.20rc3":     "1.20rc3",
		"1.9beta1":    "1.9beta1",
		"1.999999.99": "1.999999.99",
	} {
		got, err := parseVersion(in)
		if err != nil || got != want {
			t.Errorf("parseVersion(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestParseVersionRejects(t *testing.T) {
	for _, in := range []string{
		"", " ", "go", "gogo1.25.0", "1", "1rc1", "go1", "../x", ".hidden", "1.25/0", `1.25\0`,
		"1.25.0.1", "1.x", "latest", "weird", "1.25.0 rc1", "1.25.0\n1.26.0", "1..2", "1.-2.0",
		"1.1234567.0", "1234567.1.0", "1." + strings.Repeat("9", 5000),
	} {
		if got, err := parseVersion(in); err == nil || !strings.Contains(err.Error(), "invalid Go version") {
			t.Errorf("parseVersion(%q) = %q, %v; want an invalid-version error", in, got, err)
		}
	}
}

func TestParseVersionHintForAMissingPatch(t *testing.T) {
	for _, in := range []string{"1.26", "go1.21", "1.99"} {
		_, err := parseVersion(in)
		if err == nil {
			t.Fatalf("parseVersion(%q) accepted a version that is never a release", in)
		}
		for _, want := range []string{"invalid Go version", "patch number", "go-dist list", strings.TrimPrefix(in, "go") + ".0"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("parseVersion(%q): %q lacks %q", in, err, want)
			}
		}
	}
	for _, in := range []string{"1.20", "1.19", "1.27rc1", "1.26.0", "1.26rc2"} {
		if _, err := parseVersion(in); err != nil {
			t.Errorf("parseVersion(%q) should be accepted: %v", in, err)
		}
	}
}

func TestEveryCommandGivesTheSameVersionError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GODIST_HOME", "")
	for _, bad := range []string{"../x", ".hidden", "1.25/0", "1", "1.26", "weird"} {
		var want string
		for _, cmd := range []string{"install", "use", "uninstall"} {
			var out, errOut strings.Builder
			err := run([]string{cmd, bad}, &out, &errOut, "/usr/bin")
			if err == nil || !strings.Contains(err.Error(), "invalid Go version") {
				t.Errorf("%s %q: err = %v", cmd, bad, err)
				continue
			}
			if want == "" {
				want = err.Error()
			} else if err.Error() != want {
				t.Errorf("%s %q: %q differs from %q", cmd, bad, err, want)
			}
		}
	}
}

func TestInvalidVersionsNeverReachTheNetwork(t *testing.T) {
	old := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Errorf("network request to %s for an invalid version", r.URL)
		return nil, http.ErrUseLastResponse
	})
	defer func() { http.DefaultTransport = old }()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GODIST_HOME", "")
	for _, bad := range []string{".hidden", "../x", "1", "1.26", ""} {
		var out, errOut strings.Builder
		if err := run([]string{"install", bad}, &out, &errOut, "/usr/bin"); err == nil {
			t.Errorf("install %q succeeded", bad)
		}
	}
}

func TestCompareGoVersionsOrdersReleasesAndPrereleases(t *testing.T) {
	// ascending: each version is older than the next
	order := []string{"1.9.2rc1", "1.9.2rc2", "1.9.2", "1.9.3",
		"1.21", "1.21rc1", "1.21rc2", "1.21.0", "1.21.1", "1.22beta1", "1.22rc1", "1.22.0"}
	// 1.21 is a language version and sorts before its release candidates; a
	// release with a patch sorts after its own prereleases.
	for i := range order {
		for j := range order {
			a, _ := parseGoVersionOrdered(order[i])
			b, _ := parseGoVersionOrdered(order[j])
			got := compareGoVersions(a, b)
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if (got < 0) != (want < 0) || (got > 0) != (want > 0) {
				t.Errorf("compare(%s, %s) = %d, want sign %d", order[i], order[j], got, want)
			}
		}
	}
}

func TestListAndTheDefaultUseTheReleaseOrder(t *testing.T) {
	names := []string{"1.9.2rc2", "1.9.2", "1.9.1"}
	sortNewestFirst(names)
	if names[0] != "1.9.2" || names[1] != "1.9.2rc2" || names[2] != "1.9.1" {
		t.Errorf("newest first = %v", names)
	}
	if v, ok := nextDefault([]string{"1.9.2rc2", "1.9.2", "1.9.1"}); !ok || v != "1.9.2" {
		t.Errorf("nextDefault = %q, %v", v, ok)
	}
	if v, ok := nextDefault([]string{"1.9.2rc2", "1.9.2rc1"}); !ok || v != "1.9.2rc2" {
		t.Errorf("only prereleases: nextDefault = %q, %v", v, ok)
	}
}

func TestEveryRealHistoricalNameIsAccepted(t *testing.T) {
	for _, name := range []string{"1.0", "1.0.3", "1.2.2", "1.4rc2", "1.9.2rc2", "1.10beta1", "1.14.15", "1.20rc3", "1.21.0", "1.27rc1", "1.26.2"} {
		if _, err := parseVersion("go" + name); err != nil {
			t.Errorf("go%s: %v", name, err)
		}
	}
}

func TestArgumentErrorsCreateNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GODIST_HOME", "")
	cwd := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(cwd); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	for _, args := range [][]string{
		{"install", "--bogus"}, {"install", "a", "b"}, {"install", ""}, {"install", "1.26"}, {"install", "../x"},
		{"use", "../x"}, {"use", "1.26"}, {"use", ""}, {"use"}, {"use", "1.2.3", "1.2.4"},
		{"uninstall", ".hidden"}, {"uninstall", "1.26"}, {"uninstall"}, {"uninstall", "--all"},
		{"list", "--bogus"}, {"list", "extra"},
	} {
		var out, errOut strings.Builder
		if err := run(args, &out, &errOut, "/usr/bin"); err == nil {
			t.Errorf("run(%v) succeeded", args)
		}
		for _, dir := range []string{home, cwd} {
			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Fatalf("run(%v) created files in %s: %v", args, dir, entries)
			}
		}
	}
}

func TestCommandsReportTheCleanedVersion(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	if err := os.WriteFile(filepath.Join(s.root, homeMarker), []byte(homeMarkerLine+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GODIST_HOME", s.root)
	t.Setenv(initEnv, "1") // no PATH guidance in the output
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"use", "go1.25.0"}, "Using Go 1.25.0 as the machine-wide default\n"},
		{[]string{"use", " 1.26.2 "}, "Using Go 1.26.2 as the machine-wide default\n"},
		{[]string{"uninstall", "go1.25.0"}, "Removed Go 1.25.0\n"},
	} {
		var out, errOut strings.Builder
		if err := run(tc.args, &out, &errOut, "/usr/bin"); err != nil || out.String() != tc.want {
			t.Errorf("run(%v): out = %q, err = %v; want %q", tc.args, out.String(), err, tc.want)
		}
	}
}
