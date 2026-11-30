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
