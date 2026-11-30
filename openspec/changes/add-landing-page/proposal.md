# Proposal

## Why

go-dist has no public face beyond the repository README. A visitor can't see what the tool does, or that it serves two audiences (developers managing Go versions, and agents or CI running commands under a chosen Go) without reading Markdown on GitHub. A dedicated page with its own positioning and a live-feeling terminal demo makes the tool story legible, and a changelog tab shows the project moving.

## What Changes

- Add a static, hand-written project site in `site/`, dark and terminal-native, with the theme following the system setting and a layout that works down to phone width.
- Home page sections, in order: hero (split into a "for you" door and a "for your agents" door), problem, for you, for agents, install, trust, footer. No stats or social-proof wall.
- Two animated terminal transcripts: `install` / `use` for developers, and `exec` with the MCP configuration for agents. Commands have copy buttons.
- Add a `/changelog/` page, shown as a tab in a nav shared with the home page. It is generated from `CHANGELOG.md` at deploy time by a small generator that needs no Node, so the page cannot drift from releases. Each version has an anchor.
- Add a GitHub Pages deploy workflow. It redeploys when the site or `CHANGELOG.md` changes, and when a release is published.
- Add a social-preview image and the page metadata for it.
- The site is served at the default GitHub Pages URL. A custom domain is out of scope.

## Capabilities

### New Capabilities
- `project-site`: the public go-dist web page, covering its sections and positioning, the install instructions it shows, its theming and responsiveness, and how it is built and deployed.
- `site-changelog`: the changelog page, covering how it is derived from `CHANGELOG.md`, what it shows for each release, and how it stays current after a release.

### Modified Capabilities
<!-- None. The release assets in `cli-release-distribution` stay exactly as they are; the site adds nothing to a release. -->

## Impact

- **New files:** `site/` (HTML, CSS, JS, images), a changelog generator, and a Pages workflow in `.github/workflows/`.
- **Existing behavior:** no change to the CLI, `install.sh`, release assets, or the release process. The generator reads `CHANGELOG.md` and never writes it.
- **Repository settings:** GitHub Pages must be enabled with the Actions source.
- **Content that must stay true:** the install command and the demo transcripts repeat claims also made in the README and `go-dist help`. Whether a test guards that is left to the design.
- **Out of scope:** multi-page docs, docs search, a blog, analytics, a custom domain, and any hand-written per-release notes.
