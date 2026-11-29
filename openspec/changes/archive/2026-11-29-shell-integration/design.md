# Design

## Context

`go-dist use` switches the default by replacing the `active` link, so the switch is visible to every terminal at once. What it cannot do is make a terminal *find* `go`: that depends on `PATH`, and a program cannot change the `PATH` of the shell that started it. Today go-dist prints a one-sentence hint when the managed `bin` is not on `PATH` (`pathGuidance`, called after `use`, `install`, and project installs); nothing is printed when it is on `PATH` but after another `go`. nvm solves this by being a shell function that the user's profile loads, so `nvm use` runs inside the shell and edits its `PATH`; nvm's installer adds the line that loads it. See [the proposal](proposal.md).

go-dist's `bin` path is fixed (`<go-dist home>/bin`) and the version switch happens behind it through links. So, unlike nvm, `PATH` has to be right once per shell, not on every switch, and the shell code can stay small.

## Goals / Non-Goals

**Goals:** after install, a new terminal, or an open one that sources the profile, runs the managed `go` with no manual `PATH` editing; `go-dist use` works in the terminal where it is run; reloading the profile never duplicates anything; installing and uninstalling are clean and reversible.

**Non-Goals:** per-shell versions (`go-dist use` stays machine-wide), PowerShell and Windows, editing profiles from the CLI itself, per-directory version files, and making IDEs or other non-terminal programs see the managed `go` (they do not read interactive shell profiles).

## Decisions

### `go-dist init` prints shell code and does nothing else

`go-dist init [shell]` writes code to stdout and creates and changes nothing, not even the go-dist home. The shell is the argument, else the base name of `$SHELL`; supported shells are `bash`, `zsh`, `sh` (POSIX shells such as dash and ksh), and `fish`, and anything else is an error that lists them. The code embeds two absolute values computed when it runs, each shell-quoted (single quotes in POSIX shells, with `'\''` for a quote; fish escapes): the managed `bin` directory, from the same resolution the CLI uses (`GODIST_HOME`, else `~/.go-dist`), and the path of the running `go-dist` executable. If the go-dist home cannot be resolved it exits with an error and prints no code. Because the profile evaluates the output at every shell start, a changed `GODIST_HOME` or a moved executable is picked up by the next terminal. Running the executable costs about 5 ms per shell start (measured: 4.4 ms for `go-dist version` against 2.6 ms for `true`), which is why the profile calls `init` instead of embedding a snapshot that would go stale when go-dist is upgraded.

### What the code does

For `bash`, `zsh`, and `sh` the code is one POSIX snippet, with no arrays, no splitting, and no bash-only features, that must also work in macOS's bash 3.2:

- It rebuilds `PATH` **without splitting it**, because shells disagree on word splitting: with `IFS=:` and an unquoted expansion bash and dash give three entries for `a:b:c` and zsh gives one, so a split-and-loop rebuild silently fails in the shell most macOS users run, and zsh would need its own `path` array branch. Instead the code works on the string `":$PATH:"`, deleting every `":<managed bin>:"` with `case` patterns and parameter expansion (the managed path is quoted inside the pattern, so glob characters are literal), strips the added delimiters, and sets `PATH` to the managed `bin` followed by what is left. This was checked in bash 3.2, dash, and zsh: duplicates collapse to one entry, the managed `bin` ends up first exactly once however many times the code runs, and entries containing spaces or glob characters survive. Empty entries (a leading, trailing, or doubled `:`, which mean "the current directory") are **preserved**: dropping them would change `PATH` semantics the user did not ask to change. It then exports `PATH`, clears the shell's command cache (`hash -r`), and exports `GODIST_INIT=1`.
- For `bash` and `zsh` it also defines a `go-dist` function that runs the executable by its absolute path with the same arguments, and then, after `use`, `install`, and `uninstall`, runs the `PATH` step again and returns the executable's exit status. This is what keeps `go-dist use` effective in the same terminal even if something prepended another directory since the profile ran.
- For `sh` it defines no function: dash and POSIX mode reject a hyphen in a function name. `PATH` is already first from the initial step, and `bin` is a fixed directory behind which `use` switches the link, so no later step is needed.

For `fish` the code uses fish syntax for the same steps (a `PATH` list with the managed `bin` first and no duplicate, and `function go-dist`), setting `GODIST_INIT` with `set -gx`.

Evaluating the code again, which is what `source ~/.zshrc` does, repeats only idempotent steps: `PATH` is rebuilt without duplicates and the function is redefined.

### A guarded, marked block in the profile

`install.sh` adds this block, and only this, to the profile:

```
# >>> go-dist >>>
# Managed by go-dist: the installer and uninstaller rewrite this block.
if [ -x '/abs/path/go-dist' ]; then eval "$('/abs/path/go-dist' init zsh)"; fi
# <<< go-dist <<<
```

The `if` form (not `[ -x ... ] && eval`) leaves a zero exit status when the executable is gone, so a profile sourced under `set -e` is unaffected, and the guard means a removed or moved executable prints nothing at shell start. The shell name is written into the block, so the right code is chosen even in a nested shell whose `$SHELL` differs.

Which file, by `$SHELL`. The rule is that go-dist must never create a file that makes the shell stop reading one it read before:

- zsh gets `${ZDOTDIR:-$HOME}/.zshrc`. zsh reads each of its startup files, so creating `.zshrc` shadows nothing.
- bash on macOS (where Terminal starts login shells) gets the **first existing** of `~/.bash_profile`, `~/.bash_login`, and `~/.profile`, which is the file a bash login shell actually reads (it reads the first and ignores the others), and only if none exists is `~/.bash_profile` created. Creating `~/.bash_profile` while only `~/.profile` exists would make bash stop reading `~/.profile` and silently drop the user's `PATH` and exports; this was reproduced.
- bash elsewhere gets `~/.bashrc`, which interactive terminals read; login shells reach it through `~/.profile` as the common defaults arrange. Creating it shadows nothing.
- fish gets `~/.config/fish/conf.d/go-dist.fish` (under `$XDG_CONFIG_HOME` when it is absolute). It carries the same marked block as every other shell, so install, replace, and removal are one code path; it is deleted by the same created-file rule, not by a separate marker rule.
- anything else (`sh`, `dash`, an unknown or unset shell) gets no edit and a printed line.

A missing directory is created, and so is a missing file under the rules above. When the installer creates the profile file itself, the block carries one extra comment line, `# go-dist created this file; the uninstaller removes it if nothing else is in it.`, which is kept when a later run replaces the block. That is how the uninstaller can tell a file it created from one that merely held nothing. `GODIST_PROFILE=<file>` overrides the choice, and `GODIST_NO_MODIFY_PROFILE=1` disables editing (the installer prints the line instead), like nvm's `PROFILE=/dev/null`.

The edit is made so that nothing else can be harmed. A profile that is a symbolic link, as dotfile managers make it, is edited through the link: the target is resolved first, the new content is written to a temporary file in the target's directory (starting from a copy of the target so its permissions are kept), and that file is renamed over the target. The block is found by its two marker lines; an existing block is replaced in place (so a reinstall leaves exactly one block with the current path and the file is byte-identical when nothing changed), and a new block is appended after a blank line. A start marker without an end marker is treated as damage and never rewritten. Any failure to read or write prints a warning and the line to add, and the installation still succeeds.

All of this runs inside `main`, after the executable has been installed, so a script cut short never reaches it.

### The installer still reports the install directory

The block puts the managed `bin` on `PATH` and defines a `go-dist` function that calls the executable by absolute path, so an interactive terminal can run `go-dist` even when its directory (`~/.local/bin` by default, absent from zsh's default `PATH` on macOS) is not on `PATH`. Scripts and non-interactive shells do not run the function, so the installer's existing message that the install directory is not on `PATH` stays whenever that is true, with or without a profile edit, reworded to say what it is for. The block does not modify `PATH` for the install directory.

### The uninstaller removes exactly that

`uninstall.sh` looks in the profile files the installer can choose (zsh, the three bash files, the fish file, and `GODIST_PROFILE` if set), removes the block from each that has a well-formed one, and leaves everything else. If the block carried the "created this file" line and nothing but whitespace is left after the block is removed, the file is deleted, because an empty `~/.bash_profile` would go on shadowing `~/.profile` exactly as before and a new terminal would not be free of go-dist's effects. A file that existed before the install is never deleted, even if it was empty, so the install-then-uninstall round trip returns the profile to exactly its earlier state, including "no file at all". The fish file follows the same rule: it is deleted only when the installer created it and nothing but whitespace remains, so a fish file the user wrote is never deleted. A damaged block is reported by file name and left alone, and the executable is removed regardless. `GODIST_NO_MODIFY_PROFILE=1` makes it leave profiles untouched too. This runs on every uninstall, not only a purge, because otherwise a removed executable would leave a block behind.

### Guidance in the CLI becomes a diagnosis

After `use`, `install` (when it changes the default), and an `uninstall` fallback, and for project installs, the CLI inspects the `PATH` it was given, in order, for the first executable named `go`, and compares that directory with the managed `bin`:

- the managed `bin` holds the first `go`: print nothing;
- another directory holds the first `go`: say which one, and that `go version` will not report the selected version;
- the managed `bin` is not on `PATH`: say that `go` is not found through go-dist.

In the last two cases it prints a command for the user's shell, built from `$SHELL`, that appends the same block's line to the profile file the installer would have chosen, with the absolute path of the executable, plus the line to load it now (`source <file>`, or a new terminal). It prints nothing when `GODIST_INIT` is set, because the function restores `PATH` after the command returns. Project installs only ever need the "not on `PATH`" case, because they leave the default alone. The existing scenarios that say "the CLI prints the PATH guidance" remain true; the guidance is what changes.

### Documented promises

README and `SECURITY.md` stop saying that go-dist does not touch shell configuration. They say that the `go-dist` program only prints shell code and never writes a profile, that the installer adds one marked block unless told not to, and that the uninstaller removes it.

### Testing with real shells

Behavior is tested by running real shells with an isolated `HOME`, a stub `go` in the managed version (no network), and a minimal `PATH`: new-terminal behavior (`bash -i`/`zsh -i` reading the profile), `source` in an open shell, sourcing twice, an earlier `go` that must lose, `use` followed by `go version` in one shell, and the guard with the executable removed. The shells are bash (macOS's 3.2 and Linux's), dash, zsh, and fish; a shell that is missing locally is skipped, and CI installs zsh and fish and requires them (`GODIST_REQUIRE_SHELLS=1`) so coverage cannot silently drop.

## Risks / Trade-offs

- The installer edits a file the user owns. → One marked, guarded block; byte-for-byte restoration on uninstall; symlinks respected; opt-out and an explicit file; the CLI itself never writes a profile.
- `$SHELL` is the login shell, which may not be the shell in use. → The printed line and `GODIST_PROFILE` cover it, and the block carries its shell name.
- POSIX shell code is easy to get subtly wrong (globbing and word splitting of `PATH`, bash 3.2 limits, empty entries). → The snippet is small, avoids bash-only features, and is tested in bash 3.2, dash, and zsh.
- A terminal opened before the profile block exists does not have the function. → The installer says to open a new terminal or source the profile once, as nvm does; the CLI guidance covers the rest.
- Non-terminal programs (IDEs, cron, GUI launchers) do not read interactive profiles. → Documented as out of scope; users add the managed `bin` to the environment those programs read.
- Running `init` at every shell start costs about 5 ms. → Accepted; it keeps the code current across upgrades.
- `GODIST_INIT` is exported, so a script run inside an integrated terminal inherits it, and its `go-dist use` prints no guidance even if that script's `PATH` is wrong. → Accepted: the inherited `PATH` is normally the terminal's, which is right.
- The block makes the `go-dist` *function* available, not the executable's directory. → The installer keeps telling the user that the install directory is not on `PATH` whenever it is not, because scripts and non-interactive shells do not run the function; the block does not add it.

### Implementation notes

- The block is separated from earlier content by exactly one blank line, always, and the uninstaller removes the block together with that one blank line, so install-then-uninstall is byte-exact. A profile with no final newline gains one before the block.
- A profile that already holds the block gets it replaced in place; any further copies are dropped.
- `hash -r` in the re-fronting step is redundant in bash, dash, and zsh (they re-resolve after `PATH` changes) but is kept so a shell that caches command locations never keeps a stale `go`.
- When the diagnosis finds the profile already holds the block, the guidance says the shell is already set up and only how to load it now, instead of printing the setup commands again. The fish commands use `mkdir -p` and `printf`, never a heredoc, because fish has none.
