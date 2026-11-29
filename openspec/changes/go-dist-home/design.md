# Design

## Context

The store root is computed in one place, `newStoreContext` in `store.go`: `os.UserConfigDir()` joined with `go-dist`. Everything else (`versions/`, `bin/`, `active`, `tmp/`, `lock`, the managed `bin` printed in the `PATH` guidance) derives from that root. Four other places repeat the location: `scripts/uninstall.sh` recomputes it for the opt-in purge (with its Linux `XDG_CONFIG_HOME` and macOS branches), `scripts/smoke.sh` branches on the operating system to find the managed `bin`, the README gives two `PATH` lines, and seven tests set `XDG_CONFIG_HOME` to isolate a run. See [the proposal](proposal.md).

## Goals / Non-Goals

**Goals:** one default location on both systems with no space in it, an override that the CLI and the uninstaller agree on, and a purge that stays safe now that the location can point anywhere.

**Non-Goals:** migrating from the old location (go-dist is unreleased, so there is no installed base), moving the `go-dist` executable under the home directory, and changing the layout inside the go-dist home.

## Decisions

### One resolution rule, in the CLI and in the uninstaller

The go-dist home is resolved the same way in both places:

- If `GODIST_HOME` is set and non-empty, it must be an absolute path, and the home is that path cleaned (no trailing slash). A relative value is an error that names `GODIST_HOME`; nothing is created or changed.
- Otherwise the home is `.go-dist` in the user's home directory (`os.UserHomeDir()` in Go, `$HOME` in the script). An unset or empty home directory, or in the script a relative one, is an error.
- An empty `GODIST_HOME` counts as unset, as for any other environment variable.

The CLI resolves it once, in `newStoreContext`. `version` and `--help` never open the store, so they create nothing, as before; `install` creates the directory on demand through the existing `MkdirAll`. The old location is neither read nor removed.

### The purge guards the directory by what it contains

With a fixed `os.UserConfigDir()/go-dist` the purge could rely on the computed name; with `GODIST_HOME` it deletes whatever the user pointed at, and `GODIST_HOME=$HOME` is an easy mistake. So, before removing anything, the uninstaller lists the top level of the directory and refuses unless every entry is one go-dist creates:

- `versions`, `bin`, `tmp`, `active`, and `lock`;
- `active.tmp-<digits>`, the temporary link an interrupted switch of the default can leave in the root;
- `.DS_Store`, which Finder can add on macOS.

Anything else makes it exit with an error that names up to ten unexpected entries, and nothing is removed, the executable included. The contents of `versions/`, `bin/`, and `tmp/` are not inspected: a toolchain tree has thousands of files and those directories belong to go-dist. The earlier rules stay: the path must be absolute, must not be a symlink, and if it exists must be a directory; a missing directory is "nothing to purge" and is not an error. An empty directory passes, since removing it loses nothing.

The allowed names live in one variable in `uninstall.sh`. A Go test builds a home with a full install, switch, and uninstall flow and requires every top-level entry to be in that variable, read from the script, so adding a new top-level entry to go-dist without updating the guard fails the tests instead of making purge refuse a real home.

### Wording

"Configuration directory" becomes "go-dist home" in the two specs, the README, and the script messages. The CLI's own output is unchanged: it already prints the actual paths.

### Docs and scripts

The README gives one `PATH` line, `export PATH="$HOME/.go-dist/bin:$PATH"`, drops the macOS special case, shows `~/.go-dist/versions` in the sample output, and documents `GODIST_HOME` (absolute only) next to the one-liners and the purge. `scripts/smoke.sh` points `HOME` at its work directory, unsets `GODIST_HOME`, and uses `$HOME/.go-dist/bin`, which removes its operating-system branch. The tests that set `XDG_CONFIG_HOME` set `GODIST_HOME` or `HOME` instead.

## Risks / Trade-offs

- A dot-directory in the home directory instead of the XDG data location. → It matches rustup, nvm, and pyenv, avoids the macOS space, and `GODIST_HOME` lets anyone relocate it.
- The purge allowlist can drift from what go-dist creates. → The drift test above; the failure mode of a stale list is a refused purge, not a deletion.
- `GODIST_HOME` can point at a path the user then shares with something else. → The guard refuses any directory with entries go-dist does not create, so purge cannot delete other data, and ordinary commands only create `versions`, `bin`, `tmp`, `active`, and `lock` inside it.
- Anyone with an install at the old path is orphaned. → Accepted: there is no release yet. A manual `mv` works because every link is relative.
