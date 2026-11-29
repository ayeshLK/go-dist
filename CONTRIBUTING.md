# Contributing

## Toolchain

Use a recent stable Go release (CI uses 1.26.11). The module declares Go 1.23 as the minimum supported version, which CI also verifies.

## Local checks

```sh
make check
```

`make check` does not modify source files. It fails and lists any tracked Go file that needs `gofmt`, then runs `go mod verify`, `go vet`, `go test`, and builds the CLI to `bin/go-dist` (ignored by git). Run `gofmt -w` yourself to fix formatting.

## Smoke test

`scripts/smoke.sh` builds the CLI and installs two official Go releases (1.25.0 and 1.26.2) using an isolated home directory, then checks the default and the `toolchain`-directive selection. It requires network access to go.dev and works on Linux and macOS:

```sh
scripts/smoke.sh
```

Set `SMOKE_LATEST=1` to also install the newest stable Go (an extra download of roughly 70 MB, not pinned to a version); CI enables it on one platform. Set `SMOKE_CONCURRENT=1` to also run two installs of one version at once and interrupt an install with SIGTERM (two more downloads; CI enables it on the same platform). Set `GODIST_BIN` to an absolute path to test a prebuilt binary instead of building one (release verification does this). Set `EXPECT_ARCH` (`amd64` or `arm64`) to assert the machine architecture. CI runs it natively on Linux and macOS for both architectures.
