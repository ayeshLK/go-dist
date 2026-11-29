# Design

## Context

`extractTarGz` cleans each entry name, rejects absolute and parent-climbing names, joins it to the extraction directory, and writes regular files (`O_EXCL`), directories (`MkdirAll`), and symlinks. Names are checked lexically, but `MkdirAll` and `OpenFile` follow any symlink already on disk, so a link created earlier in the archive redirects later writes. Absolute link targets are rejected; relative ones are not examined. Modes are applied as `os.FileMode(h.Mode)`. `extractZip` is selected by a `.zip` suffix that never occurs for linux or darwin. See [the proposal](proposal.md).

Reproduced against the current code: `go/link -> ../..` then `go/link/PWNED` writes outside the root; `go/s -> .` then `go/t -> s/../..` yields a link that resolves above the root while passing a lexical check; a directory entry with mode 0 yields `d---------`. Real Go tarballs contain only regular files and directories, so strict rules cost nothing today.

## Goals / Non-Goals

**Goals:** a hostile archive cannot write outside the extraction directory, cannot leave an escaping link, and cannot produce an unusable or privileged file; a future release that ships a contained symlink still installs.

**Non-Goals:** size or entry-count limits (the official checksum covers genuine releases), Windows, and changing archive selection beyond dropping zip.

## Decisions

### Never create an entry beneath a symlink

Before creating any entry, check its parent chain: walk each existing component from the extraction root down to the entry's parent with `Lstat` and reject the archive if one is a symlink or is not a directory. Components that do not exist yet are created by `MkdirAll` afterwards and so cannot be links. A directory entry whose own path already exists as a symlink is rejected as well, since `MkdirAll` would treat the link as an existing directory. This is the control that stops write-through, however the links are chained, so it does not depend on getting any link target check right.

### Verify links after extraction by physical resolution

Once every entry is written, walk the extraction directory (`WalkDir` does not follow links) and, for each symlink, resolve it with `filepath.EvalSymlinks` and require the result to lie inside the extraction root, itself resolved with `EvalSymlinks` first (on macOS the temporary directory sits behind a `/var` to `/private/var` link). A link whose resolution fails (missing target or loop) or lands outside is rejected. Physical resolution is used because a lexical check of the target string is wrong: it cannot see that `s/../..` leaves the root when `s` is itself a link. Absolute link targets are still rejected up front, as today.

The alternative of rejecting every symlink is simpler but would make every install of a future release that ships one fail. Keeping contained links costs the walk above and is only exercised if such a release appears.

### Normalize modes

Each entry's mode is reduced to `mode & 0o777`, then group and other write are cleared (`&^ 0o022`), then the owner bits are forced: `| 0o600` for files and `| 0o700` for directories. This drops setuid, setgid, and sticky (which are outside `0o777` anyway but may be encoded oddly), keeps executables executable (the owner execute bit is untouched), and guarantees extraction and `RemoveAll` always work for the owner. Regular Go files (`0644`, `0755`) are unchanged. The explicit `chmod` after creation is not needed because the normalized mode is the creation mode, but directories made implicitly by `MkdirAll` for file parents keep `0755`.

### Remove zip

Delete `extractZip`, the `.zip` branch in `stage`, the `archive/zip` import, and the `.zip` suffix in `archiveFor`. A release with only a zip for the platform then has no archive, which the existing unavailable path already reports. The feed carries no zip for linux or darwin in any release, so nothing that installs today changes.

### Rejection is whole and leaves nothing

Every check fails the extraction with an error. The staging design already removes the scratch directory on failure, so a rejected archive installs nothing and leaves nothing under `tmp/`. A check that fails after files were written (the link walk) relies on the same cleanup.

## Risks / Trade-offs

- A legitimate future archive could trip a check. → Checks are limited to links and parents; regular files and directories pass. A symlink that resolves inside the root passes. The error names the rule.
- The post-extraction walk reads every entry once more. → About 15,000 entries; the cost is small next to the download and extraction.
- A reused or odd mode could still be less strict than a user expects. → The result is never more permissive than `0755` for directories and executables.
