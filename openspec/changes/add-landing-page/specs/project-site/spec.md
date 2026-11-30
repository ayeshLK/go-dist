# Spec Delta

## Purpose

Defines the public go-dist web page: what it tells a visitor, how it presents the two audiences of the tool, and the qualities it keeps (accuracy, accessibility, no tracking) so the page stays a faithful front door to the project.

## ADDED Requirements

### Requirement: Home page structure
The home page SHALL present these sections in this order: hero, problem, for developers, for agents, install, trust, footer.

#### Scenario: Visitor scrolls the home page
- **WHEN** a visitor reads the home page from top to bottom
- **THEN** the sections appear in the order hero, problem, for developers, for agents, install, trust, footer

#### Scenario: No social-proof wall
- **WHEN** the home page is published
- **THEN** it contains no star counts, download counts, user counts, or similar popularity figures

### Requirement: Two audiences from the first screen
The hero SHALL address developers and agents together, with one entry point for each that reaches that audience's section from the first screen.

#### Scenario: Developer entry point
- **WHEN** a visitor activates the developer entry point in the hero
- **THEN** the page moves to the "for developers" section

#### Scenario: Agent entry point
- **WHEN** a visitor activates the agent entry point in the hero
- **THEN** the page moves to the "for agents" section

#### Scenario: Both entry points visible together
- **WHEN** the home page loads at desktop width
- **THEN** both entry points are visible without scrolling

### Requirement: Demonstrated usage
The "for developers" section SHALL show a terminal transcript that installs two Go versions, switches between them, and shows `go version` changing. The "for agents" section SHALL show `go-dist exec` and the MCP server configuration.

#### Scenario: Developer transcript
- **WHEN** a visitor views the "for developers" section
- **THEN** it shows `go-dist install`, `go-dist use`, and the `go version` output for more than one Go version

#### Scenario: Agent demonstration
- **WHEN** a visitor views the "for agents" section
- **THEN** it shows a `go-dist exec <version> -- <command>` example and the MCP client configuration that runs `go-dist mcp`

### Requirement: Content matches the shipped tool
Commands, flags, tool names, exit statuses, and install steps shown on the site SHALL match what the released go-dist does, and the install section SHALL state that the installer needs `cosign`.

#### Scenario: Install requirements stated
- **WHEN** a visitor reads the install section
- **THEN** it names `bash`, `curl`, and `cosign` as requirements and shows the install command from the README

#### Scenario: Site claim contradicts the tool
- **WHEN** a command, flag, or install step on the site no longer matches the released tool
- **THEN** the check that guards site content fails before the site is deployed

### Requirement: Copyable commands
Every command a visitor is expected to run SHALL have a control that copies exactly that command, and the command SHALL still be selectable as text if the control is unavailable.

#### Scenario: Copy the install command
- **WHEN** a visitor activates the copy control on the install command
- **THEN** the clipboard holds the full install command with no prompt characters or output

#### Scenario: Scripting unavailable
- **WHEN** the page is viewed with scripting disabled
- **THEN** every command is still readable and selectable

### Requirement: Readable without animation
The terminal transcripts SHALL animate by default and SHALL show their complete text, without animation, for visitors who ask for reduced motion or have scripting disabled.

#### Scenario: Reduced motion requested
- **WHEN** a visitor's system requests reduced motion
- **THEN** each transcript shows its full text immediately with no typing animation

#### Scenario: Scripting disabled
- **WHEN** the page is viewed with scripting disabled
- **THEN** each transcript shows its full text

### Requirement: Theming
The site SHALL use a dark theme by default and SHALL follow the visitor's system light or dark setting.

#### Scenario: System prefers light
- **WHEN** a visitor's system prefers a light color scheme
- **THEN** the site renders with a light theme

#### Scenario: System prefers dark
- **WHEN** a visitor's system prefers a dark color scheme, or states no preference
- **THEN** the site renders with a dark theme

### Requirement: Responsive layout
The site SHALL be usable from a 320 CSS pixel wide viewport upward, with no horizontal scrolling of the page and no content cut off.

#### Scenario: Phone width
- **WHEN** the home page is viewed at a 320 pixel wide viewport
- **THEN** the page does not scroll horizontally and every section is readable

#### Scenario: Long commands on a narrow screen
- **WHEN** a command is wider than the viewport
- **THEN** the command's block scrolls within itself and the page does not

### Requirement: No tracking
The site SHALL NOT include analytics, advertising, or third-party scripts, and SHALL NOT set cookies.

#### Scenario: Network requests on load
- **WHEN** the home page loads
- **THEN** every request goes to the site's own origin and none sets a cookie

### Requirement: Shared navigation
The home page and the changelog page SHALL share one navigation bar that links to Home, Changelog, the documentation, and the GitHub repository, and marks the current page.

#### Scenario: Current page marked
- **WHEN** a visitor is on the changelog page
- **THEN** the Changelog item in the navigation is marked as the current page

#### Scenario: Navigation present on both pages
- **WHEN** a visitor opens the home page or the changelog page
- **THEN** the same navigation items are shown

### Requirement: Shareable previews
Each page SHALL declare a title, a description, and a preview image so a link to it shows a meaningful preview when shared.

#### Scenario: Link shared
- **WHEN** a page's metadata is read by a link previewer
- **THEN** it provides that page's title, description, and a preview image

### Requirement: Automated publication
The site SHALL be published to GitHub Pages by a workflow that runs when the site changes on the default branch, when a release is published, and on manual request.

#### Scenario: Site files change
- **WHEN** a change to the site files is merged to the default branch
- **THEN** the workflow publishes the updated site

#### Scenario: Release published
- **WHEN** a release is published
- **THEN** the workflow publishes the site so the changelog includes that release

#### Scenario: Manual run
- **WHEN** a maintainer starts the workflow manually
- **THEN** it publishes the site from the default branch

### Requirement: Releases are unaffected
Publishing the site SHALL NOT add, change, or remove any asset of a go-dist release, and SHALL NOT change the CLI or the release process.

#### Scenario: Release assets after a site change
- **WHEN** the site is published
- **THEN** the set of assets in every release is unchanged
