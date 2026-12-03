## ADDED Requirements

### Requirement: Scope-aware evidence diagnostics
Doctor SHALL inspect supported Global and Project Skill placements using the latest effective journal after-state per destination. Normal removals, overwritten records and undone operations SHALL NOT generate historical missing-target false positives. Diagnostics SHALL be read-only and SHALL NOT execute Skills, access the network, infer unused status from absent usage, or infer publisher trust from absent provenance.

#### Scenario: A journal-owned copy is missing or changed
- **WHEN** a recorded copy is absent, has different content, or has a different filesystem type
- **THEN** Doctor reports the exact destination, scope and historical baseline, distinguishes missing from changed/replaced, and offers no automatic deletion

#### Scenario: A copy has no trusted baseline
- **WHEN** a directory has no current materialization evidence
- **THEN** Doctor reports unknown management without comparing it to library content to infer ownership

#### Scenario: A healthy recorded copy exists
- **WHEN** its recorded fingerprint and after-state match
- **THEN** Doctor reports managed status with traceable source and baseline evidence

### Requirement: Exact-path guarded diagnostic cleanup
Cleanup SHALL preview one exact supported destination and its impact, require explicit confirmation, revalidate current scope, ownership, filesystem and journal state, and use existing lifecycle and journal recovery. It SHALL refuse unknown, unmanaged, out-of-scope and stale targets. Failures SHALL report actual retained state rather than success. Undo SHALL preserve existing scope isolation.

#### Scenario: Confirmed managed removal and Undo
- **WHEN** an operator confirms a current safe cleanup preview
- **THEN** only that destination is removed, the source remains, and scope Undo restores its recorded before-state

#### Scenario: Preview becomes stale
- **WHEN** destination or journal evidence changes after preview
- **THEN** confirmation refuses cleanup and preserves current content

#### Scenario: Removal fails
- **WHEN** publication fails
- **THEN** cleanup returns the failure and existing recovery retains or restores the actual before-state
