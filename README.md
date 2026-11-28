# go-dist

`go-dist` installs official Go releases in a user-owned directory and selects a machine-wide default without replacing a system Go installation. The first release supports Linux and macOS on amd64 and arm64.

## Install go-dist

Release archives for Linux and macOS on amd64 and arm64 are published on the [releases page](https://github.com/ayeshLK/go-dist/releases). Every archive and the `SHA256SUMS` manifest is signed with keyless [Cosign](https://docs.sigstore.dev/cosign/) by this repository's release workflow.

The installer verifies the signatures and checksum before it replaces anything, so it needs `cosign` on your `PATH`. The installer is not itself signed, so fetch it from a release tag, read it, and run it:

```sh
VERSION=v0.1.0   # the release you want
curl -fsSLO "https://raw.githubusercontent.com/ayeshLK/go-dist/$VERSION/scripts/install.sh"
GODIST_VERSION="$VERSION" bash install.sh
```

It installs `go-dist` into `~/.local/bin` (override with `GODIST_INSTALL_DIR`). Run it again with a newer `GODIST_VERSION` to upgrade; without `GODIST_VERSION` it installs the latest stable release. Managed Go distributions and configuration are never touched. Remove the executable only, keeping managed distributions, with `scripts/uninstall.sh`.

To verify a downloaded release by hand, download the archive for your platform, `SHA256SUMS`, and the `.sig` and `.pem` files for both, then run:

```sh
identity='^https://github\.com/ayeshLK/go-dist/\.github/workflows/release\.yml@refs/heads/master$'
issuer='https://token.actions.githubusercontent.com'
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

Distributions, active state, and managed command links live under the user config directory: usually `~/.config/go-dist` on Linux and `~/Library/Application Support/go-dist` on macOS. Existing Go installations are left untouched. Installation downloads the official release archive and checks its SHA-256 against the official release metadata.

## Select a default

A freshly installed version is already the default. To switch between versions that are already installed, run:

```sh
go-dist use 1.23.4
go-dist list
```

Installing or selecting a version creates a stable `bin/go` link and a `bin/go1.23.4` versioned command. Add the manager's `bin` directory to your shell `PATH` when prompted. For example, using the printed path:

```sh
export PATH="$HOME/.config/go-dist/bin:$PATH"
```

Use that line in your shell startup file if you want it in future sessions. `go-dist` does not edit shell or system configuration. On macOS, use the printed `~/Library/Application Support/go-dist/bin` location instead.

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
Installed Go 1.26.2 in ~/.config/go-dist/versions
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

## Version

```sh
go-dist version
```

Prints the version of `go-dist` itself, for example `go-dist 0.1.0`. Builds that are not releases print `go-dist 0.0.0-dev`. Use `go-dist list` to see which managed Go version is the default.

## License

Apache License 2.0. See [LICENSE](LICENSE).
