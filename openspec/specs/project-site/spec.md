# project-site Specification

## Purpose

Defines the public go-dist web page: what it tells a visitor, how it presents the two audiences of the tool, and the qualities it keeps (accuracy, accessibility, no tracking) so the page stays a faithful front door to the project.

## Requirements

### Requirement: Home page structure
The home page SHALL present these sections in this order: hero, problem, for developers, for agents, trust, footer.

#### Scenario: Visitor scrolls the home page
- **WHEN** a visitor reads the home page from top to bottom
- **THEN** the sections appear in the order hero, problem, for developers, for agents, trust, footer

#### Scenario: No social-proof wall
- **WHEN** the home page is published
- **THEN** it contains no star counts, download counts, user counts, or similar popularity figures

### Requirement: Hero headline
The hero heading SHALL read "Manage your Go distributions, whether you are a human or an agent." and SHALL NOT promise anything the tool does not do.

#### Scenario: Headline shown
- **WHEN** the home page loads
- **THEN** the hero heading reads "Manage your Go distributions, whether you are a human or an agent."

#### Scenario: No blanket "nothing changes" claim
- **WHEN** the hero is read
- **THEN** it does not claim that installing or using go-dist changes nothing on the machine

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
The "for developers" section SHALL show a short terminal transcript of three commands: installing a Go version, checking it with `go version`, and switching to another installed version with `go-dist use`. The "for agents" section SHALL show `go-dist exec` and the MCP server configuration.

#### Scenario: Developer transcript
- **WHEN** a visitor views the "for developers" section
- **THEN** it shows `go-dist install`, `go version`, and `go-dist use`, in that order, each with its output, and the output is what the tool prints

#### Scenario: Agent demonstration
- **WHEN** a visitor views the "for agents" section
- **THEN** it shows a `go-dist exec <version> -- <command>` example and the MCP client configuration that runs `go-dist mcp`

### Requirement: Content matches the shipped tool
Commands, flags, tool names, exit statuses, and install steps shown on the site SHALL match what the released go-dist does.

#### Scenario: Install block in the hero
- **WHEN** a visitor reads the hero
- **THEN** a line telling them to run it is followed by the install command from the README, and by the requirements: `bash`, `curl`, `cosign`, and the supported systems (Linux and macOS, amd64 and arm64)

#### Scenario: Shell profile edit disclosed in the hero
- **WHEN** a visitor reads the hero's install block
- **THEN** it states that the installer adds one block to the shell startup file and names `GODIST_NO_MODIFY_PROFILE=1` as the way to skip it

#### Scenario: Installer details point to the README
- **WHEN** a visitor wants to know what else the installer does, or how to update or uninstall
- **THEN** the hero links to the README's install section, which also describes the startup file edit and `GODIST_NO_MODIFY_PROFILE=1`

#### Scenario: Site claim contradicts the tool
- **WHEN** a command, flag, or install step on the site no longer matches the released tool
- **THEN** the check that guards site content fails before the site is deployed

### Requirement: MCP tools that run code carry their warning
The site SHALL NOT present an MCP tool that runs arbitrary code, such as `go_dist_go`, without saying that it does and that it should not be auto-approved. The site MAY leave such a tool to the README and the agent reference, which carry that warning.

#### Scenario: Tool left to the README
- **WHEN** the agents section lists the MCP tools
- **THEN** it lists only tools that do not run arbitrary code, and says that the README and agent reference cover the rest

#### Scenario: Tool listed on the page
- **WHEN** the page names `go_dist_go`
- **THEN** it also says that the tool runs arbitrary code and that it should not be auto-approved

### Requirement: Copyable commands
Every command a visitor is expected to run SHALL have a control that copies exactly that command, and the command SHALL still be selectable as text if the control is unavailable.

#### Scenario: Copy the install command
- **WHEN** a visitor activates the copy control on the install command
- **THEN** the clipboard holds the full install command with no prompt characters or output

#### Scenario: Scripting unavailable
- **WHEN** the page is viewed with scripting disabled
- **THEN** every command is still readable and selectable, and no inert copy control is shown

### Requirement: Readable without animation
The terminal transcripts SHALL animate by default and SHALL show their complete text, without animation, for visitors who ask for reduced motion or have scripting disabled.

#### Scenario: Reduced motion requested
- **WHEN** a visitor's system requests reduced motion
- **THEN** each transcript shows its full text immediately with no typing animation

#### Scenario: Scripting disabled
- **WHEN** the page is viewed with scripting disabled
- **THEN** each transcript shows its full text

### Requirement: Accessible interaction
The site SHALL be fully operable by keyboard with a visible focus indicator, SHALL announce the result of a copy action, SHALL NOT make a screen reader read partly typed transcript text, and SHALL meet WCAG AA text contrast in both themes.

#### Scenario: Keyboard copy
- **WHEN** a visitor focuses a copy control with the keyboard and activates it
- **THEN** the command is copied, the focus indicator was visible, and a "copied" state is announced

#### Scenario: Transcript read by a screen reader
- **WHEN** a transcript is animating and a screen reader reads it
- **THEN** the reader gets the complete transcript text, not a partly typed line

#### Scenario: Contrast in both themes
- **WHEN** body text, links, and transcript text are measured in the dark and the light theme
- **THEN** each meets a contrast ratio of at least 4.5 to 1 against its background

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

### Requirement: Works under a project path
The site SHALL work when served from a sub-path such as `https://ayeshlk.github.io/go-dist/`, so every internal link and asset SHALL be relative to the page, and no internal `href` or `src` SHALL begin with `/`.

#### Scenario: Assets load under the sub-path
- **WHEN** the home page and the changelog page are served from `/go-dist/`
- **THEN** every stylesheet, script, and image loads without a 404

#### Scenario: No root-relative internal link
- **WHEN** the site is checked before deployment
- **THEN** no internal `href` or `src` begins with `/`

### Requirement: No tracking
The site SHALL NOT include analytics, advertising, or third-party scripts, SHALL NOT set cookies, and SHALL declare a content security policy that makes the browser load resources only from the site's own origin.

#### Scenario: Network requests on load
- **WHEN** the home page loads
- **THEN** every request goes to the site's own origin and none sets a cookie

#### Scenario: Foreign resource blocked
- **WHEN** a page tried to load a script, stylesheet, image, or font from another origin
- **THEN** the browser refuses it because of the page's content security policy

#### Scenario: Outbound links allowed
- **WHEN** a visitor follows the navigation link to GitHub
- **THEN** the link works, because the policy restricts loaded resources and not links

### Requirement: Shared navigation
The home page and the changelog page SHALL share one navigation bar with Home, Changelog, Docs, and GitHub, marking the current page. Docs SHALL link to the README on GitHub.

#### Scenario: Current page marked
- **WHEN** a visitor is on the changelog page
- **THEN** the Changelog item in the navigation is marked as the current page

#### Scenario: Navigation present on both pages
- **WHEN** a visitor opens the home page or the changelog page
- **THEN** the same navigation items are shown

#### Scenario: Docs destination
- **WHEN** a visitor activates Docs in the navigation
- **THEN** they reach the README on GitHub

### Requirement: Footer links
The footer SHALL link to the repository, the changelog, the troubleshooting guide (`docs/troubleshooting.md`), the agent reference (`AGENTS.md`), and the license.

#### Scenario: Footer on the home page
- **WHEN** a visitor reaches the footer
- **THEN** it offers links to the repository, changelog, troubleshooting guide, agent reference, and license

### Requirement: Shareable previews
Each page SHALL declare a title, a description, and a preview image whose address is absolute and includes the site's sub-path, so a link to it shows a meaningful preview when shared.

#### Scenario: Link shared
- **WHEN** a page's metadata is read by a link previewer
- **THEN** it provides that page's title, description, and an absolute preview image URL that loads

### Requirement: Automated publication
The site SHALL be published to GitHub Pages by a workflow that runs when the site or `CHANGELOG.md` changes on the default branch, and on manual request. Runs SHALL queue and SHALL NOT cancel one another.

#### Scenario: Site files change
- **WHEN** a change to the site files or the build script is merged to the default branch
- **THEN** the workflow publishes the updated site

#### Scenario: Changelog changes
- **WHEN** a change to `CHANGELOG.md` is merged to the default branch
- **THEN** the workflow publishes the site so the changelog includes it

#### Scenario: Manual run
- **WHEN** a maintainer starts the workflow manually
- **THEN** it publishes the site from the default branch

#### Scenario: Two runs close together
- **WHEN** a second run starts while a publish is still running
- **THEN** the second waits for the first to finish and neither is cancelled

### Requirement: Releases are unaffected
Publishing the site SHALL NOT add, change, or remove any asset of a go-dist release, and SHALL NOT change the CLI or the release process.

#### Scenario: Release assets after a site change
- **WHEN** the site is published
- **THEN** the set of assets in every release is unchanged

### Requirement: Platforms, shells, and compatibility on the home page
The home page SHALL state the supported platforms (Linux and macOS, amd64 and arm64, with Windows unsupported) and the supported shells (bash, zsh, sh, fish), and SHALL link to the README's compatibility section and to the stability policy.

#### Scenario: Visitor checks platform and shell support
- **WHEN** a visitor reads the hero's install block
- **THEN** it names the supported operating systems, architectures, and shells, and says Windows is not supported

#### Scenario: Visitor wants the compatibility details
- **WHEN** a visitor follows the compatibility links
- **THEN** one reaches the README's behavior and compatibility section and the other reaches the stability policy

#### Scenario: Site and README disagree on support
- **WHEN** the platforms or shells on the site differ from those in the README
- **THEN** the check that guards site content fails before the site is deployed
