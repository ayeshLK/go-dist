# Proposal

## Why

Installing go-dist today means downloading the installer from a release tag, reading it, and running it with an environment variable, and the README says so because the installer is not itself signed. Removing it means finding `scripts/uninstall.sh` in a checkout. The sibling project komposyn-lg offers a single `curl … | bash` for install, update, and uninstall. Matching that is easy, but pointing the one-liner at `master` would run whatever was last merged, with no release approval and no signature. This change gives go-dist the same one-line experience while keeping the scripts inside the signed, reviewed release.

## What Changes

- `install.sh` and `uninstall.sh` become signed release assets: each gets a keyless Cosign signature and certificate with the same identity as the archives, and the release asset set grows from 15 files to 21. They are built into the release output, tested, and published like everything else.
- The README documents three one-liners fetched from `https://github.com/ayeshLK/go-dist/releases/latest/download/`: install and update (the same command, since the installer already replaces the executable atomically) and uninstall. The tag-pinned, read-then-run route stays as the cautious alternative, and pinning still works through `GODIST_VERSION`.
- Both scripts are safe to pipe: all logic runs inside a function called on the last line, so a truncated download executes nothing, and nothing reads from stdin.
- The installer reports what it did: a fresh install, a replacement with the previous version named, or a reinstall of the same version. It reads the previous version from the existing executable and tolerates one that cannot report it.
- The uninstaller stays executable-only by default and gains an explicit opt-in (`GODIST_PURGE=1`) that lists, then removes, the managed Go distributions and configuration directory, refuses any path that is not a real directory named `go-dist`, and reminds the user about their `PATH` entry.
- The release workflow signs the scripts, runs the signed `install.sh` and `uninstall.sh` (including a piped run) in the native verification jobs, and after publication checks that the `latest/download` URLs serve the published scripts.
- Out of scope: an in-CLI `self-update` (it would mean doing Cosign verification inside the CLI), baking the release version into the published script (the script keeps resolving "latest" itself, so the GitHub API rate limit remains a known limitation), Windows, and signing the repository copy of the scripts.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cli-release-distribution`: The signed-artifacts requirement covers the scripts and the one-line source, the installation requirement covers piped runs and result reporting, and the uninstallation requirement gains the explicit purge.

## Impact

- `scripts/install.sh`, `scripts/uninstall.sh`, `scripts/build-release.sh`, `scripts/list-release-assets.sh`, `scripts/test-release-assets.sh`, `scripts/test-installer-trust.sh`, `.github/workflows/release.yml`, `README.md`, `SECURITY.md`, and `CONTRIBUTING.md` where they describe the scripts.
- Release contents: 21 assets instead of 15. The one-liners work only after the first release is published (`releases/latest` does not exist before then).
