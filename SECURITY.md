# Security Policy

`go-dist` downloads official Go release archives, verifies them against the SHA-256 in the official release metadata, and unpacks them into a user-owned directory. Unpacking is defensive even though the checksum already covers genuine releases: entries must lie inside the archive's `go/` directory, nothing is created beneath a symbolic link, every symbolic link must resolve inside that directory, only gzip-compressed tar archives are accepted, and file modes are stripped of setuid, setgid, sticky, and group or other write bits. A violation rejects the whole archive. It does not edit shell or system configuration.

## Verifying go-dist releases

Release archives and `SHA256SUMS` are signed with keyless Cosign by this repository's release workflow. Trust a `go-dist` artifact only when its certificate identity is exactly

`https://github.com/ayeshLK/go-dist/.github/workflows/release.yml@refs/heads/master`

and its OIDC issuer is `https://token.actions.githubusercontent.com`. `scripts/install.sh` enforces both, checks that the signed manifest names the requested release, and verifies the archive checksum before it replaces the executable. Never weaken these checks. The README shows how to verify a release by hand.

`scripts/install.sh` is not signed. Fetch it from a release tag rather than a branch, and read it before you run it.

## Release process and its limits

A release is built only from a merged release pull request that either has an approving review from a user with write access other than its author or was merged by a repository administrator (the sole-maintainer case, logged as a warning), tested, signed, verified on all four supported platforms, and published after approval in the protected `release` environment.

This repository currently has a single maintainer, who both starts a release and approves its publication. GitHub's self-review prevention cannot be enabled in that setup, so the approval is a deliberate second step rather than a second person's review. Administrator bypass is also allowed on the `release` environment, so the sole maintainer could skip the approval step; it is a process control, not an enforced one. Adding a second maintainer should turn on self-review prevention, disable administrator bypass, and require a reviewed release pull request. Release signing and the `RELEASE_PLEASE_TOKEN` credential are the main assets to protect.

Signing happens before the publication approval so the signed artifacts can be tested natively. A release run that is rejected can therefore leave validly signed artifacts in the Sigstore transparency log and as an expiring workflow artifact. They are not published releases; users and the installer only consider published, stable releases.

## Supported versions

Only the latest published release receives security fixes. The `master` branch is the source for future releases, not a supported install. Fixes are delivered in a new signed release; install it over the existing executable and your managed Go distributions are preserved.

## Reporting a vulnerability

Please do not report vulnerabilities in public issues or pull requests. Use the repository's private vulnerability reporting form at `https://github.com/ayeshLK/go-dist/security/advisories/new`, or contact the maintainer privately before disclosure. Include the affected version, operating system, reproduction steps, impact, and prerequisites.
