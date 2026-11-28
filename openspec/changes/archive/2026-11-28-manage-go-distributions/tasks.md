# Tasks

## 1. CLI and managed installation layout

- [x] 1.1 Create the CLI entry point and `install`, `list`, and `use` command structure; verify `go-dist --help` documents the commands and invalid input returns a useful error.
- [x] 1.2 Define the user-owned distribution store, active-version state, and manager bin layout; verify path resolution and state handling with temporary-directory tests.

## 2. Install and list distributions

- [x] 2.1 Implement Linux and macOS release artifact selection and installation for supported OS and architecture combinations; verify successful and unsupported-version cases with downloader tests.
- [x] 2.2 Implement `go-dist list` with installed versions and active-default marking; verify empty, populated, and active-version output.
- [x] 2.3 Document installation and listing examples, including the manager's user-owned storage location; verify the documented commands match CLI help.

## 3. Activate the machine-wide default

- [x] 3.1 Implement `go-dist use <version>` by atomically updating the manager-owned active target and expose version-named toolchain commands for installed releases; verify switching and rollback behavior with filesystem tests.
- [x] 3.2 Add PATH setup guidance when the manager bin directory is not on `PATH`; verify the guidance works in a clean Linux and macOS shell without modifying system Go installations.
- [x] 3.3 Verify that a project using Go's native toolchain selection continues to select its project toolchain while an ordinary command outside that project uses the selected default.
- [x] 3.4 Document machine-wide activation, PATH setup, and interaction with `go.mod`, `go.work`, and `GOTOOLCHAIN`; verify the documented workflow in a clean user environment.

## 4. Cross-platform integration

- [x] 4.1 Run the CLI install/list/use workflow on supported Linux and macOS environments and verify that each reports and runs the selected Go version.
