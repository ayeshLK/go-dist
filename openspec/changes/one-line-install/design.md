# Design

## Context

The release pipeline builds four archives and `SHA256SUMS` (`scripts/build-release.sh`), signs those five files keylessly (`release.yml`), allowlists exactly 15 assets (`scripts/list-release-assets.sh`), runs native verification and an install, upgrade, and uninstall round trip on each target with the repository copies of `scripts/install.sh` and `scripts/uninstall.sh`, publishes, and re-verifies the published assets. The installer verifies the manifest signature, the signed version, the archive checksum, and the archive signature, then replaces the executable atomically; running it again is already an upgrade. The uninstaller removes the executable only. Neither script is signed or published, and neither has been designed to be piped from `curl`. See [the proposal](proposal.md).

## Goals / Non-Goals

**Goals:** three documented one-liners (install, update, uninstall) whose scripts come from the signed, approved release rather than from `master`; scripts that are safe to pipe; clear results from install and update; an explicit, guarded way to remove managed data.

**Non-Goals:** an in-CLI `self-update`, baking the release version into the published script, Windows, and a signature check that runs before a piped script executes (impossible in a pipe; the manual verification route covers it).

## Decisions

### Scripts are signed release assets

`build-release.sh` copies `scripts/install.sh` and `scripts/uninstall.sh` into the output directory unchanged. The signing step loops over them with the archives and the manifest, using the same keyless identity, so a user can verify a script with the command the README already shows for archives. `list-release-assets.sh` expects exactly four archives, `SHA256SUMS`, the two scripts, and a `.sig` and `.pem` for each of those seven files: 21 assets. The scripts are not added to `SHA256SUMS`: the manifest stays "archives only", which the installer and the tests rely on, and each script has its own signature.

The point of the change is that script changes now travel through the same reviewed, tested, approved, signed release as the binary. A script merged to `master` reaches users only when a release is published.

### The one-liners use the latest-release download URL

`https://github.com/ayeshLK/go-dist/releases/latest/download/install.sh` is a GitHub redirect to the newest published, non-draft, non-prerelease release, so the script a user pipes always comes from a stable release and no API call is made to find it. Install and update are the same command. The script itself still resolves the release to install through the API as it does today (or from `GODIST_VERSION`), so the known limitation is the unauthenticated API rate limit; baking the version into the published script would remove it and is left for later.

Before the first release exists, `releases/latest` does not resolve, so the one-liners work only once v0.1.0 is published. The README says to use the tag-pinned route until then.

### Safe to pipe

Bash runs a piped script as it arrives, so a download cut short could execute a partial command. Each script wraps all its logic in a `main` function and calls `main "$@"` as its last line; a truncated script therefore defines nothing complete and runs nothing. Neither script reads stdin or uses `$0`, `BASH_SOURCE`, or its own path, and neither prompts, since stdin is the script when piped. Confirmation of destructive actions is by explicit environment variable only.

### The installer reports what it did

Before replacing, the installer runs the existing executable's `version` command, with a short timeout, and keeps the reported release if the output has the form `go-dist <version>`. After a verified install it prints one of three messages: `installed go-dist <new>`, `installed go-dist <new> (previously <old>)`, or `installed go-dist <new> (already at this version)`. If the existing file does not report a version (corrupt, not executable, or foreign) it prints `installed go-dist <new> (previous version could not be read)` and proceeds. The message is neutral about direction so that pinning an older release does not read as an upgrade. The installer does not skip the download when the version matches: re-running stays a way to repair a damaged executable, and the cost is one small download.

### Opt-in purge in the uninstaller

`GODIST_PURGE=1` extends the uninstaller to also remove the managed Go distributions and configuration. It computes the directory the way the CLI does: `$XDG_CONFIG_HOME/go-dist` (default `$HOME/.config/go-dist`) on Linux and `$HOME/Library/Application Support/go-dist` on macOS. It refuses unless that path is a real directory (not a link) whose base name is exactly `go-dist`, and the check runs before anything is removed. It prints the directory it is about to remove, removes the executable and then the directory, and reminds the user to delete the managed `bin` directory from their `PATH`. Without the variable it behaves exactly as today. No confirmation prompt exists, because a piped script has no terminal; the explicit variable is the confirmation.

### The release pipeline runs the published scripts

The native verification job runs `dist/install.sh` and `dist/uninstall.sh` (the signed copies) instead of the repository copies, and adds a piped run (`cat dist/install.sh | bash` against the local release directory). The post-publish job, in release mode only, downloads `releases/latest/download/install.sh` and `uninstall.sh` and requires them to be byte-identical to the signed build output, which verifies the user-facing URL end to end. The existing allowlist comparison covers the larger asset set because it is driven by `list-release-assets.sh`.

## Risks / Trade-offs

- A piped script cannot be verified before it runs. → It comes from a signed, approved release rather than a branch; the README keeps the read-then-run and manual signature routes for cautious users and says plainly what the one-liner trusts.
- The release workflow only runs on publication, so its edits are exercised for real only at the first release. → The asset set, the script copies, and the piped behavior are all covered by the release-script tests that run on every pull request; the workflow edits are kept small and use the same helper scripts.
- The unauthenticated GitHub API limit (60 requests per hour per address) can fail "latest" resolution behind a shared address. → The installer's error already names the failure; users can set `GODIST_VERSION` to skip it. Baking the version is the follow-up.
- Purge deletes user data. → Opt-in by explicit variable, a strict path check, a listing before removal, and no effect on Go installations outside the `go-dist` directory.
