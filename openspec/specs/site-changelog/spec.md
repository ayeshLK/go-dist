# site-changelog Specification

## Purpose

Defines the changelog page of the go-dist site: that it is derived from the repository's `CHANGELOG.md`, what a visitor sees for each release, and how it stays current, so the page can never disagree with the project's own record of releases.

## Requirements

### Requirement: Derived from CHANGELOG.md
The changelog page SHALL be generated from the repository's `CHANGELOG.md` when the site is built, and SHALL NOT be committed or edited by hand.

#### Scenario: Page reflects the file
- **WHEN** the site is built from a `CHANGELOG.md` that lists releases 0.5.0 down to 0.1.0
- **THEN** the changelog page lists exactly those releases

#### Scenario: Source file is never modified
- **WHEN** the site is built
- **THEN** `CHANGELOG.md` is unchanged

### Requirement: Releases in order
The changelog page SHALL list releases newest first, in the order they appear in `CHANGELOG.md`, each with its version and release date.

#### Scenario: Newest release first
- **WHEN** a visitor opens the changelog page
- **THEN** the release with the highest version appears first and shows its version and date

### Requirement: Grouped entries
Within a release, entries SHALL appear under the group headings from `CHANGELOG.md`, such as "Features" and "Bug Fixes", in the same order, and each entry SHALL show its text.

#### Scenario: Release with features and fixes
- **WHEN** a release lists both Features and Bug Fixes
- **THEN** the page shows both groups, with each entry's text under its group

#### Scenario: Release with one group
- **WHEN** a release lists only Bug Fixes
- **THEN** the page shows only the Bug Fixes group for it

### Requirement: Links preserved
Each release SHALL link to its comparison view on GitHub, and each entry SHALL keep its link to the commit it came from.

#### Scenario: Compare link
- **WHEN** a release heading in `CHANGELOG.md` links to a comparison between two tags
- **THEN** the page shows that release with the same link

#### Scenario: Commit link
- **WHEN** an entry in `CHANGELOG.md` links to a commit
- **THEN** the page shows the entry with the same link

### Requirement: Entry text rendering
Entry text SHALL be shown as escaped plain text, except that inline code in backticks SHALL appear as code, a bold scope marker such as `**mcp:**` SHALL appear as bold text, and pull request references SHALL appear as links to the pull request.

#### Scenario: Inline code
- **WHEN** an entry in `CHANGELOG.md` contains `--json` in backticks
- **THEN** the page shows --json as code, without the backticks

#### Scenario: Scope marker
- **WHEN** an entry in `CHANGELOG.md` begins with `**mcp:**`
- **THEN** the page shows mcp: as bold text, without the asterisks

#### Scenario: Unpaired marker
- **WHEN** an entry contains a `**` or a backtick with no partner
- **THEN** the page shows it as literal text

#### Scenario: Pull request link
- **WHEN** an entry carries a pull request link such as `([#64](https://github.com/ayeshLK/go-dist/pull/64))`
- **THEN** the page shows the entry with a link to that pull request, alongside any commit link

#### Scenario: Markup in an entry
- **WHEN** an entry's text contains characters that would be markup in HTML
- **THEN** the page shows them as literal text and does not interpret them

### Requirement: Duplicate entries collapsed
When a release lists the same entry text more than once, the changelog page SHALL show it once, keeping a link to each commit it came from.

#### Scenario: Same text from a pull request and a commit
- **WHEN** a release lists "add go-dist mcp, an MCP server over stdio" twice, each with a different commit link
- **THEN** the page shows that entry once, with both commit links

#### Scenario: Entries that only look similar
- **WHEN** two entries in a release differ in their text, even slightly
- **THEN** the page shows both

### Requirement: Version anchors
Each release SHALL have a stable anchor named for its version, so the changelog page's address with the fragment `#v0.5.0` opens at that release.

#### Scenario: Deep link to a release
- **WHEN** a visitor opens `changelog/#v0.5.0` under the site's address
- **THEN** the page shows release 0.5.0 at the top of the view

### Requirement: Readable without scripting
The changelog page SHALL show every release and entry as ordinary page content, without scripts and without requests to other sites.

#### Scenario: Scripting disabled
- **WHEN** the changelog page is viewed with scripting disabled
- **THEN** every release and entry is shown

### Requirement: Build fails on an unreadable changelog
If `CHANGELOG.md` is missing, or contains no release headings, the build SHALL fail with a message naming the problem, and SHALL NOT publish a changelog page that is empty or stale.

#### Scenario: File missing
- **WHEN** the site is built and `CHANGELOG.md` does not exist
- **THEN** the build fails and the message says the file is missing

#### Scenario: No releases found
- **WHEN** `CHANGELOG.md` has no release headings
- **THEN** the build fails and the message says no releases were found

### Requirement: Current after each release
After the change that adds a release to `CHANGELOG.md` is merged, the changelog page SHALL include that release without any manual edit to the site.

#### Scenario: New release appears
- **WHEN** the release pull request that adds release 0.6.0 to `CHANGELOG.md` is merged
- **THEN** the changelog page lists 0.6.0 as the newest release after the workflow runs
