# Design

## Context

The store root is computed in one place, `newStoreContext` in `store.go`: `os.UserConfigDir()` joined with `go-dist`. Everything else (`versions/`, `bin/`, `active`, `tmp/`, `lock`, the managed `bin` printed in the `PATH` guidance) derives from that root. Four other places repeat the location: `scripts/uninstall.sh` recomputes it for the opt-in purge (with its Linux `XDG_CONFIG_HOME` and macOS branches), `scripts/smoke.sh` branches on the operating system to find the managed `bin`, the README gives two `PATH` lines, and seven tests set `XDG_CONFIG_HOME` to isolate a run. See [the proposal](proposal.md).

## Goals / Non-Goals

**Goals:** one default location on both systems with no space in it, an override that the CLI and the uninstaller agree on, and a purge that can never delete a directory go-dist did not create.

**Non-Goals:** migrating from the old location (go-dist is unreleased, so there is no installed base), moving the `go-dist` executable under the home directory, and changing the layout inside the go-dist home.

## Decisions

### One resolution rule, in the CLI and in the uninstaller

The go-dist home is resolved the same way in both places:

- If `GODIST_HOME` is set and non-empty, it must be an absolute path, and the home is that path cleaned (no trailing slash; the script strips trailing slashes the same way). A relative value is an error that names `GODIST_HOME`; nothing is created or changed.
- Otherwise the home is `.go-dist` in the user's home directory (`os.UserHomeDir()` in Go, `$HOME` in the script). An unset, empty, or relative home directory is an error: `os.UserHomeDir()` returns a relative `HOME` as it is, and `filepath.Abs` would then silently anchor it at the working directory, so the CLI checks `filepath.IsAbs` itself and gives the same refusal as for `GODIST_HOME`.
- An empty `GODIST_HOME` counts as unset, as for any other environment variable.

The CLI resolves it once, in `newStoreContext`. `version` and `--help` never open the store, so they create nothing, as before; `install` creates the directory on demand through the existing `MkdirAll`. The old location is neither read nor removed.

### A marker file identifies a go-dist home

With a fixed `os.UserConfigDir()/go-dist` the purge could rely on the computed name; with `GODIST_HOME` it would delete whatever the user pointed at. Checking top-level names is not enough: a directory such as `$HOME/mytools` holding only a `bin/` of the user's own scripts looks like a go-dist home, and `bin/` and `versions/` hold thousands of entries that cannot sensibly be audited. So go-dist identifies its own home positively:

- Resolving the home follows one procedure, so that parallel first runs and a crash in the middle cannot leave a state that later runs refuse:
  1. If the directory holds the marker, use it.
  2. Otherwise, if the directory does not exist, create it (just the directory). If it exists and is empty, or holds only leftover temporary marker files (see below), leave it. Either way, publish the marker and treat "already exists" as success.
  3. Otherwise (the directory is non-empty and had no marker when it was read), look for the marker once more before refusing: another run may have marked the directory between step 1 and the listing. If it is there, use the directory; if it is not, exit with an error that says the directory is not empty and is not a go-dist home, creating nothing in it.
- **The marker is the first thing written.** Only after the marker exists does anything create `versions/`, `bin/`, `tmp/`, `active`, or `lock`; today `newStoreAt` creates `versions/` and `bin/` immediately, so the marker step runs before it. This ordering is what makes the procedure race-free: any run that sees a non-empty directory sees it because some run already wrote the marker, so the re-check in step 3 finds it, and two fresh runs started together both succeed with exactly one marker. A crash after the directory is created but before the marker leaves an empty directory, which the next run adopts; a crash after the marker leaves a valid marked home.
- The marker is the single line `go-dist home`, and it is published atomically: the complete content is written to a temporary file in the same directory (`.go-dist-home.tmp-*`), which is then hard-linked to the marker's name. The link fails if the marker exists, so an existing marker is never rewritten, and no reader ever sees a marker that is empty or partly written. Creating the marker and then writing it would leave such a window, in which a parallel run could read an empty marker and refuse the home, and a crash would leave a home no run could repair. A crash between writing the temporary file and linking it leaves only that file, and a directory holding only such files counts as empty. On a filesystem without hard links the marker falls back to an exclusive create.
- This check lives where the home is resolved (`newStoreContext`), so tests that build stores in temporary directories are unaffected.
- The purge removes a directory only if it holds the marker as a regular file (not a link) whose first line is exactly `go-dist home`. The script tests `[[ -f marker && ! -L marker ]]` before it reads anything, so a marker that is a FIFO, a device, or a link to one is refused without blocking, and it reads only the first line. Otherwise it exits with an error that says the directory is not a go-dist home and that the user can remove it by hand, and nothing is removed, the executable included.

Because the marker identifies the directory, no list of go-dist's top-level entries has to be kept in step with what go-dist creates. Everything else the purge checks stays: the path must be absolute, must not be a symlink (the error tells the user to remove it by hand), and if it exists must be a directory; a missing directory is "nothing to purge", not an error. Files the user later adds inside a go-dist home go with it, because the user asked to remove the home; the README says so next to `GODIST_HOME`, since someone who points it at an empty directory and keeps using that directory for other things would lose those files in a purge.

### Wording

"Configuration directory" becomes "go-dist home" in the two specs, the README, and the script messages. The CLI's own output is unchanged: it already prints the actual paths.

### Docs and scripts

The README gives one `PATH` line, `export PATH="$HOME/.go-dist/bin:$PATH"`, drops the macOS special case, shows `~/.go-dist/versions` in the sample output, and documents `GODIST_HOME` (absolute only) next to the one-liners and the purge. It also says that purge refuses a symlinked home, which is common in dotfile setups, and that the user then removes it by hand, and that relocating the home means moving the directory (its links are relative), pointing `GODIST_HOME` at the new place, and updating the `PATH` entry for its `bin` directory. `scripts/smoke.sh` points `HOME` at its work directory, unsets `GODIST_HOME`, and uses `$HOME/.go-dist/bin`, which removes its operating-system branch. The tests that set `XDG_CONFIG_HOME` set `GODIST_HOME` or `HOME` instead.

## Risks / Trade-offs

- A dot-directory in the home directory instead of the XDG data location. → It matches rustup, nvm, and pyenv, avoids the macOS space, and `GODIST_HOME` lets anyone relocate it.
- A user who deletes the marker makes their own home look foreign. → Purge refuses and says so; removing the directory by hand is the documented fallback.
- `GODIST_HOME` can be pointed at a directory the user keeps other things in. → go-dist refuses to use a non-empty directory it did not mark, and purge refuses a directory without the marker, so neither a normal command nor a purge can adopt or delete a directory go-dist did not create.
- Anyone with an install at the old path is orphaned. → Accepted: there is no release yet. A manual `mv` works because every link is relative.
