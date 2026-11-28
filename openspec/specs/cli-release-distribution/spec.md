# cli-release-distribution Specification

## Purpose

Defines how go-dist releases are produced, signed, published, installed, and removed, so users can verify that an executable came from the project's reviewed release workflow before it replaces anything on their machine.

## Requirements

### Requirement: Signed release artifacts
Each published release SHALL contain one archive per supported target (Linux and macOS on amd64 and arm64), a `SHA256SUMS` manifest, and a keyless Cosign signature and certificate for every archive and for the manifest, and no other assets.

#### Scenario: Complete asset set
- **WHEN** a release is published
- **THEN** it contains exactly four archives, `SHA256SUMS`, and a signature and certificate for each of those five files

#### Scenario: Signature identity
- **WHEN** a user verifies any release asset with Cosign
- **THEN** verification succeeds only for a certificate issued to the project's release workflow on `master` by the GitHub Actions OIDC issuer

### Requirement: Reviewed and tested publication
A release SHALL be published only from a merged, reviewed release pull request, from the exact commit that passed the release checks, and only after a designated maintainer approves publication.

#### Scenario: No reviewed release
- **WHEN** publication is requested and there is not exactly one merged, pending release pull request
- **THEN** the release is not built or published

#### Scenario: Release source not reviewed
- **WHEN** the merged release pull request lacks an approving review from a user with write access other than its author and was not merged by a repository administrator, or a recovery commit includes changes that were not merged through a pull request satisfying the same rule
- **THEN** the release is not built or published

#### Scenario: Tag matches tested commit
- **WHEN** a release is published
- **THEN** its tag resolves to the commit that was built, tested, and signed, and an existing tag at a different commit stops the release

#### Scenario: Failed native verification
- **WHEN** any native verification of a release archive fails
- **THEN** the release remains unpublished

#### Scenario: Unprotected publication environment
- **WHEN** the publication environment lacks required reviewers or is not restricted to `master`
- **THEN** the release is not published

#### Scenario: Failure after publication
- **WHEN** verification or cleanup fails after a release is published
- **THEN** the published assets are left unchanged and verification can be re-run without rebuilding or republishing

### Requirement: Verified installation
The installer SHALL download a stable release, verify the manifest's signature and signed version against the requested tag, verify the target archive's checksum and signature, and only then replace the installed executable.

#### Scenario: Verified install or upgrade
- **WHEN** a user runs the installer and verification succeeds
- **THEN** the executable is installed or replaced, `go-dist version` reports the installed release, and managed Go distributions and configuration are preserved

#### Scenario: Verification failure
- **WHEN** the checksum does not match or the certificate identity or signature is invalid
- **THEN** the installer exits with an error and leaves any existing executable unchanged

#### Scenario: Release mismatch
- **WHEN** a validly signed archive and manifest belong to a different release than the requested tag
- **THEN** the installer exits with an error and leaves any existing executable unchanged

#### Scenario: Unsupported platform
- **WHEN** the installer runs on an unsupported operating system or architecture
- **THEN** it exits with an error before downloading anything

#### Scenario: Stable releases only
- **WHEN** the installer resolves the latest release without a requested version
- **THEN** it ignores drafts and prereleases and accepts only tags of the form `vMAJOR.MINOR.PATCH`

### Requirement: Uninstallation
The uninstaller SHALL remove only the installed `go-dist` executable.

#### Scenario: Uninstall
- **WHEN** a user runs the uninstaller
- **THEN** the executable is removed and managed Go distributions and configuration remain
