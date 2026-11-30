# Spec Delta

## MODIFIED Requirements

### Requirement: Reviewed and tested publication
A release SHALL be published only from a merged release pull request that has an approving review from a user with write access other than its author or was merged by a repository administrator, from the exact commit that passed the release checks, and only after the publication environment's required reviewer approves it.

#### Scenario: No reviewed release
- **WHEN** publication is requested and there is not exactly one merged, pending release pull request
- **THEN** the release is not built or published

#### Scenario: Release source not reviewed
- **WHEN** the merged release pull request lacks an approving review from a user with write access other than its author and was not merged by a repository administrator, or a recovery commit includes changes that were not merged through a pull request satisfying the same rule
- **THEN** the release is not built or published

#### Scenario: Tag matches tested commit
- **WHEN** a release is published
- **THEN** its tag resolves to the commit that was built, tested, and signed, and an existing tag at a different commit stops the release

#### Scenario: Failed native verification
- **WHEN** any native verification of a release archive fails
- **THEN** the release remains unpublished

#### Scenario: Unprotected publication environment
- **WHEN** the publication environment lacks required reviewers or is not restricted to `master`
- **THEN** the release is not published

#### Scenario: Administrator bypass permitted
- **WHEN** the publication environment has required reviewers and is restricted to `master` but allows administrator bypass
- **THEN** the release is not blocked, and the approval is a process control rather than an enforced one, as `SECURITY.md` describes

#### Scenario: Failure after publication
- **WHEN** verification or cleanup fails after a release is published
- **THEN** the published assets are left unchanged and verification can be re-run without rebuilding or republishing
