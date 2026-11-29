# Proposal

## Why

Extracting a release archive checks entry names lexically but follows symlinks when it writes, so an archive containing `go/link -> ../..` followed by `go/link/file` writes `file` outside the extraction directory. Reproduced against the current extractor. A lexical check of link targets alone would not close this: `go/s -> .` and `go/t -> s/../..` both pass it, yet `go/t` really resolves above the root. Archive modes are also applied as given, so a directory entry with mode 0 yields an unusable directory that breaks later entries and stops the scratch from being deleted. The official SHA-256 over TLS mitigates all of this for genuine releases, but a defence in depth is cheap here: the real Go tarballs inspected (linux/amd64 1.25.0 and darwin/arm64 1.26.2) contain only regular files and directories. Separately, `extractZip` is dead code: the release feed has no zip artifact for Linux or macOS. This is issue #15.

## What Changes

- No archive entry is ever created beneath a symlink, so a link can never be used to write elsewhere. Directory entries that collide with a link are rejected too.
- Every entry must live under the top-level `go/` directory, which must be a real directory (not a link), because that directory is the only thing installed. Entries outside it, or a `go` that is a link, reject the archive.
- After extraction, every symlink must resolve, by physical resolution through any chain of links, to a path inside the `go/` directory that is installed. Links that escape, dangle, or loop reject the archive. Links that stay inside are kept, so a future release that ships one still installs.
- Archive modes are normalized: only the permission bits survive (no setuid, setgid, or sticky), group and other write are cleared, and the owner always keeps read and write on files and read, write, and search on directories, so extraction and cleanup cannot be broken by a hostile mode.
- Zip support is removed: only `.tar.gz` archives are installable, and a release that offers only a zip for the platform counts as having no archive.
- A rejected archive installs nothing, writes nothing outside the scratch area, and leaves no scratch behind (already guaranteed by the staging design).
- Out of scope: size or entry-count limits, and Windows. Removing zip makes Windows structurally unsupported, which matches the documented platforms (Linux and macOS).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `distribution-management`: Adds a requirement that archives are extracted safely.

## Impact

- `store.go` (extraction, mode normalization, link verification, archive selection), tests with malicious archives, and a short README note. No change to commands, link layout, or on-disk layout of a good install.
