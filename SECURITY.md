# Security Policy

`go-dist` downloads official Go release archives, verifies them against the SHA-256 in the official release metadata, and unpacks them into a user-owned directory. Unpacking is defensive even though the checksum already covers genuine releases: entries must lie inside the archive's `go/` directory, nothing is created beneath a symbolic link, every symbolic link must resolve inside that directory, only gzip-compressed tar archives are accepted, and file modes are stripped of setuid, setgid, sticky, and group or other write bits. A violation rejects the whole archive. The default is switched with one atomic rename, so it is always the old version or the new one, never a mix. The `go-dist` command never edits shell or system configuration: `go-dist init` only prints shell code. The installer adds one marked block to one shell startup file unless `GODIST_NO_MODIFY_PROFILE=1` is set, writes it through a temporary file in the same directory, keeps the file's mode, and follows a symbolic link rather than replacing it; the uninstaller removes exactly that block.

## Verifying go-dist releases

Release archives, `SHA256SUMS`, and the `install.sh` and `uninstall.sh` scripts are signed with keyless Cosign by this repository's release workflow. Trust a `go-dist` artifact only when its certificate identity is exactly

`https://github.com/ayeshLK/go-dist/.github/workflows/release.yml@refs/heads/master`

and its OIDC issuer is `https://token.actions.githubusercontent.com`. The installer enforces both, checks that the signed manifest names the requested release, and verifies the archive checksum before it replaces the executable. Never weaken these checks. How to verify a release by hand, scripts included, is shown below.

The one-line commands pipe a script into `bash`, so they trust that script before any signature can be checked on the pipe. They fetch it from the latest stable release (`releases/latest/download/`), never from a branch, so a change to a script reaches users only through the same signed release as the binary, which follows the process described in [Release process and its limits](#release-process-and-its-limits). The repository copies under `scripts/` are not signed; do not run them from a branch you have not read. Anyone who wants to check first should download the script from the latest release, verify its signature, read it, and run it, as shown below. Both scripts run all of their logic inside a function that is called on their last line, so a download that is cut short runs nothing, and `uninstall.sh` removes the go-dist home (the managed Go distributions and everything else under `~/.go-dist`, or `GODIST_HOME`) only when `GODIST_PURGE=1` is set explicitly, and then only if the directory carries the marker file go-dist writes when it creates its home, so a directory go-dist did not create is never purged. go-dist likewise never adopts a non-empty directory that has no marker.

### Verify by hand

Download what you need together with its `.sig` and `.pem` files, then run:

```sh
identity='^https://github\.com/ayeshLK/go-dist/\.github/workflows/release\.yml@refs/heads/master$'
issuer='https://token.actions.githubusercontent.com'

# The installer script: verify it, read it, then run it. It installs the latest release.
base="https://github.com/ayeshLK/go-dist/releases/latest/download"
for f in install.sh install.sh.sig install.sh.pem; do curl -fsSLO "$base/$f"; done
cosign verify-blob --signature install.sh.sig --certificate install.sh.pem \
  --certificate-identity-regexp "$identity" --certificate-oidc-issuer "$issuer" install.sh
less install.sh
bash install.sh

# An archive and the manifest of any release, by hand:
VERSION=vX.Y.Z   # the release to check
ver="${VERSION#v}"
base="https://github.com/ayeshLK/go-dist/releases/download/$VERSION"
archive="go-dist_${ver}_linux_amd64.tar.gz"   # pick your platform
for f in SHA256SUMS SHA256SUMS.sig SHA256SUMS.pem "$archive" "$archive.sig" "$archive.pem"; do curl -fsSLO "$base/$f"; done
cosign verify-blob --signature SHA256SUMS.sig --certificate SHA256SUMS.pem \
  --certificate-identity-regexp "$identity" --certificate-oidc-issuer "$issuer" SHA256SUMS
grep '^# version=' SHA256SUMS     # must match the release you expect
grep "$archive" SHA256SUMS | sha256sum -c -   # use `shasum -a 256 -c -` on macOS
cosign verify-blob --signature "$archive.sig" --certificate "$archive.pem" \
  --certificate-identity-regexp "$identity" --certificate-oidc-issuer "$issuer" "$archive"
```

To build from source instead, run `go build -o go-dist .`.

## Release process and its limits

A release is built only from a merged release pull request that either has an approving review from a user with write access other than its author or was merged by a repository administrator (the sole-maintainer case, logged as a warning), tested, signed, verified on all four supported platforms, and published after approval in the protected `release` environment.

This repository currently has a single maintainer, who both starts a release and approves its publication. GitHub's self-review prevention cannot be enabled in that setup, so the approval is a deliberate second step rather than a second person's review. Administrator bypass is also allowed on the `release` environment, so the sole maintainer could skip the approval step; it is a process control, not an enforced one. Adding a second maintainer should turn on self-review prevention, disable administrator bypass, and require a reviewed release pull request. Release signing and the `RELEASE_PLEASE_TOKEN` credential are the main assets to protect.

Signing happens before the publication approval so the signed artifacts can be tested natively. A release run that is rejected can therefore leave validly signed artifacts in the Sigstore transparency log and as an expiring workflow artifact. They are not published releases; users and the installer only consider published, stable releases.

## Supported versions

Only the latest published release receives security fixes. The `master` branch is the source for future releases, not a supported install. Fixes are delivered in a new signed release; install it over the existing executable and your managed Go distributions are preserved.

## Reporting a vulnerability

Please do not report vulnerabilities in public issues or pull requests. Use the repository's private vulnerability reporting form at `https://github.com/ayeshLK/go-dist/security/advisories/new`, or contact the maintainer privately before disclosure. Include the affected version, operating system, reproduction steps, impact, and prerequisites.
