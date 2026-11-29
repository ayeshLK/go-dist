# go-dist

`go-dist` installs official Go releases in a user-owned directory and selects a machine-wide default without replacing a system Go installation. The first release supports Linux and macOS on amd64 and arm64.

## Install go-dist

Release archives for Linux and macOS on amd64 and arm64 are published on the [releases page](https://github.com/ayeshLK/go-dist/releases). Every archive, the `SHA256SUMS` manifest, and the `install.sh` and `uninstall.sh` scripts are signed with keyless [Cosign](https://docs.sigstore.dev/cosign/) by this repository's release workflow.

### One-line install, update, and uninstall

```sh
curl -fsSL https://github.com/ayeshLK/go-dist/releases/latest/download/install.sh | bash
```

This needs `bash`, `curl`, and [`cosign`](https://docs.sigstore.dev/cosign/system_config/installation/) on your `PATH`. The script resolves the latest stable release, selects your platform, and verifies the manifest signature, the signed version, the archive checksum, and the archive signature before it replaces anything. It installs `go-dist` into `~/.local/bin` (override with `GODIST_INSTALL_DIR`); if that directory is not on your `PATH`, the installer says so and prints the line to add.

The installer also sets up your shell so `go-dist use` works in the terminal you are in, the way `nvm use` does. It adds one marked block to one startup file, chosen from `$SHELL`:

| Shell | File | Why |
|---|---|---|
| zsh | `~/.zshrc` (or `$ZDOTDIR/.zshrc`) | read by every interactive zsh |
| bash on Linux | `~/.bashrc` | read by interactive shells |
| bash on macOS | the first of `~/.bash_profile`, `~/.bash_login`, `~/.profile` that exists, else `~/.bash_profile` | Terminal starts login shells, which skip `~/.bashrc` |
| fish | `~/.config/fish/conf.d/go-dist.fish` | fish reads every file in `conf.d` |

The block runs `go-dist init`, which puts the managed `bin` directory first on `PATH` and, in bash and zsh, makes `go-dist use`, `install`, and `uninstall` take effect in the same terminal. Open a new terminal or run `source ~/.zshrc` (your file) to start using it. Re-running the installer replaces the block in place; it never adds a second one. Set `GODIST_PROFILE` to a file to use that file instead (the block is written for the shell in `$SHELL`, so point it at a file that shell reads), or `GODIST_NO_MODIFY_PROFILE=1` to leave every profile alone (the installer then prints the line to add). The setup applies to interactive shells; an IDE or a non-interactive script that does not read your startup file must put the managed `bin` directory on its own `PATH`.

**Update** by running the same command again. It replaces the executable atomically, never touches your go-dist home or the managed Go distributions in it, and says what it did: `installed go-dist 0.2.0 at ~/.local/bin/go-dist (previously 0.1.0)`, or `(already at this version)` when nothing changed. To pin a release, pass its tag:

```sh
curl -fsSL https://github.com/ayeshLK/go-dist/releases/download/v0.1.0/install.sh | GODIST_VERSION=v0.1.0 bash
```

**Uninstall** with the matching script. It removes the `go-dist` executable and the block it added to your shell profile (a file the installer created is removed when nothing else is in it); your go-dist home and the managed Go distributions in it stay where they are. Set `GODIST_NO_MODIFY_PROFILE=1` to leave profiles alone:

```sh
curl -fsSL https://github.com/ayeshLK/go-dist/releases/latest/download/uninstall.sh | bash
```

To remove the go-dist home too, with every managed Go distribution in it, opt in explicitly. The script lists what it will remove first. It removes only a directory that go-dist itself created and marked (it holds a `.go-dist-home` file), refuses if it cannot determine the directory safely, refuses a symbolic link (remove that by hand), and never touches a Go installation outside the go-dist home. It removes everything inside the home, including any file you added there. This cannot be undone:

```sh
curl -fsSL https://github.com/ayeshLK/go-dist/releases/latest/download/uninstall.sh | GODIST_PURGE=1 bash
```

Afterwards, remove any `PATH` lines you added yourself for `~/.local/bin` or for go-dist's managed `bin` directory; the uninstaller only removes the block it wrote, from every profile the installer can choose, whichever install directory that block names.

The scripts are published as signed assets of each release, so a script change reaches you only through a reviewed, approved release; the one-liners fetch them from the latest stable release, not from a branch. A piped script is still code you run before you can read it, and no signature can be checked on a pipe. The route below lets you read and verify it first. If a download fails, `curl -f` makes the command fail instead of running an empty script. The one-liners work once the first release is published; until then, build from source.

### Read and verify before you run

Every release asset, the two scripts included, is signed by this repository's release workflow. To verify by hand, download what you need together with its `.sig` and `.pem` files, then run:

```sh
VERSION=v0.1.0   # the release you want
identity='^https://github\.com/ayeshLK/go-dist/\.github/workflows/release\.yml@refs/heads/master$'
issuer='https://token.actions.githubusercontent.com'
base="https://github.com/ayeshLK/go-dist/releases/download/$VERSION"

# The installer script: verify it, read it, then run it.
for f in install.sh install.sh.sig install.sh.pem; do curl -fsSLO "$base/$f"; done
cosign verify-blob --signature install.sh.sig --certificate install.sh.pem \
  --certificate-identity-regexp "$identity" --certificate-oidc-issuer "$issuer" install.sh
less install.sh
GODIST_VERSION="$VERSION" bash install.sh

# An archive and the manifest, by hand:
cosign verify-blob --signature SHA256SUMS.sig --certificate SHA256SUMS.pem \
  --certificate-identity-regexp "$identity" --certificate-oidc-issuer "$issuer" SHA256SUMS
grep '^# version=' SHA256SUMS     # must match the release you expect
grep go-dist_0.1.0_linux_amd64.tar.gz SHA256SUMS | sha256sum -c -   # use `shasum -a 256 -c -` on macOS
cosign verify-blob --signature go-dist_0.1.0_linux_amd64.tar.gz.sig --certificate go-dist_0.1.0_linux_amd64.tar.gz.pem \
  --certificate-identity-regexp "$identity" --certificate-oidc-issuer "$issuer" go-dist_0.1.0_linux_amd64.tar.gz
```

To build from source instead, run `go build -o go-dist .`.

## Install and list

Run:

```sh
go-dist install 1.23.4
go-dist list
```

**Installing a version also makes it the machine-wide default.** After `go-dist install 1.23.4` you do not need `go-dist use`; the output names the previous default when there was one, for example `Using Go 1.23.4 as the machine-wide default (was 1.22.1)`. This means installing a version only to try it moves your default too; switch back with `go-dist use <previous version>`. To provision the toolchain a project needs without moving your default, run `go-dist install` with no version inside the project (see [Per-project Go versions](#per-project-go-versions)).

To install the newest stable release without looking up its number, run:

```sh
go-dist install latest
```

It prints `Resolved latest to Go 1.27.4` before downloading, then behaves exactly like installing that version, including becoming the default. `latest` means the newest **stable** release available for your platform; release candidates and betas are never chosen, and you can still name one explicitly, for example `go-dist install 1.28rc1`. The keyword is case-sensitive and works only with `install`; `go-dist use latest` is not supported. If the newest release is already installed, `install latest` warns and changes nothing, so it does not make that version the default; run `go-dist use <version>` to select it.

Installing a version that is already installed prints a warning on stderr and changes nothing, so it is safe to re-run in scripts. A successful exit from a re-run does **not** mean that version is the default; run `go-dist use <version>` to select it.

Everything go-dist keeps (the managed distributions, the active state, the managed command links, scratch files, and a lock) lives in one directory, the **go-dist home**: `~/.go-dist` on both Linux and macOS. Set `GODIST_HOME` to an absolute path to put it somewhere else, for example on a larger disk; a relative path is refused, and so is a home directory that is unset or not absolute. go-dist marks a home it creates with a `.go-dist-home` file, and it will not use an existing directory that is not empty and has no marker, so pointing `GODIST_HOME` at a folder you keep other things in is refused rather than adopted. The marker also is what lets the uninstaller's opt-in purge refuse anything go-dist did not create: purge removes everything inside a marked home, including files you put there yourself, so do not keep other things in it. To relocate a home, move the directory and point `GODIST_HOME` at its new place; `go-dist init` follows it (every link inside is relative, so they keep working). Existing Go installations are left untouched. Installation downloads the official release archive and checks its SHA-256 against the official release metadata. The archive is then unpacked defensively: every entry must be inside the archive's `go/` directory, nothing is ever written through a symbolic link, symbolic links must resolve to somewhere inside that directory, and file modes are normalized (no setuid, setgid, or sticky bits, and no group or other write). An archive that breaks any of these is rejected as a whole and nothing is installed.

## List installed and available versions

```sh
go-dist list
```

```text
Installed
  go1.26.2
* go1.25.0

Available (stable, not installed, for darwin/arm64)
  go1.27  1.27.4 (latest)  1.27.3  1.27.2  1.27.1  1.27.0
  go1.26  1.26.11  1.26.10  1.26.9  1.26.8  1.26.7  1.26.6  1.26.5  1.26.4
          1.26.3  1.26.1  1.26.0
  go1.25  1.25.14  1.25.13  1.25.12  1.25.11  1.25.10  1.25.9  1.25.8  1.25.7
          1.25.6  1.25.5  1.25.4  1.25.3  1.25.2  1.25.1
  ...
  go1.20  1.20.14  1.20.13  1.20.12  1.20.11  1.20.10  1.20.9  1.20.8  1.20.7
          1.20.6  1.20.5  1.20.4  1.20.3  1.20.2  1.20.1  1.20
```

The **Installed** section lists what `go-dist` manages, newest first, with the machine-wide default marked `*`. The **Available** section lists the stable releases you can install on this machine, one row per minor version with every release newest first, wrapped at 80 columns. Versions you already have are not repeated there, release candidates and betas are not listed, and only releases with a download for your operating system and architecture appear. Older releases that have no patch number, such as `1.20`, are shown as written, last in their row. The newest stable release is marked `(latest)`, which is the version `go-dist install latest` installs.

The Available section comes from go.dev, so a plain `go-dist list` uses the network. If go.dev cannot be reached, `list` still prints the Installed section, puts a warning on stderr, and exits successfully. To skip the network on purpose, for example offline or in a script, run:

```sh
go-dist list --offline
```

It prints only the Installed section, with no `(latest)` marker because that comes from go.dev.

## Select a default

A freshly installed version is already the default. To switch between versions that are already installed, run:

```sh
go-dist use 1.23.4
go-dist list
```

Installing or selecting a version sets up three kinds of links under the go-dist home, all relative to the directory that holds them:

```text
active        -> versions/1.23.4              the default; a switch replaces only this link
bin/go        -> ../active/bin/go             follows the default; written once, never changes on a switch
bin/go1.23.4  -> ../versions/1.23.4/bin/go    one per version; deliberately does not follow the default
```

Switching the default is therefore a single atomic step: `active` is replaced with one rename, so the default is always either the old version or the new one, never a mix, and a failed switch leaves the old default in place. The versioned command stays tied to its own version so a project's `toolchain` line always finds exactly that version. Because every link is relative, you can move the whole go-dist home and `go` keeps working. `list`, `version`, and installing a project's toolchain do not touch `bin/go`. If `go` is not found after `go-dist use`, your shell is not set up yet. `go-dist` tells you what is missing and prints the exact commands. To set up a shell by hand, add one line to its startup file (`~/.zshrc`, `~/.bashrc`, or `~/.bash_profile`):

```sh
eval "$(go-dist init)"
```

For fish, put `go-dist init fish | source` in `~/.config/fish/conf.d/go-dist.fish`. `go-dist init` only prints shell code; it changes nothing itself. It follows `GODIST_HOME`, so a relocated go-dist home needs no further edit.

Outside a project that asks for something else, the `go` command found through the manager's `bin` directory uses the selected machine-wide default. Go continues to apply its own project selection rules, described next.

## Per-project Go versions

Since Go 1.21, Go chooses a project's toolchain itself from the `go` and `toolchain` lines in `go.mod` or `go.work`. `go-dist` does not replace that; it supplies the toolchains. Three separate jobs are involved:

| Job | Who does it | How |
|---|---|---|
| **Declare** the version a project needs | You, with Go | `go get go@1.22.1 toolchain@go1.26.2` edits `go.mod`. `go get toolchain@none` removes the toolchain line, and `go get go@1.22` means the latest 1.22.x. In a workspace use `go work`. |
| **Resolve** which toolchain runs | Go, at startup | It compares the project's lines with the Go that started and runs a newer toolchain it finds as a `go<version>` command on `PATH`. |
| **Provision** the toolchain | `go-dist` | `go-dist install` with no version, run inside the project. |

### Install what a project needs

```sh
cd my-project
go-dist install
```

```text
This project requires Go 1.26.2 (toolchain line go1.26.2 in /path/my-project/go.mod), compared with Go 1.25.0 (go-dist default)
Installed Go 1.26.2 in ~/.go-dist/versions
The machine-wide default is unchanged (Go 1.25.0); Go selects Go 1.26.2 for this project automatically
```

`go-dist` reads the project the way Go does and installs the toolchain Go would switch to, creating only its `go1.26.2` command. It never changes your machine-wide default. Go then finds that command on `PATH` instead of downloading a toolchain into its module cache, where `go-dist` cannot see it. The managed `bin` directory must be on `PATH` for this to work, and `go-dist` prints a reminder when it is not.

Running it again is safe. An installed toolchain is not downloaded again, and a missing `go<version>` command is recreated. If your default already satisfies the project, it says `Nothing to install` and exits successfully. Run `go-dist install <version>` to install a specific version and make it the default instead.

### How Go decides

- The `go` line is the minimum Go version. The `toolchain` line is a suggested toolchain, and it is also a **minimum**, not a pin: if the Go that starts is newer than both lines, it runs, and Go never downgrades.
- Go runs the newer of the `toolchain` line and `go<version>` for the `go` line, but only when that is newer than the Go it started with. `go 1.28` means `go1.28.0`; a `go 1.30.1` line beats an older `toolchain` line.
- `toolchain default` stops Go from switching toolchains for the project. If the `go` line is newer than your Go, builds fail, and `go-dist install` reports that installing a toolchain cannot help.
- A `go.work` file replaces `go.mod` entirely, so a module's own newer `go` line is not consulted inside a workspace. `GOWORK=off` ignores the workspace.
- To run **exactly** one toolchain whatever the project says, set `GOTOOLCHAIN=go1.26.2` in your environment. That is a Go setting, which `go-dist` does not manage.

### What `GOTOOLCHAIN` changes

| `GOTOOLCHAIN` | Effect |
|---|---|
| unset, `auto`, `path`, `local+auto`, `local+path` | Go switches toolchains as described. With `auto` it downloads one into its module cache if it cannot find a `go<version>` command. With `path` it stops with `go: cannot find "go1.x.y" in PATH`. |
| `<name>+auto`, `<name>+path`, such as `go1.22.0+path` | Go starts from that toolchain instead of your default, then switches as needed. `go-dist install` compares the project with `<name>`. |
| `local` | Go never switches, and ignores the project's `toolchain` line. |
| a bare name such as `go1.29.1` | Go always uses exactly that toolchain. |

`go-dist install` still installs the toolchain for `local` or a bare name, but warns that Go will not select it. It reads only the `GOTOOLCHAIN` environment variable, not a value saved with `go env -w`.

## Remove a version

```sh
go-dist uninstall 1.25.0
```

```text
Removed Go 1.25.0
```

This removes the version and its `go1.25.0` command. It takes exactly one version and does not ask for confirmation, because you name the version and it can be installed again. Removing a version that is not installed prints a warning on stderr and succeeds, so it is safe in cleanup scripts.

**If the version is the machine-wide default**, `go-dist` keeps `go` working. The newest **stable** version that is still installed becomes the default, selected exactly as `go-dist use` would, and the output says which:

```text
Removed Go 1.27.4
Using Go 1.26.2 as the machine-wide default (was 1.27.4)
```

A prerelease becomes the default only when no stable version remains. If you remove your last version, no default is left and your machine is back to how it was before `go-dist` installed any Go; a `go` on your `PATH`, if you have one, is used again:

```text
Removed Go 1.26.2
No managed Go distributions remain; no default is set
```

A few details:

- The new default is switched on **before** the old version is deleted, so `go` is never left pointing at nothing, and if the switch fails nothing is removed.
- The files are renamed into `tmp/removed-*` in the go-dist home before they are deleted, so an interrupted removal never leaves a half-deleted toolchain that looks installed. If deleting fails, the error names the leftover directory; it is safe to delete by hand, and a later `go-dist` command removes it automatically anyway.
- A directory under `versions/` that has no toolchain in it is an incomplete installation; `uninstall` removes it and says so.
- If a project's `go.mod` still needs the version you removed, Go downloads it into its own module cache, or fails under `GOTOOLCHAIN=path`, until you run `go-dist install` in the project.

## Interrupting and running commands together

Pressing Ctrl-C (or sending `SIGTERM`) during `go-dist install` stops the download or extraction, removes everything it had written, and prints:

```text
go-dist: interrupted
```

The exit status is 130 for Ctrl-C and 143 for `SIGTERM`. A second signal exits at once without waiting for cleanup. If the signal arrives after a change has started being applied (the new version is already moved into place or the default is already switching), `go-dist` finishes that short step so nothing is left half-done, says what it did, and then exits with the signal's status. An interrupted `go-dist uninstall` stops deleting files at once; the version is already uninstalled, and the rest of its files are removed by the next `go-dist` command.

All scratch files (downloads, extractions, files being deleted) live under `tmp/` in the go-dist home, never under `versions/`. Whenever you run `go-dist install` or `go-dist uninstall`, it first removes scratch left by a command that was killed, such as after `kill -9` or a power cut: an entry is removed only when the process that made it no longer exists, and leftovers from older builds are removed when more than a day old. The same goes for a temporary link (`active.tmp-<pid>`, `go.tmp-<pid>`, `go<version>.tmp-<pid>`) left when a switch of the default was killed halfway: only such symlinks whose process is gone are removed, and nothing else in `bin/` is touched. An error that names a leftover directory is safe to delete by hand, but you never have to.

Commands that change the installed state (`install`, `use`, `uninstall`) take turns by locking the file `lock` in the go-dist home, for only the short step that changes things; downloads run in parallel. If another `go-dist` command holds it for more than two seconds, you see `waiting for another go-dist command…`; after 60 seconds the command gives up with an error naming the lock file. Ctrl-C stops the wait. A killed command never leaves the lock held. `go-dist list` and `go-dist version` never wait. If two `go-dist install` commands race to install the same version, both succeed: one installs it and the other reports it as already installed.

## Version

```sh
go-dist version
```

Prints the version of `go-dist` itself, for example `go-dist 0.1.0`. Builds that are not releases print `go-dist 0.0.0-dev`. Use `go-dist list` to see which managed Go version is the default.

## License

Apache License 2.0. See [LICENSE](LICENSE).
