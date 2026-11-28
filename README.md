# go-dist

`go-dist` installs official Go releases in a user-owned directory and selects a machine-wide default without replacing a system Go installation. The first release supports Linux and macOS on amd64 and arm64.

## Install and list

Build the command with `go build -o go-dist .`. Then run:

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
