## 0. Branch

- [ ] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. One version parser

- [ ] 1.1 Add `parseVersion` (trim, drop one leading `go`, require the shape `goVersionRE` defines) and use it in `install`, `use`, and `uninstall` in place of `cleanVersion` and the leading-dot check; delete `cleanVersion`. Add the missing-patch hint for 1.21 and later in `install` and `use`, and let 1.20 and earlier through. Add Go tests: accepted forms (prefix, spaces, prereleases, `1.20`), rejected forms (`../x`, `.hidden`, `1.25/0`, empty, `go`, `1.25.0.1`), the hint text for `1.26`, `install .hidden` failing with no network access (a transport that fails the test if used), and uninstall and use giving the same error as install. Mutation-check the shape requirement and the 1.21 boundary. Verify `go test ./...` and `make check` pass.
- [ ] 1.2 Make `use` print the cleaned version (return it from `store.use`) and pin `install`, `use`, and `uninstall` output with a `go` prefix and with spaces. Verify `go test ./...` passes.

## 2. Validate before creating

- [ ] 2.1 Move store creation in `install` after the flag parse, the arity check, and version validation. Add a test that runs `install --bogus`, `install a b`, `install ""`, `use ../x`, `uninstall .hidden`, and `list --bogus` against an empty `HOME` and asserts that the usage or invalid-version error is reported and nothing exists in `HOME`. Mutation-check the order by putting store creation back before the parse. Verify `go test ./...` passes.

## 3. Small review items

- [ ] 3.1 Remove the duplicated comment in `store.go`; fix the cancellation check in `main.go` with a test for a bare and a wrapped `context.Canceled`; replace `tar.TypeRegA` after a test that extracts an entry written with it; restrict `push` in `.github/workflows/ci.yml` to `master` and verify `actionlint` passes. Verify `go test ./...` and `make check` pass.

## 4. Integration verification

- [ ] 4.1 Push the feature branch and open a pull request targeting `master` with a `fix:` title. Verify all CI jobs pass and record the PR URL in the handoff.
