## ADDED Requirements

### Requirement: Scoped diagnostic evidence and cleanup
The Web console SHALL display Global and Project Doctor findings with management status and available source/baseline evidence from the shared diagnostic core. Exact-path cleanup SHALL use expiring guarded plans, explicit confirmation and the selected scope journal. Unknown, unmanaged and changed targets SHALL have manual guidance without cleanup actions.

#### Scenario: Review a Global cleanup
- **WHEN** the operator requests cleanup for a managed Global finding
- **THEN** the preview contains the exact Global destination, confirmation revalidates it, and only the Global journal records the operation

#### Scenario: Changed copy in either scope
- **WHEN** Doctor identifies a changed or baseline-free copy
- **THEN** the console shows unknown ownership and manual guidance without offering automatic removal
