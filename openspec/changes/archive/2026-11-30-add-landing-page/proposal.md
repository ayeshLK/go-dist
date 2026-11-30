# Proposal

## Why

go-dist has no public face beyond the repository README. A visitor can't see what the tool does, or that it serves two audiences (developers managing Go versions, and agents or CI running commands under a chosen Go) without reading Markdown on GitHub. A dedicated page with its own positioning and a live-feeling terminal demo makes the tool story legible, and a changelog tab shows the project moving.

## What Changes

- Add a static, hand-written project site in `site/`, dark and terminal-native, with the theme following the system setting and a layout that works down to phone width.
- Home page sections, in order: hero (split into a "for you" door and a "for your agents" door), problem, for you, for agents, trust, footer. The install command sits in the hero, with its prerequisites and a link to the README. No stats or social-proof wall.
- The hero heading is "Manage your Go distributions, whether you are a human or an agent." It makes no promise the tool doesn't keep, and the hero's install block says the installer edits the shell startup file, how to skip that, and links to the README for the rest.
- Two animated terminal transcripts: `install` / `use` for developers, and `exec` with the MCP configuration for agents. Commands have copy buttons. The page is keyboard-operable, screen-reader-safe, and meets AA contrast in both themes.
- Add a `/changelog/` page, shown as a tab in a nav shared with the home page. It is generated from `CHANGELOG.md` at deploy time by a small generator that needs no Node, so the page cannot drift from releases. Each version has an anchor.
- The MCP tool table lists the status, list, and install tools. `go_dist_go`, which runs arbitrary code, is covered with its warning in the README and the agent reference, not on the page.
- The nav's Docs item links to the README. The footer adds the troubleshooting guide and the agent reference.
- Add a GitHub Pages deploy workflow. It redeploys when the site or `CHANGELOG.md` changes, and on manual run, with deploys queued rather than cancelled.
- Add a social-preview image and the page metadata for it, and a content security policy so the browser itself refuses third-party resources.
- The site is served at the default project URL, `https://ayeshlk.github.io/go-dist/`, so every internal link is relative. A custom domain is out of scope.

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
