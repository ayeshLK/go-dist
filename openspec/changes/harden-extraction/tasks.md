# Tasks

## 0. Implementation branch

- [x] 0.1 Create or switch to a dedicated feature branch before editing implementation files. Verify the active branch with `git branch --show-current` and keep commits on it for review through a pull request targeting `master`.

## 1. Extraction hardening

- [x] 1.1 Normalize archive modes: reduce each entry's mode to `& 0o777`, clear group and other write, and force owner `rw` on files and `rwx` on directories. Add table tests that extract entries carrying setuid, setgid, sticky, a crafted high bit (`1<<23`), world-writable, and zero modes, then assert the resulting file and directory modes, that a mode-0 directory still accepts entries inside it, and that the whole tree can be removed afterwards. Mutation-check the mask, the write clearing, and the owner bits. Verify `go test ./...` passes.
- [x] 1.2 Never create an entry beneath a symlink: before each entry, `Lstat` every existing component from the extraction root to its parent and reject a symlink or non-directory, and reject a directory entry whose own path already exists as a symlink. Also require every entry name to be `go` or under `go/` and the entry named `go` to be a directory, and check with `Lstat` after extraction that `go` is a real directory. Add table tests with malicious archives: traversal and absolute names, entries outside `go/`, a top-level `go` that is a link to a sibling directory that holds `bin/go`, a link followed by a file, a link followed by a directory, a link followed by a deeper path, a directory entry over a link, and a duplicate path; assert each is rejected and that nothing is written outside the extraction directory. Mutation-check the parent walk and the directory-over-link rule. Verify `go test ./...` passes.
- [x] 1.3 Verify links after extraction by physical resolution: resolve `<scratch>/go` and each symlink beneath it with `EvalSymlinks` and reject any link that fails to resolve, loops, or lands outside `<scratch>/go` (so a link to a sibling of `go/` is rejected even when its target exists); keep relative links that resolve inside; keep rejecting absolute targets. Add table tests for an escaping link, a link into a top-level sibling of `go/` whose target exists (`go/l -> ../other/x` with `other/x` present), the chained `s -> .` / `t -> s/../..` case, a dangling link, a loop, a contained link that is kept and works, an absolute target, and the macOS-style case where the scratch directory itself sits behind a link. Mutation-check the resolution and the containment test. Verify `go test ./...` passes.
- [x] 1.4 Remove zip support: delete `extractZip`, the `.zip` branch in `stage`, the `archive/zip` import, and the `.zip` suffix in `archiveFor`. Add a test that a release whose only archive for the platform is a zip is reported unavailable, and that a hard link and a device entry are rejected as unsupported. Verify `go test ./...` and `make check` pass.

## 2. Install-level verification

- [x] 2.1 Through `install` (and `provision`), serve each malicious archive from the fake release feed and assert the install fails with a clear error, no version is installed, nothing is written outside the store, and `tmp/` is empty afterwards. Include a good archive containing a contained symlink to show it still installs. Verify `go test -race ./...` passes.

## 3. Documentation

- [x] 3.1 Update the README paragraph on installation and `SECURITY.md` to say that archives are extracted defensively (no writes through links, links must stay inside the toolchain, unsafe modes are normalized), alongside the checksum check. Verify the statements against a real install.

## 4. Integration verification

- [ ] 4.1 Push the feature branch and open a pull request targeting `master` with a `fix:` title that closes #15. Verify all CI jobs pass and record the PR URL in the handoff.
