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

// Command gen builds the changelog page of the go-dist site from CHANGELOG.md.
//
// It understands the format release-please writes and nothing else: release
// headings, group headings, and list entries. It reads the changelog, never
// writes it, and fails the build rather than publish an empty page.
package main

import (
	"errors"
	"flag"
	"fmt"
	"html"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// defaultSite is where the project site is served: a project Pages site lives
// under the repository name, so absolute URLs must carry that prefix.
const defaultSite = "https://ayeshlk.github.io/go-dist/"

type link struct {
	Label string
	URL   string
	PR    bool // a pull request link, as opposed to a commit link
}

type entry struct {
	Text  template.HTML // already escaped; see renderText
	raw   string        // the entry text as written, used to find duplicates
	Links []link
}

type group struct {
	Title   string
	Entries []entry
}

type release struct {
	Version string
	Anchor  string // the element id the page links to, "v" plus the version
	Date    string
	Compare string // the compare link on the heading; empty for the first release
	Groups  []group
}

type pageData struct {
	Site     string
	Releases []release
}

var (
	// "## [0.5.0](compare-url) (2026-11-30)" or, for the first release,
	// "## 0.1.0 (2026-11-29)".
	releaseHeading = regexp.MustCompile(`^## (?:\[([^\]]+)\]\(([^)\s]+)\)|(\S+)) \((\d{4}-\d{2}-\d{2})\)\s*$`)
	groupHeading   = regexp.MustCompile(`^### (.+?)\s*$`)
	entryLine      = regexp.MustCompile(`^[*-] (.+?)\s*$`)
	// A trailing "([label](url))": a commit or a pull request reference.
	trailingLink = regexp.MustCompile(`\s*\(\[([^\]]+)\]\(([^)\s]+)\)\)$`)
)

// parseChangelog reads release-please's CHANGELOG.md, newest release first as
// written. Duplicate entries within a release are collapsed.
func parseChangelog(src string) ([]release, error) {
	var releases []release
	var cur *release
	var grp *group
	seen := map[string][2]int{} // entry text -> group and entry index in cur

	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := releaseHeading.FindStringSubmatch(line); m != nil {
			version, compare := m[3], ""
			if m[1] != "" {
				version, compare = m[1], safeURL(m[2])
			}
			releases = append(releases, release{
				Version: version,
				Anchor:  "v" + version,
				Date:    m[4],
				Compare: compare,
			})
			cur = &releases[len(releases)-1]
			grp = nil
			seen = map[string][2]int{}
			continue
		}
		if cur == nil {
			continue // the title and anything before the first release
		}
		if m := groupHeading.FindStringSubmatch(line); m != nil {
			cur.Groups = append(cur.Groups, group{Title: m[1]})
			grp = &cur.Groups[len(cur.Groups)-1]
			continue
		}
		if m := entryLine.FindStringSubmatch(line); m != nil {
			if grp == nil {
				cur.Groups = append(cur.Groups, group{Title: "Changes"})
				grp = &cur.Groups[len(cur.Groups)-1]
			}
			e := parseEntry(m[1])
			if at, dup := seen[e.raw]; dup {
				first := &cur.Groups[at[0]].Entries[at[1]]
				first.Links = mergeLinks(first.Links, e.Links)
				continue
			}
			grp.Entries = append(grp.Entries, e)
			seen[e.raw] = [2]int{len(cur.Groups) - 1, len(grp.Entries) - 1}
		}
	}
	if len(releases) == 0 {
		return nil, errors.New("no releases found: expected headings like \"## [0.5.0](...) (2026-11-30)\"")
	}
	return releases, nil
}

// parseEntry splits "text ([#64](url)) ([abc1234](url))" into the text and its
// trailing reference links.
func parseEntry(s string) entry {
	var links []link
	for {
		m := trailingLink.FindStringSubmatchIndex(s)
		if m == nil {
			break
		}
		label, url := s[m[2]:m[3]], s[m[4]:m[5]]
		if u := safeURL(url); u != "" {
			links = append([]link{{Label: label, URL: u, PR: strings.HasPrefix(label, "#")}}, links...)
		}
		s = s[:m[0]]
	}
	s = strings.TrimSpace(s)
	return entry{Text: renderText(s), raw: s, Links: links}
}

// mergeLinks appends the links of extra that dst does not already have.
func mergeLinks(dst, extra []link) []link {
	for _, l := range extra {
		dup := false
		for _, d := range dst {
			if d.URL == l.URL {
				dup = true
				break
			}
		}
		if !dup {
			dst = append(dst, l)
		}
	}
	return dst
}

// safeURL returns u when it is an https URL and "" otherwise, so nothing but
// an https link ever reaches an href.
func safeURL(u string) string {
	if strings.HasPrefix(u, "https://") {
		return u
	}
	return ""
}

// renderText escapes s, turns backtick spans into <code>, and turns bold spans
// (release-please writes a scope as "**scope:**") into <strong>. An unpaired
// marker stays as literal text. It never fails on markup it does not know.
func renderText(s string) template.HTML {
	parts := pairUp(strings.Split(s, "`"), "`")
	var b strings.Builder
	for i, p := range parts {
		if i%2 == 1 {
			b.WriteString("<code>" + html.EscapeString(p) + "</code>")
			continue
		}
		bold := pairUp(strings.Split(p, "**"), "**")
		for j, q := range bold {
			if j%2 == 1 && q != "" {
				b.WriteString("<strong>" + html.EscapeString(q) + "</strong>")
			} else if j%2 == 1 {
				b.WriteString("****") // an empty pair is not emphasis
			} else {
				b.WriteString(html.EscapeString(q))
			}
		}
	}
	return template.HTML(b.String())
}

// pairUp makes the number of pieces odd by gluing the last two back together
// with sep when a marker has no partner, so pieces alternate plain, marked,
// plain, and the last one is never marked.
func pairUp(pieces []string, sep string) []string {
	if len(pieces)%2 == 0 {
		last := len(pieces) - 1
		pieces = append(pieces[:last-1], pieces[last-1]+sep+pieces[last])
	}
	return pieces
}

// render writes the changelog page from the template.
func render(w io.Writer, tmplPath string, data pageData) error {
	t, err := template.ParseFiles(tmplPath)
	if err != nil {
		return fmt.Errorf("read template: %w", err)
	}
	return t.Execute(w, data)
}

func run(in, tmplPath, out, site string) error {
	src, err := os.ReadFile(in)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s is missing; the changelog page is built from it", in)
	}
	if err != nil {
		return err
	}
	releases, err := parseChangelog(string(src))
	if err != nil {
		return fmt.Errorf("%s: %w", in, err)
	}
	if !strings.HasSuffix(site, "/") {
		site += "/"
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	if err := render(f, tmplPath, pageData{Site: site, Releases: releases}); err != nil {
		f.Close()
		os.Remove(out)
		return err
	}
	return f.Close()
}

func main() {
	in := flag.String("in", "CHANGELOG.md", "the changelog to read")
	tmpl := flag.String("tmpl", "site/changelog.tmpl.html", "the page template")
	out := flag.String("out", "_site/changelog/index.html", "where to write the page")
	site := flag.String("site", defaultSite, "the absolute URL the site is served from")
	flag.Parse()
	if err := run(*in, *tmpl, *out, *site); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}
