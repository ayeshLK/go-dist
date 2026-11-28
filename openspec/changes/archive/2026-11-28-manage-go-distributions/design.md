# Design

## Context

See `proposal.md` for the motivation and `specs/distribution-management/spec.md` for the behavior contract. The first release targets Linux and macOS. Go already supports project-level toolchain selection through its module/workspace configuration and environment settings; `go-dist` must leave that behavior in control when it applies.

## Goals / Non-Goals

**Goals:**

- Store multiple official Go distributions in a user-owned location.
- Provide a stable `go` command path whose selected target can be changed by `go-dist use`.
- Make installed versioned toolchains discoverable by Go's native project-level selector.
- Keep the user's existing system Go installation intact.

**Non-Goals:**

- Modify, replace, or redistribute the official Go distribution.
- Add a competing project-version file or project activation mechanism.
- Support Windows in the first release.
- Manage Go versions installed by operating-system package managers.

## Decisions

### Keep distributions and activation state in a user-owned directory

Store each Go version under a `go-dist` directory in the user's data area, with separate metadata for the active default. Do not write to `/usr/local/go` or require elevated privileges. This avoids overwriting a system-managed installation and gives `go-dist` clear ownership of the versions it manages.

Alternative considered: install into Go's conventional system directory. This risks conflicts with package managers and requires elevated access for routine version changes.

### Expose a stable `go` command through a manager-owned bin directory

Provide a stable `go` entry in a manager-owned bin directory and have it resolve through the active-version pointer. `go-dist use` changes that pointer atomically. The user adds this bin directory to `PATH` once; the CLI reports setup guidance when it is not on `PATH` and does not edit shell startup files automatically.

Alternative considered: rewrite shell startup files or the system `PATH` on every switch. Shell formats and system configuration differ, and automatic edits can create surprising changes or require elevated access.

### Expose version-named toolchain commands for Go's native selector

For each installed release, expose a `goX.Y.Z` command in the same manager-owned bin directory. Go can discover these commands through `PATH` when a project's native toolchain selection requests a specific version. This complements the active `go` entry without introducing project-specific configuration in `go-dist`.

Alternative considered: add a `go-dist` project pin file. That would duplicate Go's existing `go.mod`, `go.work`, and `GOTOOLCHAIN` behavior and could disagree with the Go command's selection rules.

### Install official release archives without changing unrelated installations

Install a requested version from the official Go distribution for the current Linux or macOS platform into the manager-owned version directory. Keep installation and activation separate: installing a version does not change the current default; `go-dist use` performs that change.

Alternative considered: install by invoking the currently selected `go install golang.org/dl/...` flow. That creates versioned launchers and requires a second download step, while leaving version storage and activation less directly managed by `go-dist`.

## Risks / Trade-offs

- [The manager bin directory is not on `PATH`] -> Print clear one-time setup instructions and verify activation commands resolve through the manager path.
- [A symlink or pointer update is interrupted] -> Switch the active target atomically and retain the previous target until the new one is ready.
- [A project requests a toolchain that is not installed] -> Preserve Go's native selection behavior, including its own download or error behavior; do not silently change the machine-wide default.
- [Linux and macOS use different archive formats and CPU architectures] -> Select release artifacts from the current OS and architecture and report unsupported combinations before changing state.

## Migration Plan

No migration is required. Existing Go installations and shell configuration remain untouched until the user adds the manager bin directory to `PATH`. Users can revert to their prior command resolution by removing that PATH entry.
