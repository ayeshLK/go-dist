# Spec Delta

## ADDED Requirements

### Requirement: Platforms, shells, and compatibility on the home page
The home page SHALL state the supported platforms (Linux and macOS, amd64 and arm64, with Windows unsupported) and the supported shells (bash, zsh, sh, fish), and SHALL link to the README's compatibility section and to the stability policy.

#### Scenario: Visitor checks platform and shell support
- **WHEN** a visitor reads the hero's install block
- **THEN** it names the supported operating systems, architectures, and shells, and says Windows is not supported

#### Scenario: Visitor wants the compatibility details
- **WHEN** a visitor follows the compatibility links
- **THEN** one reaches the README's behavior and compatibility section and the other reaches the stability policy

#### Scenario: Site and README disagree on support
- **WHEN** the platforms or shells on the site differ from those in the README
- **THEN** the check that guards site content fails before the site is deployed
