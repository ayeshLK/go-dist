## 0. Branch

- [x] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Ignore stray directories

- [x] 1.1 Add `isVersionName` (true when `parseVersion` accepts the name) and make `installedNames` skip any directory that fails it, so `list`, `status`, the fallback default, and `exec`'s installed check agree. Add Go tests: a stray `weird` directory with a `bin/go` is absent from `go-dist list`, from `go-dist status --json` (`installed`), and from the fallback default; `uninstall weird` reports an invalid version, exits 2, and leaves the directory; `exec weird --` is refused with 125; a table of real historical names (`1.0`, `1.9.2rc2`, `1.20rc3`, `1.21.0`, `1.27rc1`, `1.26.2`) installed as directories are all listed and none hidden, while `1` (the 2012 `go1`) is an explicit expected stray; a hand-made `1.99.0` with a `bin/go` is listed (the filter is syntactic); after `uninstall` removes the last real version beside a stray, the output says none remain; `exec` of a stray name is refused as an invalid argument; hidden directories and directories without `bin/go` stay excluded as before. Update the existing tests that expect stray names to be listed last. Mutation-check the filter (remove it, and use a looser rule that lets `weird` through). Verify `go test ./...` and `make check` pass.
- [x] 1.2 Check the user-facing text: the `list` and `uninstall` help pages and the README say nothing that contradicts the rule, and the `uninstall` help page notes that a directory in `versions/` that is not a version is left alone. Verify the help and README drift tests pass.

## 2. Integration verification

- [x] 2.1 Push the feature branch and open a pull request targeting `master` with a `fix:` title. Verify all CI jobs pass and record the PR URL in the handoff. PR: https://github.com/ayeshLK/go-dist/pull/79
