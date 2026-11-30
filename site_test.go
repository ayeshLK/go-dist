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
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The site repeats facts the tool already owns: its commands and flags, its
// install command, its MCP tools, and its exit statuses. These tests keep the
// pages honest the way readme_test.go keeps the README honest, and they check
// the promises the site makes about itself (no tracking, relative links).

const (
	siteHome      = "site/index.html"
	siteChangelog = "site/changelog.tmpl.html"
	siteCSS       = "site/assets/site.css"
	siteJS        = "site/assets/site.js"
)

func siteFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var htmlTag = regexp.MustCompile(`(?s)<[^>]+>`)

// siteLines returns the body's text, one trimmed line at a time, with the
// markup removed and entities decoded.
func siteLines(page string) []string {
	var out []string
	if _, body, ok := strings.Cut(page, "<body>"); ok {
		page = body // the <head> has a title, not page text
	}
	for _, l := range strings.Split(html.UnescapeString(htmlTag.ReplaceAllString(page, "")), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// siteSection returns the markup of the section with the given id.
func siteSection(t *testing.T, page, id string) string {
	t.Helper()
	_, rest, ok := strings.Cut(page, `<section id="`+id+`"`)
	if !ok {
		t.Fatalf("the home page has no section %q", id)
	}
	section, _, _ := strings.Cut(rest, "</section>")
	return section
}

// siteHero returns the markup of the hero, which opens the page and carries the
// install block.
func siteHero(t *testing.T, page string) string {
	t.Helper()
	_, rest, ok := strings.Cut(page, `<section class="hero"`)
	if !ok {
		t.Fatal("the home page has no hero section")
	}
	hero, _, _ := strings.Cut(rest, "</section>")
	return hero
}

// siteCommands returns every go-dist command line shown on the page, as its
// fields after "go-dist" (an optional "$ " prompt is dropped).
func siteCommands(page string) [][]string {
	var cmds [][]string
	for _, l := range siteLines(page) {
		l = strings.TrimPrefix(l, "$ ")
		if f := strings.Fields(l); len(f) >= 2 && f[0] == "go-dist" {
			cmds = append(cmds, f[1:])
		}
	}
	return cmds
}

func TestSiteCommandsHaveHelpPages(t *testing.T) {
	cmds := siteCommands(siteFile(t, siteHome))
	seen := map[string]bool{}
	for _, c := range cmds {
		seen[c[0]] = true
		topic := findHelpTopic(c[0])
		if topic == nil {
			t.Errorf("the home page shows `go-dist %s`, which is not a command with a help page", strings.Join(c, " "))
			continue
		}
		for _, arg := range c[1:] {
			if arg == "--" {
				break // what follows belongs to the command exec runs
			}
			if strings.HasPrefix(arg, "--") && !strings.Contains(topic.page, arg) {
				t.Errorf("the home page shows `go-dist %s`, but the %s help page never mentions %s", strings.Join(c, " "), c[0], arg)
			}
		}
	}
	for _, want := range []string{"install", "use", "exec", "status"} {
		if !seen[want] {
			t.Errorf("the home page never shows `go-dist %s`; this test would pass for nothing", want)
		}
	}
}

// The developers transcript is three commands: install, check, switch. Its
// output is copied from the README, so it cannot drift from what the tool
// prints, and `use` is only shown on a version the transcript has already
// made available (the install output says 1.26.2 was the default before).
func TestSiteDevelopersTranscript(t *testing.T) {
	section := siteSection(t, siteFile(t, siteHome), "for-developers")
	var cmds []string
	for _, m := range regexp.MustCompile(`<span class="c">([^<]*)</span>`).FindAllStringSubmatch(section, -1) {
		cmds = append(cmds, html.UnescapeString(m[1]))
	}
	want := []string{"go-dist install 1.25.0", "go version", "go-dist use 1.26.2"}
	if strings.Join(cmds, "|") != strings.Join(want, "|") {
		t.Errorf("the developers transcript runs %q, want %q", cmds, want)
	}
	readme := readmeText(t)
	outputs := 0
	for _, m := range regexp.MustCompile(`(?s)<span class="o">(.*?)</span>`).FindAllStringSubmatch(section, -1) {
		for _, line := range strings.Split(html.UnescapeString(m[1]), "\n") {
			if line = strings.TrimSpace(line); line == "" {
				continue
			}
			outputs++
			if !strings.Contains(readme, line) {
				t.Errorf("the developers transcript shows %q, which the README does not; the sample output must be what the tool prints", line)
			}
		}
	}
	if outputs < 4 {
		t.Errorf("the transcript shows %d output lines; this test would pass for nothing", outputs)
	}
}

func TestSiteHeroHeading(t *testing.T) {
	page := siteFile(t, siteHome)
	m := regexp.MustCompile(`(?s)<h1[^>]*>(.*?)</h1>`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the home page has no h1")
	}
	const want = "Manage your Go distributions, whether you are a human or an agent."
	if got := strings.Join(strings.Fields(html.UnescapeString(htmlTag.ReplaceAllString(m[1], ""))), " "); got != want {
		t.Errorf("hero heading = %q, want %q", got, want)
	}
}

// go-dist use changes the machine-wide default and the installer edits a shell
// startup file, so the hero may not promise that nothing changes.
func TestSiteMakesNoBlanketNothingChangesClaim(t *testing.T) {
	text := strings.ToLower(strings.Join(siteLines(siteHero(t, siteFile(t, siteHome))), " "))
	for _, phrase := range []string{"change nothing", "changes nothing", "nothing changes", "no system changes", "touches nothing", "leaves everything"} {
		if strings.Contains(text, phrase) {
			t.Errorf("the hero says %q, which is not true of go-dist use or the installer", phrase)
		}
	}
}

// The install block is the hero's: a line to run, the command, the
// prerequisites, and a link to the README for what the installer does.
func TestSiteHeroInstallBlock(t *testing.T) {
	page := siteFile(t, siteHome)
	hero := siteHero(t, page)
	text := strings.Join(siteLines(hero), " ")
	for _, want := range []string{"Run this to install go-dist", "Linux", "macOS", "amd64", "arm64", "bash", "curl", "cosign", "startup file", "GODIST_NO_MODIFY_PROFILE=1"} {
		if !strings.Contains(text, want) {
			t.Errorf("the hero's install block does not mention %q", want)
		}
	}
	intro, command, needs := strings.Index(hero, "Run this to install go-dist"), strings.Index(hero, "install.sh | bash"), strings.Index(hero, "Needs <code>bash</code>")
	if intro < 0 || command < intro || needs < command {
		t.Errorf("the install block must read: the line to run (%d), the command (%d), then the prerequisites (%d)", intro, command, needs)
	}
	if !strings.Contains(hero, `href="https://github.com/ayeshLK/go-dist#install"`) {
		t.Error("the hero must link to the README's install section")
	}
	if strings.Contains(page, `id="install"`) {
		t.Error("the install block lives in the hero; there is no separate install section")
	}

	// The page says the installer edits the startup file; the README it links to
	// has to say the same.
	readme := readmeText(t)
	if !strings.Contains(readme, "\n## Install\n") {
		t.Error("the hero links to the README's Install section, which does not exist")
	}
	for _, want := range []string{"startup file", "GODIST_NO_MODIFY_PROFILE=1"} {
		if !strings.Contains(readme, want) {
			t.Errorf("the README's install section no longer mentions %q, which the hero says too", want)
		}
	}
}

func TestSiteInstallCommandMatchesReadme(t *testing.T) {
	_, rest, ok := strings.Cut(readmeText(t), "\n## Install\n")
	if !ok {
		t.Fatal("README has no Install section")
	}
	_, rest, ok = strings.Cut(rest, "```sh\n")
	if !ok {
		t.Fatal("the README Install section has no sh block")
	}
	block, _, _ := strings.Cut(rest, "```")
	want := strings.TrimSpace(block)
	if !strings.Contains(want, "install.sh") {
		t.Fatalf("the first README Install block is not the install command: %q", want)
	}

	page := siteFile(t, siteHome)
	blocks := regexp.MustCompile(`(?s)<div class="cmd">\s*<pre><code>(.*?)</code></pre>`).FindAllStringSubmatch(page, -1)
	n := 0
	for _, b := range blocks {
		cmd := html.UnescapeString(strings.TrimSpace(b[1]))
		if !strings.Contains(cmd, "install.sh") {
			continue
		}
		n++
		if cmd != want {
			t.Errorf("the site's install command is %q, but the README's is %q", cmd, want)
		}
	}
	if n != 1 {
		t.Errorf("found %d install commands on the home page, want exactly one, in the hero", n)
	}
	if !strings.Contains(siteHero(t, page), "install.sh") {
		t.Error("the install command is not in the hero")
	}
}

func TestSiteMCPSection(t *testing.T) {
	page := siteFile(t, siteHome)
	listed := map[string]bool{}
	for _, m := range regexp.MustCompile(`go_dist_[a-z]+`).FindAllString(page, -1) {
		listed[m] = true
	}
	defaults := map[string]bool{}
	for _, tool := range mcpAllTools("", "") {
		if tool.defaultOn {
			defaults[tool.name] = true
		}
	}
	for name := range listed {
		if !defaults[name] {
			t.Errorf("the site lists %s, which is not an MCP tool that is on by default", name)
		}
	}
	for _, name := range []string{"go_dist_status", "go_dist_list", "go_dist_install"} {
		if !listed[name] {
			t.Errorf("the site does not list %s", name)
		}
	}
	if !strings.Contains(page, `"command": "go-dist"`) || !strings.Contains(page, `"args": ["mcp"]`) {
		t.Error("the site's MCP client configuration does not run `go-dist mcp`")
	}
}

// go_dist_go is off by default and carries a warning, so the page leaves it to the README and
// AGENTS.md, where its warning lives. If it is ever listed on the page, the
// page has to carry the warning too.
func TestSiteMentionsGoDistGoOnlyWithItsWarning(t *testing.T) {
	text := strings.Join(siteLines(siteFile(t, siteHome)), " ")
	if !strings.Contains(text, "go_dist_go") {
		return
	}
	for _, want := range []string{"--enable go", "credentials", "auto-approve"} {
		if !strings.Contains(text, want) {
			t.Errorf("the page lists go_dist_go but never says %q; add the warning, or leave the tool to the README", want)
		}
	}
}

// The exit status table lives in AGENTS.md, not on the page; the page only
// points at it, so the link has to land.
func TestSiteLinksTheExitStatusReference(t *testing.T) {
	section := siteSection(t, siteFile(t, siteHome), "for-agents")
	if !strings.Contains(section, `href="https://github.com/ayeshLK/go-dist/blob/master/AGENTS.md#exit-statuses"`) {
		t.Error("the agents section must link to AGENTS.md#exit-statuses")
	}
	if !strings.Contains(siteFile(t, "AGENTS.md"), "\n## Exit statuses\n") {
		t.Error("the site links to AGENTS.md#exit-statuses, which has no such heading")
	}
	if strings.Contains(section, "<table") && strings.Contains(strings.ToLower(section), "exit status") && strings.Contains(section, "<code>125</code>") {
		t.Error("the exit status table belongs in AGENTS.md; the page should only link to it")
	}
}

// SECURITY.md says a release needs a merged release pull request and the
// maintainer's approval of publication, and that review is not always enforced,
// so the trust section must not claim a reviewed release.
func TestSiteTrustSectionClaimsOnlyWhatSecurityMdDoes(t *testing.T) {
	section := siteSection(t, siteFile(t, siteHome), "trust")
	text := strings.ToLower(strings.Join(siteLines(section), " "))
	if strings.Contains(text, "reviewed") {
		t.Error("the trust section says releases are \"reviewed\"; SECURITY.md says review is not always enforced (the sole-maintainer case), so say what is enforced and link SECURITY.md")
	}
	if !strings.Contains(section, "go-dist/blob/master/SECURITY.md") {
		t.Error("the trust section must link to SECURITY.md")
	}
	if _, err := os.Stat("SECURITY.md"); err != nil {
		t.Error("the site links to SECURITY.md, which is not in the repository")
	}
	for _, claim := range []string{"cosign", "sha-256"} {
		if !strings.Contains(strings.ToLower(siteFile(t, "SECURITY.md")), claim) {
			t.Errorf("the trust section relies on %s, which SECURITY.md does not mention", claim)
		}
	}
}

func TestSiteSectionOrderAndAnchors(t *testing.T) {
	page := siteFile(t, siteHome)
	order := []string{"top", "problem", "for-developers", "for-agents", "trust"}
	last := -1
	for _, id := range order {
		at := strings.Index(page, `<section`+sectionAttrs(page, id))
		if at < 0 {
			t.Errorf("the home page has no section %q", id)
			continue
		}
		if at < last {
			t.Errorf("section %q is out of order", id)
		}
		last = at
	}
	if i := strings.Index(page, "<footer"); i < last {
		t.Error("the footer must come after the last section")
	}
	for _, door := range []string{`href="#for-developers"`, `href="#for-agents"`} {
		if !strings.Contains(page, door) {
			t.Errorf("the hero lacks an entry point with %s", door)
		}
	}
}

// sectionAttrs returns the attributes text that follows "<section" for the
// section with the given id (the hero uses class first, the others id first).
func sectionAttrs(page, id string) string {
	re := regexp.MustCompile(`<section([^>]*id="` + regexp.QuoteMeta(id) + `"[^>]*)>`)
	if m := re.FindStringSubmatch(page); m != nil {
		return m[1]
	}
	return "\x00missing"
}

func TestSiteHasNoPopularityFigures(t *testing.T) {
	text := strings.ToLower(strings.Join(siteLines(siteFile(t, siteHome)), " "))
	if m := regexp.MustCompile(`\d[\d,.]*\s*k?\s*(stars|downloads|users|developers|installs|forks)`).FindString(text); m != "" {
		t.Errorf("the home page shows a popularity figure: %q", m)
	}
	if strings.Contains(text, "★") {
		t.Error("the home page shows a star")
	}
}

func TestSiteFooterLinks(t *testing.T) {
	page := siteFile(t, siteHome)
	footer := page[strings.Index(page, "<footer"):]
	for _, want := range []string{
		"https://github.com/ayeshLK/go-dist\"",
		`href="changelog/"`,
		"/docs/troubleshooting.md",
		"/AGENTS.md",
		"/LICENSE",
	} {
		if !strings.Contains(footer, want) {
			t.Errorf("the footer lacks a link containing %s", want)
		}
	}
	for _, f := range []string{"docs/troubleshooting.md", "AGENTS.md", "LICENSE"} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("the footer links to %s, which is not in the repository", f)
		}
	}
}

var navItem = regexp.MustCompile(`<li><a href="([^"]*)"[^>]*>([^<]+)</a></li>`)

func siteNav(t *testing.T, page string) []string {
	t.Helper()
	m := regexp.MustCompile(`(?s)<nav class="nav".*?</nav>`).FindString(page)
	if m == "" {
		t.Fatal("page has no nav")
	}
	var items []string
	for _, i := range navItem.FindAllStringSubmatch(m, -1) {
		items = append(items, i[2])
	}
	return items
}

func TestSiteNavMatchesOnBothPages(t *testing.T) {
	home, changelog := siteNav(t, siteFile(t, siteHome)), siteNav(t, siteFile(t, siteChangelog))
	want := []string{"Home", "Changelog", "Docs", "GitHub"}
	if strings.Join(home, ",") != strings.Join(want, ",") || strings.Join(changelog, ",") != strings.Join(want, ",") {
		t.Errorf("nav items: home %v, changelog %v, want %v on both", home, changelog, want)
	}
	for name, page := range map[string]string{"home": siteFile(t, siteHome), "changelog": siteFile(t, siteChangelog)} {
		if !strings.Contains(page, `href="https://github.com/ayeshLK/go-dist#readme"`) {
			t.Errorf("the %s page's Docs link does not go to the README", name)
		}
	}
	if !strings.Contains(siteFile(t, siteHome), `<a href="./" aria-current="page">Home</a>`) ||
		!strings.Contains(siteFile(t, siteChangelog), `<a href="./" aria-current="page">Changelog</a>`) {
		t.Error("each page must mark its own nav item as the current page")
	}
}

// Both pages are served under /go-dist/, so a link that starts with "/" would
// leave the site.
func TestSiteInternalLinksAreRelative(t *testing.T) {
	for _, f := range []string{siteHome, siteChangelog} {
		page := siteFile(t, f)
		for _, m := range regexp.MustCompile(`(?:href|src)="(/[^"]*)"`).FindAllStringSubmatch(page, -1) {
			t.Errorf("%s has a root-relative link %q; use a path relative to the page", f, m[1])
		}
	}
	css := siteFile(t, siteCSS)
	if regexp.MustCompile(`url\(\s*["']?/`).MatchString(css) {
		t.Error("the stylesheet has a root-relative url()")
	}
}

// What the page loads must stay on its own origin. Outbound <a href> links to
// GitHub are fine, and so is the absolute canonical and preview address.
func TestSiteLoadsNothingFromOtherOrigins(t *testing.T) {
	foreign := regexp.MustCompile(`^(https?:)?//`)
	loaded := []*regexp.Regexp{
		regexp.MustCompile(`<script[^>]*\ssrc="([^"]*)"`),
		regexp.MustCompile(`<img[^>]*\ssrc="([^"]*)"`),
		regexp.MustCompile(`<(?:iframe|audio|video|source|embed)[^>]*\ssrc="([^"]*)"`),
		regexp.MustCompile(`<link[^>]*rel="(?:stylesheet|icon|preload|modulepreload|prefetch)"[^>]*href="([^"]*)"`),
	}
	for _, f := range []string{siteHome, siteChangelog} {
		page := siteFile(t, f)
		for _, re := range loaded {
			for _, m := range re.FindAllStringSubmatch(page, -1) {
				if foreign.MatchString(m[1]) {
					t.Errorf("%s loads %q from another origin", f, m[1])
				}
			}
		}
		for _, bad := range []string{"<style", " style=", "<script>", "<script type"} {
			if strings.Contains(page, bad) {
				t.Errorf("%s contains %q; the content security policy allows only external same-origin scripts and styles", f, bad)
			}
		}
	}
	css := siteFile(t, siteCSS)
	if regexp.MustCompile(`@import|url\(\s*["']?(https?:)?//`).MatchString(css) {
		t.Error("the stylesheet imports or loads something from another origin")
	}
}

func TestSiteHasContentSecurityPolicy(t *testing.T) {
	policy := regexp.MustCompile(`<meta http-equiv="Content-Security-Policy" content="([^"]*)"`)
	var found []string
	for _, f := range []string{siteHome, siteChangelog} {
		m := policy.FindStringSubmatch(siteFile(t, f))
		if m == nil {
			t.Errorf("%s has no content security policy", f)
			continue
		}
		found = append(found, m[1])
		for _, want := range []string{"default-src 'self'", "script-src 'self'", "style-src 'self'", "base-uri 'none'", "form-action 'none'"} {
			if !strings.Contains(m[1], want) {
				t.Errorf("%s: the policy lacks %s", f, want)
			}
		}
	}
	if len(found) == 2 && found[0] != found[1] {
		t.Errorf("the two pages carry different policies:\n%s\n%s", found[0], found[1])
	}
}

func TestSiteScriptTracksAndStoresNothing(t *testing.T) {
	js := siteFile(t, siteJS)
	for _, bad := range []string{"fetch(", "XMLHttpRequest", "sendBeacon", "document.cookie", "localStorage", "sessionStorage", "WebSocket", "eval("} {
		if strings.Contains(js, bad) {
			t.Errorf("site.js uses %s; the site makes no requests and keeps no state", bad)
		}
	}
}

func TestSitePagesHaveMetadata(t *testing.T) {
	// The preview image must be absolute and carry the project sub-path. The
	// changelog page is a template that fills in the site address, and the
	// generator's tests check the address it produces.
	images := map[string]string{
		siteHome:      `https://ayeshlk\.github\.io/go-dist/assets/og\.png`,
		siteChangelog: `\{\{\.Site\}\}assets/og\.png`,
	}
	for _, f := range []string{siteHome, siteChangelog} {
		page := siteFile(t, f)
		for _, re := range []string{
			`<title>[^<]+</title>`,
			`<meta name="description" content="[^"]+">`,
			`<meta property="og:title" content="[^"]+">`,
			`<meta property="og:description" content="[^"]+">`,
			`<meta property="og:image" content="` + images[f] + `">`,
		} {
			if !regexp.MustCompile(re).MatchString(page) {
				t.Errorf("%s lacks %s", f, re)
			}
		}
	}
	if _, err := os.Stat("site/assets/og.png"); err != nil {
		t.Error("the preview image site/assets/og.png is missing")
	}
}

func TestSiteHomeIDsAreUnique(t *testing.T) {
	page := siteFile(t, siteHome)
	count := map[string]int{}
	for _, m := range regexp.MustCompile(`\sid="([^"]+)"`).FindAllStringSubmatch(page, -1) {
		count[m[1]]++
	}
	var dup []string
	for id, n := range count {
		if n > 1 {
			dup = append(dup, id)
		}
	}
	sort.Strings(dup)
	if len(dup) > 0 {
		t.Errorf("duplicate ids on the home page: %v", dup)
	}
	for _, m := range regexp.MustCompile(`href="#([^"]+)"`).FindAllStringSubmatch(page, -1) {
		if count[m[1]] == 0 {
			t.Errorf("a link points to #%s, which does not exist", m[1])
		}
	}
}

// The build replaces its output directory, so it must refuse anything that is
// not clearly build output rather than delete a checkout or a home directory.
// These tests run the script inside a scratch copy of the repository layout and
// never point it at a real path: if the guard ever regressed, a test must not
// be what deletes someone's working tree.

// scratchRepo copies what the build needs (the script, the site, go.mod, and the
// changelog) into a temporary directory and returns it.
func scratchRepo(t *testing.T) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	for _, src := range []string{"scripts/build-site.sh", "site", "go.mod", "CHANGELOG.md"} {
		err := filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			dst := filepath.Join(repo, path)
			if d.IsDir() {
				return os.MkdirAll(dst, 0o755)
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			return os.WriteFile(dst, b, 0o755)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return repo
}

func buildSite(t *testing.T, repo, out string, env ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", "scripts/build-site.sh", out)
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), env...)
	b, err := cmd.CombinedOutput()
	return string(b), err
}

func TestSiteBuildScriptRefusesDirectoriesThatAreNotBuildOutput(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not available")
	}
	repo := scratchRepo(t)
	tmp := filepath.Dir(repo)
	home := filepath.Join(tmp, "home")
	precious := filepath.Join(tmp, "precious")
	lookalike := filepath.Join(tmp, "my_site") // ends in _site, but is not named _site
	for _, d := range []string{home, precious, lookalike} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{filepath.Join(precious, "keep"), filepath.Join(lookalike, "keep")} {
		if err := os.WriteFile(f, []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ name, dir, msg string }{
		{"the checkout", repo, "refusing to replace"},
		{"the checkout as .", ".", "refusing to replace"},
		{"its parent", "..", "refusing to replace"},
		{"the home directory", home, "refusing to replace"},
		{"a non-empty other dir", precious, "refusing to replace"},
		{"a non-empty dir that only ends in _site", lookalike, "refusing to replace"},
		{"the site sources", "site", "refusing to replace"},
		{"a file, not a directory", filepath.Join(precious, "keep"), "is not a directory"},
	} {
		out, err := buildSite(t, repo, c.dir, "HOME="+home)
		if err == nil {
			t.Errorf("%s: the build replaced %q instead of refusing", c.name, c.dir)
		} else if !strings.Contains(out, "build-site.sh: ") || !strings.Contains(out, c.msg) {
			t.Errorf("%s: want a message containing %q, got: %s", c.name, c.msg, out)
		}
	}
	for _, f := range []string{filepath.Join(precious, "keep"), filepath.Join(lookalike, "keep"), filepath.Join(repo, "site/index.html"), filepath.Join(repo, "scripts/build-site.sh")} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("a refused build deleted %s", f)
		}
	}
}

func TestSiteBuildScriptAcceptsBuildOutputDirectories(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not available")
	}
	repo := scratchRepo(t)
	tmp := filepath.Dir(repo)
	empty := filepath.Join(tmp, "empty")
	named := filepath.Join(tmp, "out", "_site")
	for _, d := range []string{empty, named} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(named, "old.html"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	fresh := filepath.Join(tmp, "fresh")
	for name, dir := range map[string]string{"absent": fresh, "empty": empty, "named exactly _site": named} {
		if out, err := buildSite(t, repo, dir); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		for _, f := range []string{"index.html", "changelog/index.html", "assets/site.css"} {
			if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
				t.Errorf("%s: the build left no %s", name, f)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(named, "old.html")); err == nil {
		t.Error("the stale file survived a rebuild")
	}
	// A directory this script wrote earlier carries a marker, so it can be rebuilt
	// whatever it is called.
	if out, err := buildSite(t, repo, fresh); err != nil {
		t.Fatalf("rebuilding a directory with the build marker: %v\n%s", err, out)
	}
}

// The hero states the supported platforms and shells and points at the README's
// compatibility section and the stability policy; what it says has to match the
// README and the tool.
func TestSiteStatesPlatformsShellsAndCompatibility(t *testing.T) {
	hero := siteHero(t, siteFile(t, siteHome))
	text := strings.Join(siteLines(hero), " ")
	for _, want := range []string{"Linux and macOS, amd64 and arm64", "Windows is not supported"} {
		if !strings.Contains(text, want) {
			t.Errorf("the hero does not say %q", want)
		}
	}
	for _, shell := range supportedShells {
		if !strings.Contains(text, shell) {
			t.Errorf("go-dist init supports %s, which the hero does not name", shell)
		}
	}
	if !strings.Contains(text, "sh (PATH only, no go-dist function)") {
		t.Error("the hero lists sh without saying it gets PATH only")
	}
	if !strings.Contains(text, "installer edits the zsh, bash, and fish startup files") {
		t.Error("the hero does not separate the installer's shells from the ones go-dist init supports")
	}

	// Same claims as the README's platforms and shells bullets.
	readme := compatibilityBullet(t, "Platforms") + compatibilityBullet(t, "Shells")
	for _, want := range []string{"Linux", "macOS", "amd64", "arm64", "Windows is not supported"} {
		if !strings.Contains(readme, want) || !strings.Contains(text, want) {
			t.Errorf("the README and the hero must both say %q", want)
		}
	}

	for _, href := range []string{
		`href="https://github.com/ayeshLK/go-dist#behavior-and-compatibility"`,
		`href="https://github.com/ayeshLK/go-dist/blob/master/docs/stability.md"`,
	} {
		if !strings.Contains(hero, href) {
			t.Errorf("the hero lacks a link with %s", href)
		}
	}
	if !strings.Contains(readmeText(t), "\n## Behavior and compatibility\n") {
		t.Error("the hero links to the README's compatibility section, which does not exist")
	}
	if _, err := os.Stat("docs/stability.md"); err != nil {
		t.Errorf("the hero links to docs/stability.md, which is not in the repository: %v", err)
	}
}
