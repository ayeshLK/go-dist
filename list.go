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
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// installedNames returns the managed versions: directories under versions/ whose
// name has the form of a version (see isVersionName), that are not dot-prefixed
// (installs from earlier builds could leave .install-* staging directories
// there), and that contain bin/go. A directory with any other name is a stray:
// go-dist cannot address it by name, so it is neither listed nor managed. The
// versions are ordered newest first by Go's version ordering.
func (s *store) installedNames() ([]string, error) {
	entries, err := os.ReadDir(s.versions)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || !isVersionName(e.Name()) {
			continue
		}
		if st, err := os.Stat(filepath.Join(s.versions, e.Name(), "bin", "go")); err != nil || st.IsDir() {
			continue
		}
		names = append(names, e.Name())
	}
	sortNewestFirst(names)
	return names, nil
}

// sortNewestFirst orders version names newest first; names that do not parse
// as Go versions follow the parsed ones in alphabetical order.
func sortNewestFirst(names []string) {
	sort.SliceStable(names, func(i, j int) bool {
		a, okA := parseGoVersionOrdered(names[i])
		b, okB := parseGoVersionOrdered(names[j])
		switch {
		case okA && okB:
			return compareGoVersions(a, b) > 0
		case okA != okB:
			return okA
		default:
			return names[i] < names[j]
		}
	})
}

// renderInstalled returns the lines of the Installed section: each version
// with the default marked "*" and the newest stable release marked "(latest)".
// latest is empty when it is unknown, as it is without the release list.
func renderInstalled(names []string, active, latest string) string {
	var b strings.Builder
	b.WriteString("Installed\n")
	if len(names) == 0 {
		b.WriteString("  No managed Go distributions are installed.\n")
		return b.String()
	}
	for _, name := range names {
		mark := " "
		if name == active {
			mark = "*"
		}
		suffix := ""
		if latest != "" && name == latest {
			suffix = " (latest)"
		}
		fmt.Fprintf(&b, "%s go%s%s\n", mark, name, suffix)
	}
	return b.String()
}

// availableGroup is one minor line of installable releases.
type availableGroup struct {
	Label    string   // for example "go1.27"
	Versions []string // as written, newest first, for example "1.27.4" ... "1.27.0"; a patch-less "1.20" comes last
	major    int
	minor    int
}

// groupLabel names a minor line: "go1.27" for 1.27.4 or 1.20, and "go1" for a
// release with no minor component.
func groupLabel(version string, gv goVersion) string {
	if !strings.Contains(version, ".") {
		return fmt.Sprintf("go%d", gv.major)
	}
	return fmt.Sprintf("go%d.%d", gv.major, gv.minor)
}

// availableGroups returns the stable releases with an archive for the platform
// that are not installed, grouped by minor line with the newest group first and
// the newest release first within a group. Prereleases, releases without a
// platform archive, installed versions, and names that are not Go versions are
// left out. anyStable reports whether any stable release has an archive for the
// platform, whether or not it is installed, so an empty result can be explained.
func availableGroups(releases []release, goos, goarch string, installed []string) (groups []availableGroup, anyStable bool) {
	have := make(map[string]bool, len(installed))
	for _, name := range installed {
		have[name] = true
	}
	byLabel := map[string]*availableGroup{}
	seen := map[string]bool{}
	for _, r := range releases {
		if !r.Stable || archiveFor(r, goos, goarch) == nil {
			continue
		}
		version := strings.TrimPrefix(r.Version, "go")
		gv, ok := parseGoVersionOrdered(version)
		if !ok || gv.kind != "" {
			continue // not a release version; a prerelease never counts even if the feed flags it stable
		}
		anyStable = true
		if have[version] || seen[version] {
			continue
		}
		seen[version] = true
		label := groupLabel(version, gv)
		g := byLabel[label]
		if g == nil {
			g = &availableGroup{Label: label, major: gv.major, minor: gv.minor}
			byLabel[label] = g
		}
		g.Versions = append(g.Versions, version)
	}
	for _, g := range byLabel {
		sort.SliceStable(g.Versions, func(i, j int) bool {
			a, _ := parseGoVersionOrdered(g.Versions[i])
			b, _ := parseGoVersionOrdered(g.Versions[j])
			return compareGoVersions(a, b) > 0
		})
		groups = append(groups, *g)
	}
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].major != groups[j].major {
			return groups[i].major > groups[j].major
		}
		if groups[i].minor != groups[j].minor {
			return groups[i].minor > groups[j].minor
		}
		return groups[i].Label > groups[j].Label // "go1.0" before "go1": deterministic whatever the map order
	})
	return groups, anyStable
}

// renderAvailable returns the Available section. Each group is a row: the
// label, padded to the longest label so every row's versions start in the same
// column, then versions separated by two spaces. Rows wrap at width columns,
// with continuation lines aligned under the first version; a version (with its
// "(latest)" marker, when it has one) is never split.
func renderAvailable(groups []availableGroup, anyStable bool, latest, goos, goarch string, width int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Available (stable, not installed, for %s/%s)\n", goos, goarch)
	if len(groups) == 0 {
		if anyStable {
			b.WriteString("  All available stable releases are installed.\n")
		} else {
			fmt.Fprintf(&b, "  No stable releases are available for %s/%s.\n", goos, goarch)
		}
		return b.String()
	}
	labelWidth := 0
	for _, g := range groups {
		if len(g.Label) > labelWidth {
			labelWidth = len(g.Label)
		}
	}
	indent := strings.Repeat(" ", 2+labelWidth+2)
	for _, g := range groups {
		line := "  " + g.Label + strings.Repeat(" ", labelWidth-len(g.Label)) + "  "
		first := true
		for _, v := range g.Versions {
			token := v
			if latest != "" && v == latest {
				token += " (latest)"
			}
			switch {
			case first:
				line += token
				first = false
			case len(line)+2+len(token) <= width:
				line += "  " + token
			default:
				b.WriteString(line + "\n")
				line = indent + token
			}
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

// listWidth is the fixed width the Available rows wrap at. A fixed width keeps
// the output identical in terminals, pipes, logs, and tests.
const listWidth = 80

// remoteView is what the release list contributes to the output.
type remoteView struct {
	Groups    []availableGroup
	AnyStable bool
	Latest    string // the newest stable release for the platform, "" if there is none
	GOOS      string
	GOARCH    string
}

// renderList assembles the whole output: the Installed section and, when the
// release list is available, a blank line and the Available section. With a
// nil remote only Installed is shown, with no (latest) marker because that
// comes from the release list.
func renderList(installed []string, active string, remote *remoteView) string {
	latest := ""
	if remote != nil {
		latest = remote.Latest
	}
	out := renderInstalled(installed, active, latest)
	if remote != nil {
		out += "\n" + renderAvailable(remote.Groups, remote.AnyStable, remote.Latest, remote.GOOS, remote.GOARCH, listWidth)
	}
	return out
}
