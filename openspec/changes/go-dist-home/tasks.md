# Tasks

## 0. Implementation branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. CLI location

- [ ] 1.1 Resolve the go-dist home in `newStoreContext` as the design describes (`GODIST_HOME` when set and non-empty and absolute, else `.go-dist` under `os.UserHomeDir()`; a relative `GODIST_HOME`, and an unset, empty, or relative home directory, are errors naming the cause; the result is cleaned so a trailing slash is ignored), and switch the tests that set `XDG_CONFIG_HOME` (`install_test.go`, `list_test.go`, `version_test.go`, `uninstall_test.go`) to `GODIST_HOME` or `HOME`. Add tests for the default location, an absolute override, an empty override treated as unset, a relative override refused with nothing created, an unset, empty, and relative `HOME` refused (including that `HOME=foo` does not install under the working directory), a trailing slash, `install` creating the directory on demand, and `version` and `--help` creating nothing. Mutation-check each rule. Verify `go test ./...` and `make check` pass.
- [ ] 1.2 Write the marker file `.go-dist-home` (single line `go-dist home`, created exclusively, never rewritten) when the CLI creates its home or adopts an existing empty directory, and make `newStoreContext` refuse an existing non-empty directory that has no marker, with an error that says it is not empty and is not a go-dist home and creates nothing in it. Add tests: a fresh home gets the marker; an empty existing directory is adopted and marked; a non-empty unmarked directory (including one holding only a `bin/` of foreign scripts) is refused with its contents untouched; a marked home is reused and the marker is not rewritten; concurrent first runs leave one valid marker; the marker is a regular file with exactly the expected content. Mutation-check the marker write, the adoption refusal, and the exclusive create. Verify `go test -race ./...` passes.

## 2. Uninstaller

- [ ] 2.1 Update `scripts/uninstall.sh`: resolve the go-dist home by the same rules (absolute `GODIST_HOME` with trailing slashes stripped, else `$HOME/.go-dist`, refusing a relative `GODIST_HOME` and an unset, empty, or relative `HOME`), keep the symlink, non-directory, and nothing-to-purge handling (the symlink and non-directory errors tell the user to remove it by hand), and require the marker (a regular file, not a link, whose first line is exactly `go-dist home`) before removing anything, refusing otherwise with an error that says it is not a go-dist home and can be removed by hand; rename the messages to "go-dist home". Rewrite the purge tests in `scripts/test-installer-trust.sh` (drop the `XDG_CONFIG_HOME` and macOS-path cases): default home, `GODIST_HOME` override, trailing slash, empty override, relative `GODIST_HOME` refused, `HOME` unset, empty, and relative refused, a symlinked home refused with the by-hand hint, a home that is a file, `GODIST_HOME=$HOME` refused for lack of a marker, a directory holding only a foreign `bin/` refused with everything intact, a marker that is a symlink or has other content refused, a marked home removed including extra files inside it, nothing to purge, sibling directories untouched, and the piped and truncated runs. Add a test that a home created by the real CLI (a fake-feed install in a fresh `GODIST_HOME`) is accepted by `uninstall.sh`'s marker check, so the two cannot drift apart. Mutation-check the marker check, the absolute-path rules, and the cross-check. Verify `bash scripts/test-installer-trust.sh` and `go test ./...` pass.

## 3. Smoke script

- [ ] 3.1 Update `scripts/smoke.sh` to use `$HOME/.go-dist/bin`, unset `GODIST_HOME` so a caller's value cannot leak in, and drop the operating-system branch and `XDG_CONFIG_HOME`. Verify the script passes locally and in the CI smoke matrix.

## 4. Documentation

- [ ] 4.1 Update `README.md` (the location paragraph, the link layout wording, the single `PATH` line without the macOS special case, the sample output path, `GODIST_HOME` with its absolute-only rule and the marker that stops go-dist from using a non-empty directory it did not create, the purge description including the marker requirement and that a symlinked home makes purge refuse so it is removed by hand, and a sentence on relocating the home: move the directory, point `GODIST_HOME` at it, and update the `PATH` entry for its `bin` directory), and `SECURITY.md` if it describes the location. Replace "configuration directory" with "go-dist home" throughout. Verify each documented path and command against a real install in an isolated home.

## 5. Integration verification

- [ ] 5.1 Push the feature branch and open a pull request targeting `master` with a `feat:` title. Verify all CI jobs pass and record the PR URL in the handoff.
