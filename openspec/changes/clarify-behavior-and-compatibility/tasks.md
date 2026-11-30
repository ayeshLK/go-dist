# Tasks

## 1. Stability policy

- [x] 1.1 Write `docs/stability.md` (stable surface, how breaks are signalled, defaults that may change, the `go_dist_go` example) and verify every command, exit status, `schema` and tool name it lists exists in the tool
- [x] 1.2 Point CONTRIBUTING.md's pre-1.0 paragraph at the policy, add the `!` / `BREAKING CHANGE:` commit convention there and in the policy, and verify the link resolves
- [x] 1.3 Add a step to the release instructions in CONTRIBUTING.md to compare the release pull request's changelog with the changes since the last release for a missing breaking marker, and verify the step is present

## 2. README

- [x] 2.1 Add a "Behavior and compatibility" section answering the four questions, linked to `docs/stability.md`, and add it to the header link row
- [x] 2.2 Extend `readme_test.go`: section and link exist, exit numbers 125 and 3 are stated, the `init` shells named equal `supportedShells`, the installer list is separate, `sh` is described as `PATH` only, and `use`/`exec --no-install` on a missing version print no `fix` text; verify `go test -run README` passes and fails when a shell is removed from the README

## 3. Site

- [x] 3.1 State platforms (Windows unsupported) and shells in the hero install block of `site/index.html`, and link the README section and the stability policy
- [x] 3.2 Extend `site_test.go`: site platforms and shells match the README, both links present and relative-safe; verify `go test -run Site` passes and the site builds with `scripts/build-site.sh`

## 4. Integration

- [x] 4.1 Run `openspec validate clarify-behavior-and-compatibility --strict` and `go test ./...` and verify both pass

## Workflow follow-up

- Open a PR that closes #100 and archive the change after review.
