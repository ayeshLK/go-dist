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
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const sample = `# Changelog

## [0.5.0](https://github.com/ayeshLK/go-dist/compare/v0.4.0...v0.5.0) (2026-11-30)


### Features

* add go-dist mcp, an MCP server over stdio ([0e78694](https://github.com/ayeshLK/go-dist/commit/0e78694))
* add go-dist mcp, an MCP server over stdio (protocol loop) ([7ffa220](https://github.com/ayeshLK/go-dist/commit/7ffa220))
* add go-dist mcp, an MCP server over stdio ([#64](https://github.com/ayeshLK/go-dist/pull/64)) ([9aa1b2c](https://github.com/ayeshLK/go-dist/commit/9aa1b2c))


### Bug Fixes

* state what Pdeathsig really covers ([fd8d396](https://github.com/ayeshLK/go-dist/commit/fd8d396))

## 0.1.0 (2026-11-29)


### Bug Fixes

* first fix ([1111111](https://github.com/ayeshLK/go-dist/commit/1111111))
`

func mustParse(t *testing.T, src string) []release {
	t.Helper()
	rs, err := parseChangelog(src)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func TestParseReleaseHeadings(t *testing.T) {
	rs := mustParse(t, sample)
	if len(rs) != 2 {
		t.Fatalf("got %d releases, want 2", len(rs))
	}
	linked, first := rs[0], rs[1]
	if linked.Version != "0.5.0" || linked.Date != "2026-11-30" || linked.Anchor != "v0.5.0" {
		t.Errorf("linked heading parsed as %+v", linked)
	}
	if linked.Compare != "https://github.com/ayeshLK/go-dist/compare/v0.4.0...v0.5.0" {
		t.Errorf("compare link = %q", linked.Compare)
	}
	if first.Version != "0.1.0" || first.Date != "2026-11-29" || first.Compare != "" {
		t.Errorf("unlinked heading parsed as %+v", first)
	}
}

func TestParseGroups(t *testing.T) {
	rs := mustParse(t, sample)
	if got := len(rs[0].Groups); got != 2 {
		t.Fatalf("0.5.0 has %d groups, want 2", got)
	}
	if rs[0].Groups[0].Title != "Features" || rs[0].Groups[1].Title != "Bug Fixes" {
		t.Errorf("group order = %q, %q", rs[0].Groups[0].Title, rs[0].Groups[1].Title)
	}
	if got := len(rs[1].Groups); got != 1 || rs[1].Groups[0].Title != "Bug Fixes" {
		t.Errorf("0.1.0 groups = %+v, want only Bug Fixes", rs[1].Groups)
	}
}

func TestParseEntryLinks(t *testing.T) {
	rs := mustParse(t, sample)
	fix := rs[0].Groups[1].Entries[0]
	if string(fix.Text) != "state what Pdeathsig really covers" {
		t.Errorf("text = %q", fix.Text)
	}
	if len(fix.Links) != 1 || fix.Links[0].Label != "fd8d396" || fix.Links[0].PR {
		t.Errorf("links = %+v, want one commit link", fix.Links)
	}
}

func TestParseKeepsPullRequestLinksBesideCommitLinks(t *testing.T) {
	rs := mustParse(t, sample)
	var merged entry
	for _, e := range rs[0].Groups[0].Entries {
		if e.raw == "add go-dist mcp, an MCP server over stdio" {
			merged = e
		}
	}
	var pr, commits int
	for _, l := range merged.Links {
		if l.PR {
			pr++
			if l.Label != "#64" || l.URL != "https://github.com/ayeshLK/go-dist/pull/64" {
				t.Errorf("pull request link = %+v", l)
			}
		} else {
			commits++
		}
	}
	if pr != 1 || commits != 2 {
		t.Errorf("got %d pull request and %d commit links, want 1 and 2: %+v", pr, commits, merged.Links)
	}
}

func TestParseErrors(t *testing.T) {
	if _, err := parseChangelog("# Changelog\n\nnothing here\n"); err == nil || !strings.Contains(err.Error(), "no releases found") {
		t.Errorf("no releases: err = %v", err)
	}
	dir := t.TempDir()
	err := run(filepath.Join(dir, "CHANGELOG.md"), "unused", filepath.Join(dir, "out", "index.html"), defaultSite)
	if err == nil || !strings.Contains(err.Error(), "is missing") {
		t.Errorf("missing file: err = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "out", "index.html")); statErr == nil {
		t.Error("a page was written although the changelog is missing")
	}
	empty := filepath.Join(dir, "empty.md")
	if err := os.WriteFile(empty, []byte("# Changelog\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = run(empty, "unused", filepath.Join(dir, "out", "index.html"), defaultSite)
	if err == nil || !strings.Contains(err.Error(), "no releases found") {
		t.Errorf("no releases in file: err = %v", err)
	}
}

func TestRenderText(t *testing.T) {
	cases := []struct{ in, want string }{
		{"add --json to list", "add --json to list"},
		{"add `--json` to `list` and `version`", "add <code>--json</code> to <code>list</code> and <code>version</code>"},
		{"unpaired ` backtick", "unpaired ` backtick"},
		{"<script>alert(1)</script> & more", "&lt;script&gt;alert(1)&lt;/script&gt; &amp; more"},
		{"`<b>` in code", "<code>&lt;b&gt;</code> in code"},
		{"**mcp:** add the tool", "<strong>mcp:</strong> add the tool"},
		{"**mcp:** add `--json` to list", "<strong>mcp:</strong> add <code>--json</code> to list"},
		{"**<b>:** escaped", "<strong>&lt;b&gt;:</strong> escaped"},
		{"unpaired **marker", "unpaired **marker"},
		{"two **a** and **b** spans", "two <strong>a</strong> and <strong>b</strong> spans"},
		{"empty **** pair", "empty **** pair"},
		{"`**not bold**` in code", "<code>**not bold**</code> in code"},
	}
	for _, c := range cases {
		if got := string(renderText(c.in)); got != c.want {
			t.Errorf("renderText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestDuplicateEntriesCollapseKeepingEveryCommitLink(t *testing.T) {
	rs := mustParse(t, `## 1.0.0 (2026-01-01)

### Features

* add go-dist mcp, an MCP server over stdio ([0e78694](https://github.com/o/r/commit/0e78694))
* add go-dist mcp, an MCP server over stdio (protocol loop) ([7ffa220](https://github.com/o/r/commit/7ffa220))
* add go-dist mcp, an MCP server over stdio ([c67f8aa](https://github.com/o/r/commit/c67f8aa))
* add go-dist mcp, an MCP server over stdio ([c67f8aa](https://github.com/o/r/commit/c67f8aa))
`)
	entries := rs[0].Groups[0].Entries
	if len(entries) != 2 {
		t.Fatalf("got %d entries, want the duplicate collapsed to 2: %+v", len(entries), entries)
	}
	if got := len(entries[0].Links); got != 2 {
		t.Errorf("collapsed entry has %d links, want both distinct commits: %+v", got, entries[0].Links)
	}
	if !strings.Contains(string(entries[1].Text), "(protocol loop)") {
		t.Errorf("the near-match must stay separate, got %q", entries[1].Text)
	}
}

func TestDuplicatesAreOnlyCollapsedWithinOneRelease(t *testing.T) {
	rs := mustParse(t, `## 2.0.0 (2026-02-01)

### Bug Fixes

* same text ([aaaaaaa](https://github.com/o/r/commit/aaaaaaa))

## 1.0.0 (2026-01-01)

### Bug Fixes

* same text ([bbbbbbb](https://github.com/o/r/commit/bbbbbbb))
`)
	for _, r := range rs {
		if got := len(r.Groups[0].Entries); got != 1 {
			t.Errorf("release %s has %d entries, want 1", r.Version, got)
		}
	}
}

func TestUnsafeLinksAreDropped(t *testing.T) {
	rs := mustParse(t, "## 1.0.0 (2026-01-01)\n\n### Features\n\n* thing ([x](javascript:alert(1)))\n* other ([y](http://example.com/y))\n")
	for _, e := range rs[0].Groups[0].Entries {
		if len(e.Links) != 0 {
			t.Errorf("entry %q kept a link that is not https: %+v", e.raw, e.Links)
		}
	}
}

// The real changelog is the fixture: if release-please changes its format, this
// fails in CI instead of publishing a wrong page.
func TestRealChangelogRendersEveryRelease(t *testing.T) {
	const path = "../../CHANGELOG.md"
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	headings := regexp.MustCompile(`(?m)^## `).FindAll(before, -1)
	rs := mustParse(t, string(before))
	if len(rs) == 0 || len(rs) != len(headings) {
		t.Fatalf("parsed %d releases from %d release headings", len(rs), len(headings))
	}
	for i := 1; i < len(rs); i++ {
		if rs[i].Date > rs[i-1].Date {
			t.Errorf("%s (%s) is listed after %s (%s): not newest first", rs[i].Version, rs[i].Date, rs[i-1].Version, rs[i-1].Date)
		}
	}

	var page bytes.Buffer
	if err := render(&page, "../changelog.tmpl.html", pageData{Site: defaultSite, Releases: rs}); err != nil {
		t.Fatal(err)
	}
	out := page.String()
	last := -1
	for _, r := range rs {
		id := `id="v` + r.Version + `"`
		at := strings.Index(out, id)
		if at < 0 {
			t.Errorf("the page has no anchor %s", id)
			continue
		}
		if at < last {
			t.Errorf("release %s is out of order on the page", r.Version)
		}
		last = at
		if !strings.Contains(out, ">"+r.Version+"</a>") {
			t.Errorf("the page does not show version %s", r.Version)
		}
	}
	if strings.Contains(out, "<script") {
		t.Error("the changelog page must not contain scripts")
	}
	if strings.Contains(out, "`") {
		t.Error("the page shows a raw backtick; inline code was not rendered")
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("generating the page changed CHANGELOG.md")
	}
}

func TestRunWritesThePageAndLeavesTheSourceAlone(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "CHANGELOG.md")
	if err := os.WriteFile(in, []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "_site", "changelog", "index.html")
	if err := run(in, "../changelog.tmpl.html", out, "https://example.test/go-dist"); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`id="v0.5.0"`, `id="v0.1.0"`,
		`href="https://example.test/go-dist/changelog/"`,       // canonical, absolute with the sub-path
		`content="https://example.test/go-dist/assets/og.png"`, // preview image, absolute
		`href="https://github.com/ayeshLK/go-dist/compare/v0.4.0...v0.5.0"`,
		`href="https://github.com/ayeshLK/go-dist/pull/64"`,
	} {
		if !strings.Contains(string(page), want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	got, _ := os.ReadFile(in)
	if string(got) != sample {
		t.Error("run modified its input")
	}
}
