## 0. Branch

- [x] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. One version parser

- [x] 1.1 Add `parseVersion` (trim, drop one leading `go`, require the shape `goVersionRE` defines) and use it in `install`, `use`, and `uninstall` in place of `cleanVersion` and the leading-dot check; delete `cleanVersion`. Tighten the shared pattern in `project.go` (numbers bounded to six digits, a patch allowed with a prerelease) and require a minor in `parseVersion`. Add the missing-patch hint for 1.21 and later with neither a patch nor a prerelease in `install`, `use`, and `uninstall` (the same invalid-version error in each), and let `1.20` and earlier and prereleases such as `1.27rc1` through. Add Go tests: accepted forms (prefix, spaces, prereleases, `1.20`, `1.9.2rc2`, and a table of real historical names), rejected forms (`../x`, `.hidden`, `1.25/0`, empty, `go`, `1`, `1rc1`, `1.25.0.1`, a number of more than six digits), the hint text for `1.26` from all three commands and no hint for `1.27rc1`, `install .hidden` failing with no network access (a transport that fails the test if used), and uninstall and use giving the same error as install. Make `compareGoVersions` order a release after its prereleases when a patch is present (`1.9.2rc2 < 1.9.2`) and keep `1.21 < 1.21rc1 < 1.21.0` for versions without a patch, with explicit ordering tests for `1.9.2rc2` against `1.9.2`, for `1.21`, `1.21rc1`, and `1.21.0`, and for `list` ordering and the default chosen when `1.9.2rc2` is installed beside `1.9.2`. Mutation-check the shape requirement, the minor requirement, the digit bound, the 1.21 boundary, and the patch-dependent kind order. Verify `go test ./...` and `make check` pass.
- [x] 1.2 Update the `install`, `use`, and `uninstall` pages in `help.go` for the uniform validation (what a version may look like, the `go` prefix, the full-version hint) and the cleaned-version output, with a `help_test.go` check that each page says so. Verify the README drift test and `go test ./...` pass.
- [x] 1.3 Make `use` print the cleaned version (return it from `store.use`) and pin `install`, `use`, and `uninstall` output with a `go` prefix and with spaces. Verify `go test ./...` passes.

## 2. Validate before creating

- [x] 2.1 Move store creation in `install` after the flag parse, the arity check, and version validation. Add a test that runs `install --bogus`, `install a b`, `install ""`, `use ../x`, `uninstall .hidden`, and `list --bogus` against an empty `HOME` and asserts that the usage or invalid-version error is reported and nothing exists in `HOME`. Mutation-check the order by putting store creation back before the parse. Verify `go test ./...` passes.

## 3. Small review items

- [x] 3.1 Remove the duplicated comment in `store.go`; fix the cancellation check in `main.go` with a test for a bare and a wrapped `context.Canceled`; replace `tar.TypeRegA` after a test that extracts an entry written with it; restrict `push` in `.github/workflows/ci.yml` to `master` and verify `actionlint` passes. Verify `go test ./...` and `make check` pass.

## 4. Integration verification

- [x] 4.1 Push the feature branch and open a pull request targeting `master` with a `fix:` title. Verify all CI jobs pass and record the PR URL in the handoff. PR: https://github.com/ayeshLK/go-dist/pull/68
