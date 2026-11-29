# Proposal

## Why

After `go-dist use <version>` or `go-dist install <version>`, `go version` often does not report the selected Go: on a machine with no other Go it fails with `command not found: go`, and on one with another Go it silently runs that one. The switch itself works (the `active` link flips and every terminal sees it); what is missing is that the terminal does not find the managed `bin` directory. go-dist can only print a one-sentence hint ("Add ... to PATH"), because a program cannot change the `PATH` of the shell that started it, and a hint is easy to miss, is not a command, and an `export` typed into one terminal is lost in the next. The hint is also not printed at all when the managed `bin` is on `PATH` but after another `go`. nvm does not have this problem because it is a function loaded into the shell, and its installer adds the line that loads it. go-dist should work the same way: one marked line in the shell profile, written by the installer, after which a new terminal, or an open one that sources the profile, runs the managed `go`, and `go-dist use` takes effect in the terminal where it is run.

## What Changes

- A new command, `go-dist init [shell]`, prints shell code for `bash`, `zsh`, `sh`, or `fish` (default: the shell named by `$SHELL`). The code puts the managed `bin` first on `PATH` exactly once, removing any other occurrence, and defines a `go-dist` shell function that runs the real executable by its absolute path and, after `use`, `install`, or `uninstall`, puts `bin` first again and clears the shell's command cache. The command creates nothing and changes nothing; it only prints.
- Evaluating the code is idempotent, so reloading the profile with `source` in an open terminal works and never adds a second `PATH` entry. Opening a new terminal works too.
- `install.sh` adds one marked block (`# >>> go-dist >>>` ... `# <<< go-dist <<<`) to the user's shell profile that loads `go-dist init`, chosen from `$SHELL` (`~/.zshrc`, `~/.bashrc` or `~/.bash_profile`, or a `conf.d` file for fish). It is idempotent (a reinstall replaces the block), leaves the rest of the profile byte-for-byte unchanged, follows a symlinked profile instead of replacing it, never fails the install, and says what it changed and how to load it now. Opting out is `GODIST_NO_MODIFY_PROFILE=1`; `GODIST_PROFILE=<file>` chooses the file. The block is guarded so that it does nothing, and prints nothing, if the executable has been removed.
- `uninstall.sh` removes that block, and only that block, so no terminal is left printing an error at startup.
- The CLI's `PATH` hint becomes useful: when, after a command that changes the default, the `go` the terminal would run is not the managed one (not on `PATH`, or on `PATH` after another `go`), it prints a command to paste for the user's shell and says which `go` wins; it stays silent when the managed `go` already wins or when shell integration is active (`GODIST_INIT` is set by the init code).
- The documented promise changes: the CLI never edits shell configuration (it only prints), but the installer adds the one marked block unless the user opts out, and the uninstaller removes it.
- Out of scope: per-shell versions like `nvm use` (`go-dist use` stays machine-wide), PowerShell and Windows, editing profiles from the CLI itself, and `.go-version` style per-directory selection (Go's own `toolchain` lines already cover projects).

## Capabilities

### New Capabilities

- `shell-integration`: How go-dist makes the managed `go` the one a terminal runs: the `init` command, the shell code it prints, the guidance printed when the terminal runs another `go`, and the installer and uninstaller handling of the shell profile block.

### Modified Capabilities

None.

## Impact

- A new `init` command and a `PATH` analysis in the CLI (`main.go` and a new file); `scripts/install.sh` and `scripts/uninstall.sh`; new shell-based tests that run real shells (`bash`, `dash`, `zsh` and `fish` where present); `README.md`, `SECURITY.md`; `scripts/smoke.sh`.
- User files: `install.sh` edits one profile file (or writes one fish `conf.d` file) unless opted out, and `uninstall.sh` reverses it. The existing scenarios that say the CLI "prints the PATH guidance" stay valid; the guidance itself improves.
