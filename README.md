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

Distributions, active state, and managed command links live under the user config directory: usually `~/.config/go-dist` on Linux and `~/Library/Application Support/go-dist` on macOS. Existing Go installations are left untouched. Installation downloads the official release archive and checks its SHA-256 against the official release metadata.

## Select a default

```sh
go-dist use 1.23.4
go-dist list
```

The manager creates a stable `bin/go` link and a `bin/go1.23.4` versioned command. Add the manager's `bin` directory to your shell `PATH` when prompted. For example, using the printed path:

```sh
export PATH="$HOME/.config/go-dist/bin:$PATH"
```

Use that line in your shell startup file if you want it in future sessions. `go-dist` does not edit shell or system configuration. On macOS, use the printed `~/Library/Application Support/go-dist/bin` location instead.

Go continues to apply its own project selection rules. A `toolchain` directive in `go.mod` or `go.work` can select a versioned command available on `PATH`; `GOTOOLCHAIN` retains its normal Go-defined behavior. Outside a project selection, the `go` command found through the manager's `bin` directory uses the selected machine-wide default.

## Version

```sh
go-dist version
```

Prints the version of `go-dist` itself, for example `go-dist 0.1.0`. Builds that are not releases print `go-dist 0.0.0-dev`. Use `go-dist list` to see which managed Go version is the default.

## License

Apache License 2.0. See [LICENSE](LICENSE).
