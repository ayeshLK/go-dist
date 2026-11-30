# Contributing

## Toolchain

Use a recent stable Go release (CI uses 1.26.11). The module declares Go 1.23 as the minimum supported version, which CI also verifies.

## Local checks

```sh
make check
```

`make check` does not modify source files. It fails and lists any tracked Go file that needs `gofmt`, then runs `go mod verify`, `go vet`, `go test`, and builds the CLI to `bin/go-dist` (ignored by git). Run `gofmt -w` yourself to fix formatting.

## Smoke test

`scripts/smoke.sh` builds the CLI and installs two official Go releases (1.25.0 and 1.26.2) using an isolated home directory, then checks the default and the `toolchain`-directive selection. It requires network access to go.dev and works on Linux and macOS:

```sh
scripts/smoke.sh
```

Set `SMOKE_LATEST=1` to also install the newest stable Go (an extra download of roughly 70 MB, not pinned to a version); CI enables it on one platform. Set `SMOKE_CONCURRENT=1` to also run two installs of one version at once and interrupt an install with SIGTERM (two more downloads; CI enables it on the same platform). Set `GODIST_BIN` to an absolute path to test a prebuilt binary instead of building one (release verification does this). Set `EXPECT_ARCH` (`amd64` or `arm64`) to assert the machine architecture. CI runs it natively on Linux and macOS for both architectures.

## The site

The project site (home page and changelog) lives in `site/` and is published to GitHub Pages at `https://ayeshlk.github.io/go-dist/`. The home page is hand-written HTML, CSS, and a little script, with no framework and no third-party requests. The changelog page is not committed: `site/gen` builds it from `CHANGELOG.md` every time the site is built, so a release shows up on it without anyone editing the site.

Build and preview it under the same `/go-dist/` path it is served from (links are relative, and this is how you catch one that is not):

```sh
scripts/build-site.sh
preview="$(mktemp -d)" && ln -s "$PWD/_site" "$preview/go-dist"
python3 -m http.server 8000 --directory "$preview"
```

Then open `http://localhost:8000/go-dist/`. `_site/` is build output and ignored by git. The build fails, and writes nothing, if `CHANGELOG.md` is missing or has no releases. It replaces its output directory, so it refuses to touch the checkout, a parent of it, `/`, or your home directory, and any other directory unless that is empty, named exactly `_site`, or left by an earlier build.

`go test -run Site .` checks what the site says against the tool: every command and flag has a help page, the install command matches the README, the MCP tools and exit statuses are real, and the pages load nothing from other origins. `go test ./site/gen` tests the changelog generator. Both run in `go test ./...` and in the site workflow.

The workflow in `.github/workflows/site.yml` publishes on a push to `master` that changes `site/`, `CHANGELOG.md`, `scripts/build-site.sh`, or the workflow itself, and on manual run. To turn Pages on for a repository, set Settings, Pages, Source to **GitHub Actions**, and make sure the `github-pages` environment accepts deployments from `master`. There is no release trigger, because a release event runs on a tag, which that environment normally refuses.

## Versions and releases

go-dist stays below 1.0.0 until the maintainer declares otherwise. The first release is **0.1.0**. Below 1.0.0 a feature or a breaking change raises the minor number (0.1.0 to 0.2.0) and a fix raises the patch number (0.2.0 to 0.2.1); nothing reaches 1.0.0 by accident. This is set in `release-please-config.json` (`initial-version` and `bump-minor-pre-major`) and checked in CI by `scripts/test-release-config.sh`. Without `initial-version`, Release Please starts an unreleased project at 1.0.0 whatever the manifest says.

What users can rely on before 1.0.0, and what counts as breaking, is in [docs/stability.md](docs/stability.md). Mark a breaking change with a `!` after the commit type (`feat!: ...`) or a `BREAKING CHANGE:` footer. Like `Release-As`, the marker has to be in a **commit message**: Release Please builds the **BREAKING CHANGES** changelog heading from it, and text only in the pull request description is dropped when the pull request is squashed.

Before you publish a release, compare the release pull request's changelog with the changes merged since the last release. If one of them changed a command, flag, exit status, JSON field, or MCP tool name that the stability page lists and the changelog has no **BREAKING CHANGES** entry for it, stop and fix the marker first.

To declare 1.0.0, add a commit whose message carries a `Release-As: 1.0.0` footer. The footer has to be in a **commit message**, not in the pull request description: this repository squashes with the commit messages as the squashed message, so text typed only into a pull request body is dropped and the version silently stays below 1.0.0. An empty commit is enough:

```sh
git commit --allow-empty -m "chore: release 1.0.0" -m "Release-As: 1.0.0"
```

The **Prepare release** workflow only runs when you start it (`workflow_dispatch`), so the open release pull request does not update when you push. Run the workflow to refresh it, for example after changing the release configuration, and check its title and the version in `.release-please-manifest.json` before releasing.
