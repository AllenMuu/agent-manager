## ADDED Requirements

### Requirement: Hermes Skill placement uses a verified target context
The system SHALL resolve a Hermes global root from the server's effective `HERMES_HOME` and profile context, or require an explicit valid root when that context is ambiguous. It SHALL bind the selected root, scope, project location, configuration and relevant directory identities to the preview and revalidate before mutation. Resync and Undo SHALL use the recorded target context and SHALL NOT recalculate an earlier destination from a changed environment.

#### Scenario: Profile changes after preview
- **WHEN** the effective profile, target root or recorded directory identity changes after a preview
- **THEN** the system rejects the stale plan without publishing a Skill

#### Scenario: Ambiguous profile
- **WHEN** the effective profile cannot be established
- **THEN** the system rejects the operation and requests an explicit valid root

### Requirement: Project locations and trust remain explicit
The system SHALL default Hermes project placement to `.hermes/skills` and support explicitly selecting `.agents/skills`. It SHALL inspect both locations for visibility and conflicts, never double-write or automatically migrate, and remove only the selected managed placement. It SHALL distinguish disabled discovery, untrusted project and unverified discovery, and SHALL NOT modify trust configuration or claim native discovery from file placement alone.

#### Scenario: Project discovery is disabled
- **WHEN** native configuration disables project discovery
- **THEN** the system reports that reason without enabling discovery or changing project trust

#### Scenario: Same name in the other project location
- **WHEN** the other native location contains a same-name Skill
- **THEN** the system identifies the conflict and does not remove that other entry

### Requirement: Hermes SubAgent placement is unsupported
The system SHALL reject Hermes SubAgent planning and execution without writing files.

#### Scenario: SubAgent requested
- **WHEN** a user requests a Hermes SubAgent placement
- **THEN** preview and execution return unsupported and leave the filesystem unchanged
