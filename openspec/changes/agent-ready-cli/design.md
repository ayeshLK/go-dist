## Context

See proposal.md. go-dist is a short-lived CLI: no daemon, state in the go-dist home, commands that change state take a lock for a short step. Errors are plain `error` values printed by `execute` with exit status 1; only signals produce other statuses. `list` prints prose. The project-selection logic (`findProjectFile`, `selectToolchain`, `toolchainBase`) and the shell diagnosis (`diagnosePath`) already exist and are used by `install` and the guidance after `use`. `provision` installs a version without changing the default.

## Goals / Non-Goals

**Goals:**
- An agent can run a command under a chosen Go, diagnose a wrong or missing `go`, and read results, without parsing prose and without changing shared state.
- Nothing about existing text output or successful behavior changes.

**Non-Goals:**
- An MCP server; it will wrap these commands in a later change and needs the stdout/stderr discipline set here.
- Making `use` safe for parallel agents; the guidance is to use `exec`.
- Windows; `exec` uses the Unix `exec` call and go-dist supports Linux and macOS.

## Decisions

### Exit statuses come from typed errors

Commands keep returning `error`. A small set of sentinel errors (usage or invalid argument, not installed, network unreachable, release not found) is wrapped at the places those conditions arise, and `execute` maps an error to a status with `errors.Is`: usage 2, not installed 3, network unreachable 4, release not found 6, anything else 1 (a checksum mismatch stays 1 and is documented as neither retryable nor a normal outage), plus 5 from `status` and the signal statuses as today. Status 4 and 6 are separate because a caller retries one and not the other: 4 wraps transport and HTTP failures of the release list and downloads, 6 wraps "the list loaded but has no such release or no archive for this platform". `exec` bypasses the table: any error that arises before the command starts maps to 125. The wrapping sits where the condition is known (`parseVersion`, the not-installed checks, the HTTP fetches for the release list and downloads), so messages do not change. Alternative: a table of message substrings (brittle), or a status per command (loses the meaning). Statuses 2 to 5 refine what was 1, which is compatible with anything that only tests for non-zero.

### `exec` replaces the process

After validating arguments and provisioning the version if needed, `exec` builds the environment and calls the Unix `exec` system call, so go-dist is gone and the command owns the terminal, signals, and exit status exactly, with nothing to forward and no wrapper exit code to get wrong. The command name is resolved against the new `PATH` (so `go` is the chosen version's) before the call; a name that is not found exits 127 and one that is not executable 126, as a shell does. Every failure that originates in go-dist uses 125 (the convention `docker run` uses), including a usage error, an invalid version, a version that is not installed under `--no-install`, and a network or checksum failure while provisioning, with the specific cause on standard error. That makes 125 the one rule a caller needs: the 2 to 6 table does not apply under `exec`, so a command that exits 2 or 3 is never mistaken for a go-dist failure. Because the process is replaced, go-dist never exits for the command; the caller's `wait` sees the command's own status or death by signal exactly as if it had run the command directly, and tests observe the child's wait status. The command is looked up with `exec.LookPath` on the new `PATH`; if the lookup returns `exec.ErrDot` (a relative `PATH` entry resolving into the current directory) go-dist refuses with 125 and runs nothing. The command's environment is the caller's with `PATH` prefixed by the version's `bin`, `GOROOT` set to the version, and `GOTOOLCHAIN=local` so a project's `toolchain` line cannot replace the version the caller asked for; nothing else is touched.

On-demand installation uses `provision`, which leaves the default alone, and writes its messages to standard error. This matters now because the command's standard output must hold only its own output. `--no-install` turns a missing version into a 125 failure before anything is downloaded.

Alternative: spawn the command as a child and wait. Rejected because it needs signal forwarding and exit-status translation for no benefit, and it would make go-dist's status ambiguous with the command's.

### `status` and `exec --no-install` change nothing

`newStoreContext` creates and marks the go-dist home, and `install`, `provision`, and `uninstall` run `sweep`, which deletes files. `status` uses a read-only opener that only reads what exists (no marker, no directories, no lock, no sweep), and `exec --no-install` refuses before opening the home for writing. Tests run both against a pre-populated home with a dead-owner leftover in `tmp/` and compare the whole tree before and after, as well as the no-home case.

### `status` assembles what exists

`status` computes three sections with the existing functions: the managed state (installed names, default, home) without creating the home; the shell (`diagnosePath` with the caller's `PATH`, which says whether the managed `go` wins, which one does, or that none is found); and the project (`findProjectFile`, `selectToolchain` with the base `toolchainBase` gives, and whether the required version is installed). Each problem carries a `fix` string that reuses the guidance text. It exits 0 when there is no problem and 5 when there is, printing the whole report either way. The verdict is split: the JSON has `shell_ok` and `project_ok` beside `ok`. A non-interactive agent that uses `exec` never reads the profile, so its shell would always be "not fine" and exit 5 for a healthy setup, which would teach agents to ignore 5. `--for exec` therefore reports the shell section but does not count it, so `ok` and the exit status reflect what `exec` actually depends on (the project requirement); without it, `ok` is the conjunction. The human form is short aligned lines; the JSON form is the same data.

### Findable versus installed, and HTTP classes

`status` separates `project.installed` (the toolchain is present, all `exec` needs) from `project.satisfied` (Go would also find it: `bin/go<version>`, which `install` creates and repairs, exists); `--for exec` counts only the former. With no default set the shell is never a problem, because there is no managed `go` to expect; that rule is part of the spec, help, and `AGENTS.md`. HTTP failures are classified by whether retrying helps: 5xx, 408 and 429 are status 4, 404 and 410 are 6, other client errors are 1, and a status already set deeper is never overridden by the generic network classification.

### JSON contract

`--json` prints one object, built from Go structs, with `schema: 1` first. Errors never go to standard output in either mode, so a caller can parse standard output when the status is 0 (and for `status`, 5, because a found problem is a result and not an error) and read standard error otherwise. Fields are only added within a schema number; removing or changing one bumps it and is recorded in the changelog. Sketches: `version` has `schema` and `version`; `list` has `schema`, `default` (string or null), `installed` (array), `available_status` (`ok`, `offline`, or `unreachable`, so a caller knows whether to retry), and `latest` and `available` (null unless `available_status` is `ok`); `status` has `schema`, `ok`, `shell_ok`, `project_ok`, `version`, `home`, `default`, `installed`, `shell` (`go`, `managed`, `fix`), and `project` (`file`, `requires`, `satisfied`, `fix`, or null outside a project).

### Standard output is reserved

Anything that is not a command's result goes to standard error: installation progress, lock-wait notices, warnings. `list` already sends its fetch failure to standard error; `exec` and the JSON paths are held to it by tests, and the later MCP server depends on the same rule.

### Documentation for agents

`AGENTS.md` at the repository root says, in a page: prefer `go-dist exec <version> -- <command>` over `use`; run `go-dist status --for exec --json` when something is wrong; the exit statuses and the JSON schema number. It also states three limits: a project whose `go` line needs a newer Go than the version given to `exec` fails with Go's own "requires go >= …" error, because `GOTOOLCHAIN=local` is the point of the pin; `exec` may download a version, so use `--no-install` in sandboxed or offline runs; and uninstalling a version while another process runs under `exec` with it is unsupported. The README gets a short "For agents" section that points to it, its commands live in fenced blocks, and the existing drift test is extended to check those commands against the help table.

## Risks / Trade-offs

- [`uninstall` of a version racing a command already replaced by `exec`] → `provision` releases the lock before the process is replaced, so a parallel `uninstall` of that version can remove the toolchain mid-run. Holding a lock across `exec` is not worth its cost; it is documented as unsupported in `AGENTS.md` and on the `exec` help page.
- [A new exit status confuses a script that compared to exactly 1] → The statuses refine failures that were 1 and are listed in help and `AGENTS.md`; success and signal statuses are unchanged.
- [`exec` being general lets a caller run any program] → It is a CLI the user already could use a shell for; the narrower, `go`-only form is reserved for the MCP change, where a tool permission would otherwise mean "any command".
- [JSON fields drift from the text output] → Both are built from the same computed values, and tests compare a JSON field with the corresponding text for each command.
- [`status` problem text drifts from the guidance printed after `use`] → The `fix` strings come from the same functions the guidance uses.

## Migration Plan

None. Nothing stored changes, and existing invocations behave as before apart from the refined statuses.
