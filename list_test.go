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
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// stubVersions creates installed toolchains (a bin/go file) for the names.
func stubVersions(t *testing.T, s *store, names ...string) {
	t.Helper()
	for _, n := range names {
		writeFile(t, filepath.Join(s.versions, n, "bin", "go"), "stub "+n)
	}
}

func TestInstalledNamesAreNumericNewestFirst(t *testing.T) {
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stubVersions(t, s, "1.9.2", "1.27.4", "1.25.0", "1.26.2", "1.10.8", "1.27rc1", "1.20")
	got, err := s.installedNames()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"1.27.4", "1.27rc1", "1.26.2", "1.25.0", "1.20", "1.10.8", "1.9.2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestInstalledNamesSkipStagingAndIncompleteDirectories(t *testing.T) {
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stubVersions(t, s, "1.26.2")
	// An interrupted install leaves a dot-prefixed staging directory, even one holding a toolchain.
	stubVersions(t, s, ".install-12345")
	// A directory without bin/go is not a toolchain, and a stray file is not a directory.
	if err := os.MkdirAll(filepath.Join(s.versions, "1.99.0"), 0755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(s.versions, "notes.txt"), "x")
	got, err := s.installedNames()
	if err != nil || !reflect.DeepEqual(got, []string{"1.26.2"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestInstalledNamesIgnoresStrayDirectories(t *testing.T) {
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stubVersions(t, s, "zeta", "1.25.0", "alpha", "1.26.2", "Beta")
	got, _ := s.installedNames()
	want := []string{"1.26.2", "1.25.0"} // the others are strays: go-dist cannot address them by name
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestInstalledPrereleaseAndVersionMissingFromFeedAreListed(t *testing.T) {
	// The Installed section reads the disk, so an installed prerelease, or a
	// version the feed no longer lists, is still shown.
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stubVersions(t, s, "1.28rc1", "1.4.3")
	names, _ := s.installedNames()
	out := renderInstalled(names, "", "")
	for _, want := range []string{"  go1.28rc1\n", "  go1.4.3\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q lacks %q", out, want)
		}
	}
}

func TestRenderInstalledMarksDefaultAndLatest(t *testing.T) {
	out := renderInstalled([]string{"1.27.4", "1.25.0"}, "1.25.0", "1.27.4")
	want := "Installed\n  go1.27.4 (latest)\n* go1.25.0\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	// The default and the newest can be the same version.
	if got := renderInstalled([]string{"1.27.4"}, "1.27.4", "1.27.4"); got != "Installed\n* go1.27.4 (latest)\n" {
		t.Fatalf("got %q", got)
	}
	// Without the release list there is no (latest) marker.
	if got := renderInstalled([]string{"1.27.4"}, "1.27.4", ""); got != "Installed\n* go1.27.4\n" {
		t.Fatalf("got %q", got)
	}
}

func TestRenderInstalledEmpty(t *testing.T) {
	if got := renderInstalled(nil, "", "1.27.4"); got != "Installed\n  No managed Go distributions are installed.\n" {
		t.Fatalf("got %q", got)
	}
}

const (
	linux = "linux/amd64"
	mac   = "darwin/arm64"
)

func TestAvailableGroupsFilters(t *testing.T) {
	releases := []release{
		rel("go1.28rc1", false, linux),    // prerelease
		rel("go1.27.4", true, linux),      // available, and the newest
		rel("go1.27.3", true, mac),        // no archive for linux/amd64
		rel("go1.27.2", true, linux),      // installed
		rel("go1.26.1", false, linux),     // listed as unstable
		rel("go1.26.0", true, linux),      // available
		rel("go1.27rc3", true, linux),     // stable flag set but not a release version
		rel("not-a-version", true, linux), // unparseable
		rel("go1.27.4", true, linux),      // duplicate entry
	}
	groups, any := availableGroups(releases, "linux", "amd64", []string{"1.27.2"})
	if !any {
		t.Fatal("stable releases exist for the platform")
	}
	got := map[string][]string{}
	for _, g := range groups {
		got[g.Label] = g.Versions
	}
	want := map[string][]string{"go1.27": {"1.27.4"}, "go1.26": {"1.26.0"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAvailableGroupsOrderAndPatchlessReleases(t *testing.T) {
	var releases []release
	for _, v := range []string{"go1.20.1", "go1.20", "go1.9.2", "go1.27.4", "go1.20.14", "go1.9", "go1.26.0", "go1.20.2"} {
		releases = append(releases, rel(v, true, linux))
	}
	groups, _ := availableGroups(releases, "linux", "amd64", nil)
	var labels []string
	byLabel := map[string][]string{}
	for _, g := range groups {
		labels = append(labels, g.Label)
		byLabel[g.Label] = g.Versions
	}
	if !reflect.DeepEqual(labels, []string{"go1.27", "go1.26", "go1.20", "go1.9"}) {
		t.Fatalf("groups = %v", labels)
	}
	// A patch-less release is shown as written, last in its group.
	if !reflect.DeepEqual(byLabel["go1.20"], []string{"1.20.14", "1.20.2", "1.20.1", "1.20"}) {
		t.Fatalf("go1.20 = %v", byLabel["go1.20"])
	}
	if !reflect.DeepEqual(byLabel["go1.9"], []string{"1.9.2", "1.9"}) {
		t.Fatalf("go1.9 = %v", byLabel["go1.9"])
	}
}

func TestAvailableGroupsReleaseWithNoMinorFormsItsOwnGroup(t *testing.T) {
	groups, _ := availableGroups([]release{rel("go1", true, linux), rel("go1.0.3", true, linux)}, "linux", "amd64", nil)
	if len(groups) != 2 || groups[0].Label != "go1.0" || groups[1].Label != "go1" {
		t.Fatalf("groups = %+v", groups)
	}
}

func TestAvailableGroupsEmptyStates(t *testing.T) {
	// Everything installed: stable releases exist, none are left to list.
	groups, any := availableGroups([]release{rel("go1.27.4", true, linux)}, "linux", "amd64", []string{"1.27.4"})
	if len(groups) != 0 || !any {
		t.Fatalf("all installed: %v, %v", groups, any)
	}
	// No stable release at all for the platform.
	groups, any = availableGroups([]release{rel("go1.27.4", false, linux), rel("go1.26.1", true, mac)}, "linux", "amd64", nil)
	if len(groups) != 0 || any {
		t.Fatalf("none available: %v, %v", groups, any)
	}
}

func TestRenderAvailableGolden(t *testing.T) {
	groups := []availableGroup{
		{Label: "go1.27", Versions: []string{"1.27.4", "1.27.3"}},
		{Label: "go1.9", Versions: []string{"1.9.2", "1.9"}},
	}
	got := renderAvailable(groups, true, "1.27.4", "darwin", "arm64", 80)
	want := "Available (stable, not installed, for darwin/arm64)\n" +
		"  go1.27  1.27.4 (latest)  1.27.3\n" +
		"  go1.9   1.9.2  1.9\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderAvailableMessages(t *testing.T) {
	if got := renderAvailable(nil, true, "", "linux", "amd64", 80); !strings.Contains(got, "All available stable releases are installed.") {
		t.Fatalf("got %q", got)
	}
	if got := renderAvailable(nil, false, "", "linux", "amd64", 80); !strings.Contains(got, "No stable releases are available for linux/amd64.") {
		t.Fatalf("got %q", got)
	}
}

func TestRenderAvailableWrapsAtTheColumnLimit(t *testing.T) {
	// 15 patch releases cannot fit in 80 columns: every line must still stay within it.
	var versions []string
	for p := 15; p >= 0; p-- {
		versions = append(versions, "1.25."+strconv.Itoa(p))
	}
	groups := []availableGroup{{Label: "go1.25", Versions: versions}, {Label: "go1.9", Versions: []string{"1.9.2"}}}
	out := renderAvailable(groups, true, "1.25.15", "linux", "amd64", 80)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	indent := strings.Repeat(" ", 2+len("go1.25")+2)
	var tokens []string
	for i, line := range lines[1:] {
		if len(line) > 80 {
			t.Errorf("line %d is %d columns: %q", i, len(line), line)
		}
		if strings.HasPrefix(line, "  go") {
			continue
		}
		if !strings.HasPrefix(line, indent) || strings.HasPrefix(line[len(indent):], " ") {
			t.Errorf("continuation %q is not aligned under the first version", line)
		}
	}
	if len(lines) < 4 {
		t.Fatalf("expected the first group to wrap onto a second line: %q", out)
	}
	// Order and content are preserved across the wrap, and (latest) stays attached.
	tokenRE := regexp.MustCompile(`1\.25\.\d+`)
	for _, line := range lines[1 : len(lines)-1] { // every line of the go1.25 group
		tokens = append(tokens, tokenRE.FindAllString(line, -1)...)
	}
	if !reflect.DeepEqual(tokens, versions) {
		t.Fatalf("versions across the wrap = %v, want %v", tokens, versions)
	}
	if !strings.Contains(out, "1.25.15 (latest)") {
		t.Fatalf("(latest) must stay on the same line as its version: %q", out)
	}
	// Rows line up: the second group's versions start in the first group's column.
	if !strings.Contains(out, "\n  go1.9   1.9.2\n") {
		t.Fatalf("labels are not padded to the longest: %q", out)
	}
}

func TestRenderAvailableExactBoundary(t *testing.T) {
	// Prefix "  go1.1  " is 9 columns. Two 5-column tokens joined by two spaces end at 21.
	groups := []availableGroup{{Label: "go1.1", Versions: []string{"1.1.1", "1.1.2", "1.1.3"}}}
	if got := renderAvailable(groups, true, "", "linux", "amd64", 21); !strings.Contains(got, "  go1.1  1.1.1  1.1.2\n         1.1.3\n") {
		t.Fatalf("a token ending exactly at the limit must stay on the line: %q", got)
	}
	if got := renderAvailable(groups, true, "", "linux", "amd64", 20); !strings.Contains(got, "  go1.1  1.1.1\n         1.1.2\n         1.1.3\n") {
		t.Fatalf("one column less must wrap: %q", got)
	}
}

func TestRenderAvailableNeverSplitsALongVersion(t *testing.T) {
	groups := []availableGroup{{Label: "go1.1", Versions: []string{"1.1.123456789", "1.1.2"}}}
	got := renderAvailable(groups, true, "1.1.2", "linux", "amd64", 12)
	want := "  go1.1  1.1.123456789\n         1.1.2 (latest)\n"
	if !strings.Contains(got, want) {
		t.Fatalf("got %q, want it to contain %q", got, want)
	}
}

func TestRenderListMixed(t *testing.T) {
	remote := &remoteView{
		Groups: []availableGroup{
			{Label: "go1.27", Versions: []string{"1.27.3"}},
			{Label: "go1.26", Versions: []string{"1.26.11", "1.26.10"}},
		},
		AnyStable: true,
		Latest:    "1.27.4",
		GOOS:      "darwin",
		GOARCH:    "arm64",
	}
	got := renderList([]string{"1.27.4", "1.25.0"}, "1.25.0", remote)
	want := "Installed\n" +
		"  go1.27.4 (latest)\n" +
		"* go1.25.0\n" +
		"\n" +
		"Available (stable, not installed, for darwin/arm64)\n" +
		"  go1.27  1.27.3\n" +
		"  go1.26  1.26.11  1.26.10\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderListNothingInstalledWithRemote(t *testing.T) {
	remote := &remoteView{Groups: []availableGroup{{Label: "go1.27", Versions: []string{"1.27.4"}}}, AnyStable: true, Latest: "1.27.4", GOOS: "linux", GOARCH: "amd64"}
	got := renderList(nil, "", remote)
	want := "Installed\n" +
		"  No managed Go distributions are installed.\n" +
		"\n" +
		"Available (stable, not installed, for linux/amd64)\n" +
		"  go1.27  1.27.4 (latest)\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderListInstalledOnly(t *testing.T) {
	// Shown by --offline and when the release list cannot be fetched: no
	// Available section, no blank line after Installed, and no (latest) marker.
	got := renderList([]string{"1.27.4", "1.25.0"}, "1.25.0", nil)
	want := "Installed\n  go1.27.4\n* go1.25.0\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRenderListNothingInstalledAndNoRemote(t *testing.T) {
	got := renderList(nil, "", nil)
	if got != "Installed\n  No managed Go distributions are installed.\n" {
		t.Fatalf("got %q", got)
	}
}

func TestRenderListSectionsAreSeparatedByABlankLine(t *testing.T) {
	remote := &remoteView{AnyStable: true, GOOS: "linux", GOARCH: "amd64"}
	got := renderList([]string{"1.25.0"}, "1.25.0", remote)
	if !strings.Contains(got, "* go1.25.0\n\nAvailable (") || strings.Count(got, "\n\n") != 1 {
		t.Fatalf("sections are not separated by exactly one blank line: %q", got)
	}
	if !strings.Contains(got, "All available stable releases are installed.") {
		t.Fatalf("got %q", got)
	}
}

func runList(t *testing.T, s *store, offline bool) (stdout, stderr string, err error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err = listCommand(s, offline, &out, &errOut)
	return out.String(), errOut.String(), err
}

func platformHeader() string {
	return fmt.Sprintf("Available (stable, not installed, for %s/%s)\n", runtime.GOOS, runtime.GOARCH)
}

func TestListCommandShowsInstalledAndAvailable(t *testing.T) {
	s, stats := fakeFeed(t,
		feedEntry{version: "1.89rc1", prerelease: true},
		feedEntry{version: "1.88.7"},
		feedEntry{version: "1.88.6"},
		feedEntry{version: "1.87.1"},
		feedEntry{version: "1.86"},
	)
	mustInstall(t, s, "1.88.6") // the default
	stats.listRequests = 0
	out, errOut, err := runList(t, s, false)
	if err != nil || errOut != "" {
		t.Fatalf("err = %v, stderr = %q", err, errOut)
	}
	want := "Installed\n" +
		"* go1.88.6\n" +
		"\n" +
		platformHeader() +
		"  go1.88  1.88.7 (latest)\n" +
		"  go1.87  1.87.1\n" +
		"  go1.86  1.86\n"
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
	if stats.listRequests != 0 {
		t.Fatalf("the release list was already fetched by install and must not be fetched again, got %d", stats.listRequests)
	}
}

func TestListCommandMarksAnInstalledLatest(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.6", "1.88.7")
	mustInstall(t, s, "1.88.6")
	mustInstall(t, s, "1.88.7") // default and newest
	out, _, err := runList(t, s, false)
	if err != nil {
		t.Fatal(err)
	}
	want := "Installed\n* go1.88.7 (latest)\n  go1.88.6\n\n" + platformHeader() + "  All available stable releases are installed.\n"
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestListCommandNoStableReleaseForThePlatform(t *testing.T) {
	s, _ := fakeFeed(t, feedEntry{version: "1.88.7", noPlatformFiles: true}, feedEntry{version: "1.89rc1", prerelease: true})
	out, _, err := runList(t, s, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, fmt.Sprintf("  No stable releases are available for %s/%s.\n", runtime.GOOS, runtime.GOARCH)) {
		t.Fatalf("got %q", out)
	}
}

func TestListCommandOfflineNeverTouchesTheNetwork(t *testing.T) {
	s, _ := fakeFeed(t, feedEntry{version: "1.88.6"}, feedEntry{version: "1.88.7"})
	mustInstall(t, s, "1.88.6")
	s.releases = nil // forget what install fetched
	s.httpClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		t.Errorf("--offline made a network request: %s", req.URL)
		return nil, fmt.Errorf("network used")
	})
	out, errOut, err := runList(t, s, true)
	if err != nil || errOut != "" {
		t.Fatalf("err = %v, stderr = %q", err, errOut)
	}
	if out != "Installed\n* go1.88.6\n" {
		t.Fatalf("got %q: only Installed, no Available section, no (latest) marker", out)
	}
}

func TestListCommandOfflineWithNothingInstalled(t *testing.T) {
	s, _ := fakeFeed(t, feedEntry{version: "1.88.7"})
	out, errOut, err := runList(t, s, true)
	if err != nil || errOut != "" || out != "Installed\n  No managed Go distributions are installed.\n" {
		t.Fatalf("out = %q, stderr = %q, err = %v", out, errOut, err)
	}
}

func TestListCommandDegradesWhenTheReleaseListIsUnreachable(t *testing.T) {
	s, _ := fakeFeed(t, feedEntry{version: "1.88.6"}, feedEntry{version: "1.88.7"})
	mustInstall(t, s, "1.88.6")
	s.releases = nil
	s.releasesURL = "https://releases.invalid/missing" // the fake answers 404
	out, errOut, err := runList(t, s, false)
	if err != nil {
		t.Fatalf("an unreachable release list must not fail the command, got %v", err)
	}
	if out != "Installed\n* go1.88.6\n" {
		t.Fatalf("got %q: Installed only, with no (latest) marker", out)
	}
	for _, want := range []string{"warning: could not fetch the available releases from go.dev", "404", "--offline"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("warning %q lacks %q", errOut, want)
		}
	}
}

func TestListCommandNothingInstalledAndUnreachable(t *testing.T) {
	s, _ := fakeFeed(t, feedEntry{version: "1.88.7"})
	s.releasesURL = "https://releases.invalid/missing"
	out, errOut, err := runList(t, s, false)
	if err != nil {
		t.Fatal(err)
	}
	if out != "Installed\n  No managed Go distributions are installed.\n" || !strings.Contains(errOut, "could not fetch the available releases") {
		t.Fatalf("out = %q, stderr = %q", out, errOut)
	}
}

func TestListCommandDegradesOnAMalformedReleaseList(t *testing.T) {
	s, _ := fakeFeed(t, feedEntry{version: "1.88.6"})
	mustInstall(t, s, "1.88.6")
	s.releases = nil
	s.httpClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: make(http.Header), Body: http.NoBody, Request: req}, nil
	})
	out, errOut, err := runList(t, s, false)
	if err != nil || out != "Installed\n* go1.88.6\n" || !strings.Contains(errOut, "could not fetch the available releases") {
		t.Fatalf("out = %q, stderr = %q, err = %v", out, errOut, err)
	}
	s.httpClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := strings.NewReader("{this is not a release list")
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: make(http.Header), Body: nopCloser{body}, Request: req}, nil
	})
	out, errOut, err = runList(t, s, false)
	if err != nil || out != "Installed\n* go1.88.6\n" || !strings.Contains(errOut, "could not fetch the available releases") {
		t.Fatalf("garbage body: out = %q, stderr = %q, err = %v", out, errOut, err)
	}
}

type nopCloser struct{ *strings.Reader }

func (nopCloser) Close() error { return nil }

func TestListCommandDegradesWhenTheReleaseListIsSlow(t *testing.T) {
	s, _ := fakeFeed(t, feedEntry{version: "1.88.6"})
	mustInstall(t, s, "1.88.6")
	s.releases = nil
	s.listDeadline = 50 * time.Millisecond
	s.httpClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	start := time.Now()
	out, errOut, err := runList(t, s, false)
	if err != nil || out != "Installed\n* go1.88.6\n" || !strings.Contains(errOut, "deadline") {
		t.Fatalf("out = %q, stderr = %q, err = %v", out, errOut, err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("a slow release list must not hold list up, took %v", time.Since(start))
	}
}

func TestParseListArgs(t *testing.T) {
	for _, c := range []struct {
		args    []string
		offline bool
		wantErr bool
	}{
		{nil, false, false},
		{[]string{"--offline"}, true, false},
		{[]string{"-offline"}, true, false},
		{[]string{"--offline=false"}, false, false},
		{[]string{"extra"}, false, true},
		{[]string{"--bogus"}, false, true},
		{[]string{"--offline", "extra"}, false, true},
		{[]string{"-h"}, false, true},
	} {
		offline, _, err := parseListArgs(c.args)
		if (err != nil) != c.wantErr || offline != c.offline {
			t.Errorf("parseListArgs(%v) = %v, %v; want offline=%v err=%v", c.args, offline, err, c.offline, c.wantErr)
		}
		if err != nil && err.Error() != "usage: go-dist list [--offline] [--json]" {
			t.Errorf("parseListArgs(%v) error = %q", c.args, err)
		}
	}
}

func TestRunListOffline(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GODIST_HOME", "") // an empty value counts as unset
	var out, errOut bytes.Buffer
	if err := run([]string{"list", "--offline"}, &out, &errOut, "/usr/bin"); err != nil {
		t.Fatal(err)
	}
	if out.String() != "Installed\n  No managed Go distributions are installed.\n" || errOut.Len() != 0 {
		t.Fatalf("out = %q, stderr = %q", out.String(), errOut.String())
	}
}

func TestRunListUsageErrorCreatesNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GODIST_HOME", "") // an empty value counts as unset
	var out, errOut bytes.Buffer
	err := run([]string{"list", "extra"}, &out, &errOut, "/usr/bin")
	if err == nil || err.Error() != "usage: go-dist list [--offline] [--json]" {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(home); len(entries) != 0 {
		t.Fatalf("a usage error created files: %v", entries)
	}
}
