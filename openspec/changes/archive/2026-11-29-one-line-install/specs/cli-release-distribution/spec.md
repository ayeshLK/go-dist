# Spec Delta

## MODIFIED Requirements

### Requirement: Signed release artifacts
Each published release SHALL contain one archive per supported target (Linux and macOS on amd64 and arm64), a `SHA256SUMS` manifest, the `install.sh` and `uninstall.sh` scripts, and a keyless Cosign signature and certificate for each of those files, and no other assets.

#### Scenario: Complete asset set
- **WHEN** a release is published
- **THEN** it contains exactly four archives, `SHA256SUMS`, `install.sh`, `uninstall.sh`, and a signature and certificate for each of those seven files

#### Scenario: Signature identity
- **WHEN** a user verifies any release asset with Cosign
- **THEN** verification succeeds only for a certificate issued to the project's release workflow on `master` by the GitHub Actions OIDC issuer

#### Scenario: Published scripts are the tested scripts
- **WHEN** a release is published
- **THEN** the `install.sh` and `uninstall.sh` published under the release's tag are byte-for-byte the scripts that passed native verification for that release

#### Scenario: One-line source
- **WHEN** a user downloads `install.sh` or `uninstall.sh` from the project's `releases/latest/download/` location after a stable release is published
- **THEN** they receive the scripts of that release, which are verified to match after publication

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

#### Scenario: Piped installation
- **WHEN** the installer is piped into `bash` instead of being run from a file
- **THEN** it behaves exactly as when run from a file, never waits for input, and does not depend on its own file path

#### Scenario: A truncated script does nothing harmful
- **WHEN** the installer script is cut short while being piped into `bash`
- **THEN** it never leaves a partial change: it fails without installing, replacing, or removing anything, or, if only its final line is lost, it does not run

#### Scenario: Installation reports its result
- **WHEN** the installer succeeds
- **THEN** it says which release it installed, naming the previous release when it replaced one and saying so when the same release was already installed

#### Scenario: Previous version cannot be read
- **WHEN** the installer replaces an executable that does not report a version
- **THEN** installation proceeds and the installer says the previous version could not be read

### Requirement: Uninstallation
The uninstaller SHALL remove only the installed `go-dist` executable, unless the user explicitly asks it to also remove the managed Go distributions and configuration.

#### Scenario: Uninstall
- **WHEN** a user runs the uninstaller
- **THEN** the executable is removed and managed Go distributions and configuration remain

#### Scenario: Not installed
- **WHEN** the uninstaller runs and no `go-dist` executable is installed
- **THEN** it says so, removes nothing, and succeeds

#### Scenario: Piped uninstallation
- **WHEN** the uninstaller is piped into `bash`
- **THEN** it behaves as when run from a file, never waits for input, and a script cut short removes nothing

#### Scenario: Explicit purge
- **WHEN** a user runs the uninstaller with the purge option
- **THEN** it lists what it will remove, removes the executable and the `go-dist` configuration directory including managed Go distributions, and reminds the user to remove the managed `bin` directory from `PATH`

#### Scenario: Purge refuses when the directory cannot be determined safely
- **WHEN** the purge option is used and the home directory is unset, or the configuration base is set but is not an absolute path
- **THEN** the uninstaller exits with an error and removes nothing, not even the executable

#### Scenario: Purge refuses a link or a non-directory
- **WHEN** the purge option is used and the `go-dist` configuration path exists but is a symbolic link or is not a directory
- **THEN** the uninstaller exits with an error and removes nothing, not even the executable

#### Scenario: Nothing to purge
- **WHEN** the purge option is used and the `go-dist` configuration directory does not exist
- **THEN** the uninstaller says there is nothing to purge, still removes the executable if present, and succeeds

#### Scenario: Purge leaves other Go installations alone
- **WHEN** the purge option is used
- **THEN** no Go installation outside the `go-dist` configuration directory is touched
