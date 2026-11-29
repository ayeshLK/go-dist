## 0. Branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Exit statuses

- [ ] 1.1 Add sentinel errors for usage or invalid argument, not installed, and unavailable (network), wrap them where the conditions arise (`parseVersion` and argument checks, the not-installed checks in `use` and `exec`, the release-list and download fetches) without changing any message, and map errors to statuses in `execute` (2, 3, 4, else 1; signals as today), with 5 reserved for `status`. Add Go tests: every case in the `machine-readable-output` spec (usage error, invalid version, not installed, network unavailable via a failing transport, unchanged 0, 130, 143) and that no message text changed. Mutation-check each mapping. Verify `go test ./...` and `make check` pass.

## 2. JSON output

- [ ] 2.1 Add `--json` to `list` and `version`: one object with `schema: 1` on standard output built from the same values as the text, warnings and errors on standard error, `--offline` and an unreachable release list reported as unknown fields, not as an error. Add Go tests: field presence and values for each, valid JSON with a failing release feed, standard output holding only the object, `list --json --offline`, and a JSON-versus-text consistency check. Mutation-check the stdout discipline by printing a warning to standard output. Verify `go test ./...` passes.

## 3. status

- [ ] 3.1 Add `go-dist status` (read-only, creates nothing including the home) that reports the managed state, the shell's `go` (through `diagnosePath`, with the `fix`), and the project requirement (through `findProjectFile`, `selectToolchain`, and `toolchainBase`, with the `fix`), in a short text form and with `--json`, exiting 0 with no problem and 5 with one. Add Go tests for each scenario in the `status-report` spec: a home with versions, no home (nothing created), managed first, another `go` first, no `go`, project satisfied, project missing, outside a project, the exit statuses, the JSON fields, and that each `fix` equals the text the guidance prints. Mutation-check the three sections and the exit status. Verify `go test ./...` passes.

## 4. exec

- [ ] 4.1 Add `go-dist exec [--no-install] <version> -- <command> [args…]`: validate arguments first (usage error 2, nothing created), provision a missing version with messages on standard error (or refuse with 125 under `--no-install`), build the environment (`PATH` with the version's `bin` first, `GOROOT`, `GOTOOLCHAIN=local`), resolve the command against that `PATH`, and replace the process with the Unix `exec` call; map a missing command to 127 and a non-executable one to 126; go-dist's own failures exit 125. Add Go tests, using the test binary re-executed as the command where a process replacement must be observed: each scenario in the `scoped-execution` spec (the chosen version runs and the default is unchanged, nested `go` matches, a project `toolchain` line does not swap it, two versions at once, exit status and signal pass-through, 126, 127, 125, install on demand with standard output holding only the command's output, `--no-install`, and argument errors creating nothing). Mutation-check the `PATH` prefix, `GOTOOLCHAIN`, the 125 and 127 mappings, and the standard-output discipline. Verify `go test ./...` and `make check` pass.

## 5. Help and documentation

- [ ] 5.1 Add `status` and `exec` to the help table with pages (usage, behavior, edge cases, example), list them and the exit statuses in the top-level help, and mention `--json` on the pages of `list`, `version`, and `status`. Extend the `help_test.go` checks: every new command has a well-formed page at 80 columns, the top-level help lists the statuses and the new commands. Verify `go test ./...` passes.
- [ ] 5.2 Add `AGENTS.md` (prefer `exec`, use `status --json`, the exit statuses, the JSON schema number) and a short "For agents" section in `README.md` whose commands are in fenced blocks; extend the README drift test to check those commands against the help table and the `AGENTS.md` statuses against the top-level help. Mutation-check the drift test by naming a command that does not exist. Verify `go test ./...` passes.

## 6. Integration verification

- [ ] 6.1 Extend `scripts/smoke.sh`: in the isolated home, `go-dist exec <installed version> -- go version` reports that version without changing the default, `go-dist status --json` parses and reports the managed default, and `exec` of a missing version with `--no-install` exits 125. Verify the script passes locally and in the CI smoke matrix.
- [ ] 6.2 Push the feature branch and open a pull request targeting `master` with a `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
