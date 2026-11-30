# Tasks

## 1. Opt-in and the execution root

- [ ] 1.1 Make `go_dist_go` opt-in: `defaultOn: false`, `"go"` in `mcpOptInTools`, and the usage string `go-dist mcp [--enable go,use,uninstall] [--execution-root DIR]`. Verify with a test that the default tool list has exactly three tools and that `--enable go` adds `go_dist_go`.
- [ ] 1.2 Parse `--execution-root` and resolve the root at startup: absolute, existing, symlink-resolved, defaulting to the working directory; usage errors for a relative or missing path, for `/` or the home directory (given or inherited), and for the flag without `--enable go`. Verify with tests for each scenario in the spec.
- [ ] 1.3 Check `dir` against the root on every call (symlinks resolved, compared by path element, the resolved path passed to the command). Verify with tests for no `dir`, a directory inside, outside, via `..`, via a symlink, and a sibling whose name starts with the root's name. Do the same for a local package argument that is a symlink leaving the root, a sibling-prefix directory, and one that does not exist.

## 2. The argument allowlist

- [ ] 2.1 Add the pure check: allowed commands (with `mod`'s second word), per-command flag tables, `-flag value` and `-flag=value` forms, local-only package arguments, and the explicit refusal list. Verify with a table-driven test that pins every accepted and refused shape in the spec, including empty arguments, a bare `env`, `env -json`, `env -w`/`-u`, an `env` variable not on the list, `run`, `mod tidy`, `mod download`, `--`, `-test.coverprofile=/x`, `-test.outputdir`, `-exec`, `-ldflags=...`, `-o`, `-args`, `example.com/x@v1`, `/abs`, `../x`, and a URL.
- [ ] 2.2 Call the check from `go_dist_go` before anything runs and return a tool error that names the refused item and lists the allowed commands. Verify that a refused call runs nothing (the stub records no invocation) and that an accepted call is passed to `go` unchanged.
- [ ] 2.3 Change the test stub to dispatch on `test -run <mode>`, with `-count <n>` as the exit status, so the existing runner tests (exit status, stdin, output and time bounds, no shell, process cleanup, in-use protection) pass through the real check. Verify `go test ./...` passes with none of those tests weakened.

## 3. Words and documentation

- [ ] 3.1 Rewrite the `go_dist_go` description to list the accepted commands and state the guarantee and what remains (`test` runs the project's code, including code the agent wrote, with the server's whole environment, credentials included; `build` and `fmt` write inside the root). Verify with a test that the description names the accepted commands and the warnings.
- [ ] 3.2 Update `README.md`, `AGENTS.md`, and the `go-dist mcp` text in `help.go`: the default tools are three, `go_dist_go` is enabled with `--enable go`, `--execution-root` and what omitting it does, the accepted commands, the guarantee, the inherited environment, and the named follow-up (environment scrubbing with `--pass-env`). Update `readme_test.go` so the guard requires the new warning. Verify with `go test -run 'Readme|Help|Site' .` and that `TestSiteMCPSection` still passes.
- [ ] 3.3 Verify end to end: `make check` passes, and a manual `go-dist mcp --enable go --execution-root <dir>` session accepts `test ./...` and refuses `run`, `-exec`, and a `dir` outside the root.

## Workflow follow-up

- Archive the change after the pull request is merged, and release it as a `feat!` so the changelog marks the breaking change.
