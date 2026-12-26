## ADDED Requirements

### Requirement: Installation binds existing destination directory identities
Installation preview SHALL retain the identities of the scope root and existing destination parent directories and reject a replaced identity before applying the preview. Guarded publication SHALL continue to validate its destination boundary at mutation time.

#### Scenario: Existing destination parent is replaced
- **WHEN** an existing destination parent is replaced after preview
- **THEN** applying the preview reports it stale and does not install into the replacement

### Requirement: Materialization preserves guarded conflict handling
The system SHALL preserve `auto`, `symlink-only`, and `copy-only` behavior. Auto SHALL fall back to copy only when the link creation stage classifies the error as `ErrLinkUnavailable`, not on target access, ownership, conflict, or copy failure. Target occupancy SHALL be keyed by normalized target path and scope; a different version is not an empty destination.

#### Scenario: Destination is occupied by another version
- **WHEN** an installation selects a different version for an occupied target path in the same scope
- **THEN** it reports the conflict and requires the existing explicit replacement confirmation

### Requirement: Preserve uncertain publication remnants on failure
When guarded publication fails and safe removal cannot be established, the system SHALL preserve uncertain parent directories and staging contents and report their possible locations without treating those locations as cleanup authority. The original error SHALL remain inspectable and failure SHALL NOT be reported as a successful installation.

#### Scenario: Final validation fails after a copy candidate is staged
- **WHEN** final validation fails after a copy candidate was staged and safe removal cannot be established
- **THEN** the candidate and uncertain directories remain, the failure reports their possible location, and no successful installation is recorded
