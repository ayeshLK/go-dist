# Tasks

## 0. Implementation branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. CLI location

- [ ] 1.1 Resolve the go-dist home in `newStoreContext` as the design describes (`GODIST_HOME` when set and non-empty and absolute, else `.go-dist` under `os.UserHomeDir()`; a relative `GODIST_HOME`, and an unset or empty home directory, are errors naming the cause), and switch the tests that set `XDG_CONFIG_HOME` (`install_test.go`, `list_test.go`, `version_test.go`, `uninstall_test.go`) to `GODIST_HOME` or `HOME`. Add tests for the default location, an absolute override, an empty override treated as unset, a relative override refused with nothing created, an unset and an empty `HOME` refused, a trailing slash cleaned, `install` creating the directory on demand, and `version` and `--help` creating nothing. Mutation-check each rule. Verify `go test ./...` and `make check` pass.

## 2. Uninstaller

- [ ] 2.1 Update `scripts/uninstall.sh`: resolve the go-dist home by the same rules (absolute `GODIST_HOME`, else `$HOME/.go-dist`, refusing a relative `GODIST_HOME`, an unset, empty, or relative `HOME`), keep the symlink, non-directory, and nothing-to-purge handling, and add the unknown-entries guard (allowed top-level names `versions`, `bin`, `tmp`, `active`, `lock`, `active.tmp-<digits>`, and `.DS_Store`, held in one variable; refuse naming up to ten unexpected entries and remove nothing, the executable included); rename the messages to "go-dist home". Rewrite the purge tests in `scripts/test-installer-trust.sh` (drop the `XDG_CONFIG_HOME` and macOS-path cases): default home, `GODIST_HOME` override, empty override, relative `GODIST_HOME` refused, `HOME` unset, empty, and relative refused, a symlinked home, a home that is a file, `GODIST_HOME=$HOME` refused because of its contents, an unknown entry refused with its name printed and everything intact, each allowed entry accepted including `active.tmp-123` and `.DS_Store`, an empty directory accepted, nothing to purge, sibling directories untouched, and the piped and truncated runs. Add a Go test that performs a full install, switch, and uninstall flow in a fresh home and requires every top-level entry to be in the allowlist variable read from `uninstall.sh`. Mutation-check the guard, the absolute-path rules, and the drift test. Verify `bash scripts/test-installer-trust.sh` and `go test ./...` pass.

## 3. Smoke script

- [ ] 3.1 Update `scripts/smoke.sh` to use `$HOME/.go-dist/bin`, unset `GODIST_HOME` so a caller's value cannot leak in, and drop the operating-system branch and `XDG_CONFIG_HOME`. Verify the script passes locally and in the CI smoke matrix.

## 4. Documentation

- [ ] 4.1 Update `README.md` (the location paragraph, the link layout wording, the single `PATH` line without the macOS special case, the sample output path, `GODIST_HOME` with its absolute-only rule, and the purge description including the unknown-entries refusal), and `SECURITY.md` if it describes the location. Replace "configuration directory" with "go-dist home" throughout. Verify each documented path and command against a real install in an isolated home.

## 5. Integration verification

- [ ] 5.1 Push the feature branch and open a pull request targeting `master` with a `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
