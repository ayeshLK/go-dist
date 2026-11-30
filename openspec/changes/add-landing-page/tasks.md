# Tasks

## 1. Changelog generator

- [x] 1.1 Create `site/gen/main.go` (stdlib only) that parses `CHANGELOG.md` into releases (version, date, optional compare link), groups, and entries (text, commit links, pull request links), and returns a named error for a missing file or zero releases. Verify with table tests in `site/gen/main_test.go` covering a linked heading, the unlinked `0.1.0` heading, two groups, one group, an entry with a pull request link, and both error cases.
- [x] 1.2 Render entry text as escaped plain text, with backtick spans as `<code>` and pull request references as links, and never fail the build on other markup. Verify with tests for inline code, a pull request link, and an entry containing `<script>` and `&`.
- [x] 1.3 Collapse entries with identical text within a release into one entry that keeps every commit link, leaving near-matches separate. Verify with tests using the real 0.5.0 duplicate ("add go-dist mcp, an MCP server over stdio") and a near-match pair that must stay separate.
- [x] 1.4 Render the page from `site/changelog.tmpl.html` with `html/template`, newest first, an anchor `id="v<version>"` per release, and no scripts. Verify with a test that parses the repo's real `CHANGELOG.md` and checks the release count, order, anchors, and that `CHANGELOG.md` is byte-identical afterward.
- [x] 1.5 Add `site/gen` to the module's checks. Verify `make check` (gofmt, vet, test) passes with the new package.

## 2. Site pages and assets

- [x] 2.1 Write `site/assets/site.css` with custom-property tokens, dark default, a `prefers-color-scheme: light` override, a layout that holds from 320px up, system font stacks with no webfont requests, and a visible focus style. Verify at 320px and 1280px in both color schemes with no horizontal page scroll, and that text, link, and transcript colors measure at least 4.5 to 1 against their backgrounds in both themes.
- [x] 2.2 Write `site/index.html` with the six sections in order (hero with the heading "Manage your Go distributions, whether you are a human or an agent.", two entry points, and the install block, problem, for developers, for agents, trust, footer), the shared nav (Docs to the README), and footer links to the repository, changelog, `docs/troubleshooting.md`, `AGENTS.md`, and the license. The hero's install block reads "Run this to install go-dist:", then the command, then the prerequisites (`bash`, `curl`, `cosign`, Linux and macOS on amd64 and arm64), one sentence that the installer edits the shell startup file with `GODIST_NO_MODIFY_PROFILE=1` to skip it, and a link to the README. The MCP tool table lists status, list, and install, and says the README and agent reference cover the rest. Verify the section order, both entry points on the first screen, the footer links, the install block, and that no popularity figures appear.
- [x] 2.3 Write `site/changelog.tmpl.html` with the same nav (Changelog marked current), page title, description, and preview metadata. Verify the generated page shows the nav, and the nav items match the home page's.
- [x] 2.4 Make every internal link and asset relative (`./assets/…` on the home page, `../assets/…` and `../` on the changelog page), with only the canonical and `og:image` URLs absolute and prefixed `/go-dist/`. Verify by serving `_site/` under a `/go-dist/` sub-path locally and loading both pages with no 404.
- [x] 2.5 Write `site/assets/site.js` for the transcript animation (an `aria-hidden` animated layer over complete, visually hidden text; skipped under `prefers-reduced-motion`) and the copy buttons (real `<button>`s added by the script, keyboard-operable, a polite live-region "copied" message, copying the command only). Verify with scripting disabled that every command and transcript is readable and no copy button shows, and with scripting on that a keyboard activation copies only the command and announces it.
- [x] 2.6 Add the content security policy `<meta>` to both pages. Verify in a browser that a script, stylesheet, or image from another origin is refused, and that the nav's GitHub link still works.
- [x] 2.7 Add a 1200x630 social-preview image and favicon under `site/assets/`, and reference them from both pages' metadata. Verify each page names a title, description, and absolute image URL, and that the image URL loads.
- [x] 2.8 Add `/_site/` to `.gitignore`. Verify `git status` stays clean after a local build.

## 3. Content guard

- [x] 3.1 Add `site_test.go` in the repo root, in the pattern of `readme_test.go`: every `go-dist <command>` on the home page has a help page, the install command equals the README's, the hero's install block names `bash`, `curl`, `cosign`, and the supported systems, says the installer edits the startup file with its opt-out, and links the README, the README still says the same, any mention of `go_dist_go` on the page carries its warning, the hero carries the decided heading, and the MCP tool names shown exist in the tool list. Verify `go test ./...` passes, and that changing a command name in `site/index.html` makes it fail.
- [x] 3.2 Add checks that the home and changelog templates have the same nav items, that no `href` or `src` starts with `/`, that no loaded resource (`script`, `link`, `img`, font, `@import`, `url()`) points to another origin while outbound `<a href>` links are allowed, that the CSP meta is present, and that every `id` anchor is unique. Verify by introducing each fault in turn and confirming the test fails.

## 4. Build and deploy

- [x] 4.1 Add `scripts/build-site.sh` that copies `site/` minus `gen/` and the template into `_site/` and runs the generator. Verify that running it twice yields the same `_site/` and that the build fails with the named message when `CHANGELOG.md` is missing.
- [x] 4.2 Add `.github/workflows/site.yml` using the Pages actions pinned by commit SHA, with triggers on `push` to `master` for `site/**`, `CHANGELOG.md`, `scripts/build-site.sh`, and the workflow file, plus `workflow_dispatch` and no `release` trigger; `concurrency` with `group: pages` and `cancel-in-progress: false`; steps: checkout, Go from `go.mod`, `go test -run Site .` and `go test ./site/gen`, build, upload, deploy; permissions scoped to the deploy job. Verify with a workflow lint or a read of the YAML that the triggers, concurrency, tests, and permissions match the design.
- [x] 4.3 Document the site in `CONTRIBUTING.md`: how to build and preview it locally under a sub-path, that the changelog is generated, and how to enable Pages. Verify the documented local build command runs as written.

## 5. Go live

- [ ] 5.1 Enable GitHub Pages with the Actions source, run the workflow manually, and verify the home page, the changelog page, and `changelog/#v0.5.0` load under `https://ayeshlk.github.io/go-dist/`, and that the deploy is accepted by the `github-pages` environment.
- [x] 5.2 Check release assets for the latest release against the `cli-release-distribution` spec's list. Verify the set is unchanged by the site work.

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied.
- Verify the archived result, and that `project-site` and `site-changelog` appear in `openspec list --specs`.
