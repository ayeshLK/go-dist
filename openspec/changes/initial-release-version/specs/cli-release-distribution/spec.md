# Spec Delta

## ADDED Requirements

### Requirement: Release versions start below 1.0.0
The first published release SHALL be version 0.1.0, and every release SHALL stay below 1.0.0 until a maintainer explicitly declares 1.0.0.

#### Scenario: First release
- **GIVEN** no release has been published
- **WHEN** the release pull request is prepared
- **THEN** it proposes version 0.1.0

#### Scenario: Features and breaking changes before 1.0.0
- **GIVEN** the current version is below 1.0.0
- **WHEN** the changes since the last release include a feature or a breaking change
- **THEN** the proposed version raises the minor number and stays below 1.0.0

#### Scenario: Fixes before 1.0.0
- **GIVEN** the current version is below 1.0.0
- **WHEN** the changes since the last release are only fixes
- **THEN** the proposed version raises the patch number

#### Scenario: Declaring 1.0.0
- **GIVEN** the current version is below 1.0.0
- **WHEN** a maintainer requests 1.0.0 explicitly in a commit message
- **THEN** the release pull request proposes 1.0.0, and without such a request no change produces 1.0.0
