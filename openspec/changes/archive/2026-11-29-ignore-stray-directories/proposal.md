## Why

Re-auditing issue #64 found that go-dist lists things it will not manage. After `harden-cli-inputs`, `uninstall`, `use`, and `exec` accept only names that look like Go versions, but `go-dist list` still shows any directory under `versions/` that holds a `bin/go`, for example `goweird`, after the recognized versions. A user can see such a directory and cannot use or remove it with go-dist. The main spec also still says the opposite in two scenarios: unrecognized names are listed alphabetically after the recognized ones, and `uninstall` removes a directory such as `weird`. #68 changed the behavior without modifying those scenarios, so the spec and the code disagree.

## What Changes

- A directory under `versions/` whose name does not have the form of a Go version is a stray directory: it is not listed, not reported by `go-dist status`, never a candidate for the fallback default, and not removable by `uninstall`, which reports an invalid version and leaves it for the user to delete.
- One check, shared with version-argument validation, decides what counts as an installed version, applied where the installed versions are read so `list`, `status`, and the fallback default agree. `exec` refuses a stray name through the same check on its argument.
- Correct the two main-spec scenarios that now contradict the behavior: "Unrecognized installed names" (list) and "Name that is not a Go version" (uninstall); both keep their names with new behavior.

## Capabilities

### New Capabilities

### Modified Capabilities
- `distribution-management`: the list requirement no longer lists stray directories, and the uninstall requirement refuses a name that is not a version.

## Impact

- `list.go` (the installed-version reader), its callers in `main.go`, `status.go`, and `uninstall.go`, and their tests.
- A stray directory that used to appear in `go-dist list` no longer does. go-dist never creates one, so this only affects directories a user or another tool put there.
- No change to installed versions, links, or the go-dist home layout.
