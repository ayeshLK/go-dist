# Tasks

## 1. Changelog generator

- [ ] 1.1 Create `site/gen/main.go` (stdlib only) that parses `CHANGELOG.md` into releases (version, date, optional compare link), groups, and entries (text, commit links), and returns a named error for a missing file or zero releases. Verify with table tests in `site/gen/main_test.go` covering a linked heading, the unlinked `0.1.0` heading, two groups, one group, and both error cases.
- [ ] 1.2 Collapse entries with identical text within a release into one entry that keeps every commit link, leaving near-matches separate. Verify with tests using the real 0.5.0 duplicate ("add go-dist mcp, an MCP server over stdio") and a near-match pair that must stay separate.
- [ ] 1.3 Render the page from `site/changelog.tmpl.html` with `html/template`, newest first, an anchor `id="v<version>"` per release, and no scripts. Verify with a test that parses the repo's real `CHANGELOG.md` and checks the release count, order, anchors, and that `CHANGELOG.md` is byte-identical afterward.
- [ ] 1.4 Add `site/gen` to the module's checks. Verify `make check` (gofmt, vet, test) passes with the new package.

## 2. Site pages and assets

- [ ] 2.1 Write `site/assets/site.css` with custom-property tokens, dark default, a `prefers-color-scheme: light` override, a layout that holds from 320px up, and system font stacks with no webfont requests. Verify by loading the page at 320px and 1280px in both color schemes with no horizontal page scroll.
- [ ] 2.2 Write `site/index.html` with the seven sections in order (hero with two entry points, problem, for developers, for agents, install, trust, footer) and the shared nav marking the current page. Verify the section order, the visible entry points on first screen, and that no popularity figures appear.
- [ ] 2.3 Write `site/changelog.tmpl.html` with the same nav (Changelog marked current), page title, description, and preview metadata. Verify the generated page shows the nav, and the nav items match the home page's.
- [ ] 2.4 Write `site/assets/site.js` for the transcript animation (skipped under `prefers-reduced-motion`; full text is already in the HTML) and the copy buttons (copy the command only, no prompt or output). Verify with scripting disabled that all commands and transcripts are readable, and with scripting on that a copy button puts only the command on the clipboard.
- [ ] 2.5 Add a 1200x630 social-preview image and favicon under `site/assets/`, and reference them from both pages' metadata. Verify the metadata names a title, description, and image on each page.
- [ ] 2.6 Add `/_site/` to `.gitignore`. Verify `git status` stays clean after a local build.

## 3. Content guard

- [ ] 3.1 Add `site_test.go` in the repo root, in the pattern of `readme_test.go`: every `go-dist <command>` on the home page has a help page, the install command equals the README's, `cosign` appears in the install section, and the MCP tool names shown exist in the tool list. Verify `go test ./...` passes, and that changing a command name in `site/index.html` makes it fail.
- [ ] 3.2 Add checks that the home and changelog templates have the same nav items, that no page references an external origin or sets a cookie, and that every `id` anchor is unique. Verify by introducing each fault in turn and confirming the test fails.

## 4. Build and deploy

- [ ] 4.1 Add a build script (for example `scripts/build-site.sh`) that copies `site/` minus `gen/` and the template into `_site/` and runs the generator. Verify that running it twice yields the same `_site/` and that the build fails with the named message when `CHANGELOG.md` is missing.
- [ ] 4.2 Add `.github/workflows/site.yml` using the Pages actions pinned by commit SHA, with triggers on `push` to `master` for `site/**` and `CHANGELOG.md`, `release: published`, and `workflow_dispatch`; steps: checkout, Go from `go.mod`, `go test ./...`, build, upload, deploy; permissions scoped to the deploy job. Verify with a workflow lint or dry read of the YAML, and that the triggers and permissions match the design.
- [ ] 4.3 Document the site in `CONTRIBUTING.md`: how to build and preview it locally, that the changelog is generated, and how to enable Pages. Verify the documented local build command runs as written.

## 5. Go live

- [ ] 5.1 Enable GitHub Pages with the Actions source, run the workflow manually, and verify the home page, the changelog page, and `/changelog/#v0.5.0` load at the github.io URL.
- [ ] 5.2 Check release assets for the latest release against the `cli-release-distribution` spec's list. Verify the set is unchanged by the site work.

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied.
- Verify the archived result, and that `project-site` and `site-changelog` appear in `openspec list --specs`.
