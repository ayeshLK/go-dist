# Tasks

## 0. Implementation branch

- [x] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Release build and asset set

- [x] 1.1 Have `scripts/build-release.sh` copy `install.sh` and `uninstall.sh` into the release output unchanged, make `scripts/list-release-assets.sh` expect exactly four archives, `SHA256SUMS`, the two scripts, and a `.sig` and `.pem` for each of those seven files (21 assets) and fail on any missing or extra one, and extend `scripts/test-release-assets.sh` to assert the scripts are present and byte-identical to the repository copies, the asset list is exactly the 21 names, and a missing script, signature, or certificate fails. Verify `bash scripts/test-release-assets.sh` and `make check` pass.

## 2. Script behavior

- [x] 2.1 Make `scripts/install.sh` safe to pipe (all logic inside a `main` function called on the last line, no stdin reads, no use of its own path) and make it report its result: a fresh install, a replacement naming the previous version, a same-version reinstall, and a previous executable that cannot report a version. Extend `scripts/test-installer-trust.sh` with: a piped run installs correctly, a script truncated at several points installs and removes nothing, and the four result messages including a stub executable that prints no version, fails, or hangs on stdin, plus the `v` handling (`go-dist 0.1.0` against tag `v0.1.0` gives "already at this version"); do not use `timeout`, so the test also runs on the macOS job. Truncation tests cut at fixed fractions and exactly before the final line. Mutation-check the main-function wrapper and the previous-version read. Verify `bash scripts/test-installer-trust.sh` passes.
- [x] 2.2 Make `scripts/uninstall.sh` safe to pipe in the same way and add the opt-in purge: with `GODIST_PURGE=1` it computes the config directory as the CLI does (`$XDG_CONFIG_HOME/go-dist` or `$HOME/.config/go-dist` on Linux, `$HOME/Library/Application Support/go-dist` on macOS), refuses when `HOME` is unset or empty, when `XDG_CONFIG_HOME` is set non-empty but not absolute, when the computed base is empty, or when the directory is a symlink or not a directory, prints what it will remove, removes the executable and the directory, and reminds the user about `PATH`; without the variable behavior is unchanged. Extend `scripts/test-installer-trust.sh` with: not-installed succeeds, a piped run, a truncated run removes nothing, purge removes the directory and the executable, purge refuses (removing nothing, the executable included) for each of: unset `HOME`, a relative `XDG_CONFIG_HOME`, an empty base, a symlinked `go-dist`, and a `go-dist` that is a file, purge never touches a sibling Go directory, and no purge without the variable. Mutation-check the path guard and the variable check. Verify `bash scripts/test-installer-trust.sh` passes.

## 3. Release workflow

- [x] 3.1 Update `.github/workflows/release.yml`: sign the two scripts with the archives and the manifest, run the signed `dist/install.sh` and `dist/uninstall.sh` (and a piped run) in the native verification jobs in place of the repository copies, and in the post-publish job download the scripts from the tag-pinned `releases/download/<tag>/` location and require them to be byte-identical to the signed build output (unconditional), then, in release mode only, do the same for `releases/latest/download/` with a bounded retry (five tries, fifteen seconds apart) before failing. Review the changes against the helper scripts' behavior and run `actionlint` if available, plus a local simulation of the build, sign-allowlist, and verification steps with a stub signer. Verify `make check` and the release-script tests pass.

## 4. Documentation

- [x] 4.1 Update `README.md` with the three one-liners (install, update, uninstall, plus the purge variable), all using `curl -fsSL` so an HTTP failure is visible instead of handing `bash` an empty script, the prerequisites (`bash`, `curl`, `cosign`) and the `PATH` line, the read-then-run and manual-verification routes as the cautious alternative including how to verify a script's signature, and a note that the one-liners work once the first release is published; update `SECURITY.md` and `CONTRIBUTING.md` where they describe the installer being unsigned or the scripts' location. Verify each documented command against a local release directory run of the scripts.

## 5. Integration verification

- [ ] 5.1 Push the feature branch and open a pull request targeting `master` with a `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
