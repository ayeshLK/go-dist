# Proposal

## Why

go-dist keeps its state (managed Go versions, the active link, the managed `bin` directory, scratch, and the lock) under Go's `os.UserConfigDir()`: `~/.config/go-dist` on Linux and `~/Library/Application Support/go-dist` on macOS. On macOS that path contains a space, so the managed `bin` directory that users must put on `PATH` needs quoting in shell configuration and trips some tools. The README has to give two different `PATH` lines, and `uninstall.sh` and the tests each carry the `XDG_CONFIG_HOME` and macOS logic. Toolchains are data, not configuration, and the tools go-dist resembles (rustup, nvm, pyenv) use a single dot-directory in the home directory. Nothing has been released yet, so the location can change now without a migration.

## What Changes

- The default location of go-dist's state becomes `~/.go-dist` on both Linux and macOS, with the same entries inside as today (`versions/`, `bin/`, `active`, `tmp/`, `lock`).
- `GODIST_HOME` overrides the location. It must be an absolute path; a set but relative value is refused, an empty value counts as unset, and an unset, empty, or relative `HOME` without an override is an error. A trailing slash is ignored. The CLI and `uninstall.sh` read the same variable and apply the same rules.
- go-dist writes a small marker file when it creates its home, and never uses an existing non-empty directory that has no marker as its home. Because the location can now point anywhere, the purge in `uninstall.sh` removes a directory only if it carries the marker, in addition to the same location rules and refusals as the CLI. This replaces the `XDG_CONFIG_HOME` and macOS rules and the old base-name reasoning, and means a directory that go-dist never created (for example `GODIST_HOME=$HOME/mytools` holding only a `bin/` of the user's scripts) is never purged.
- "Configuration directory" wording becomes "go-dist home" in the specs, the README, and the script messages.
- The README gives one `PATH` line (`export PATH="$HOME/.go-dist/bin:$PATH"`), drops the macOS special case, and documents `GODIST_HOME`.
- No migration: go-dist is unreleased, so there is no installed base at the old path. Anyone with a local install can move the directory by hand; its links are relative and survive the move.
- Out of scope: installing the `go-dist` executable itself under the home directory, and any change to the layout inside it.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `distribution-management`: Adds a requirement for where state lives and how a home is marked and adopted, and renames the configuration-directory wording in two existing scenarios.
- `cli-release-distribution`: The uninstallation requirement's purge uses the go-dist home, its refusals, and the new requirement that the directory carry go-dist's marker.

## Impact

- `store.go` (the root computation), `scripts/uninstall.sh`, `scripts/smoke.sh`, the tests that set `XDG_CONFIG_HOME` (`install_test.go`, `list_test.go`, `version_test.go`, `uninstall_test.go`) and `scripts/test-installer-trust.sh`, plus `README.md`.
- On disk: new installs go to `~/.go-dist` with one added top-level file, the marker; nothing is read from or removed at the old location.
