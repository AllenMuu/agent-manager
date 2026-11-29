## ADDED Requirements

### Requirement: Shared stable project resolution
Capture, consolidation, recall and search SHALL use the same stable Project Resolver extending the existing trusted project registry. Existing opaque project IDs SHALL remain stable. Resolution SHALL use actual target paths and the longest matching path-component root within an explicitly registered namespace, and SHALL NOT derive permanent identity from CWD, basename, Git remote or an untrusted declaration alone.

#### Scenario: Parent directory launch and nested module
- **WHEN** an authorized caller starts in a parent directory but captures and recalls knowledge about a target inside a registered monorepo module
- **THEN** both operations resolve the same deepest module Project ID and do not write to the parent or a similarly prefixed sibling

#### Scenario: Relocation and worktree aliases
- **WHEN** an operator previews and confirms a relocated root or another worktree alias for an existing project
- **THEN** the stable ID and single approved memory root remain unchanged and stale or replaced paths cannot silently acquire that identity

#### Scenario: Unknown or ambiguous declaration
- **WHEN** a declaration names an unknown project or conflicts with registered roots or multiple equally specific identities
- **THEN** resolution fails closed or retains an explicitly quarantined unassigned candidate without accessing foreign memory or choosing the parent project

#### Scenario: Windows and WSL aliases
- **WHEN** a path uses another host, volume or WSL distro namespace
- **THEN** only an explicitly confirmed alias with independently validated target-side access may resolve and unsupported backends remain unsupported rather than being enabled by string conversion

### Requirement: Authority is independent from identity
Resolver results and project declaration files SHALL NOT grant permissions. Delivery boundaries SHALL retain independent trusted exact PROJECT read and write authority, and the Gateway SHALL authorize before provider access. Preview confirmation SHALL revalidate registry revision, target identity and current authority.

#### Scenario: Declaration attempts cross-project access
- **WHEN** a project file names another owner or a caller requests a multi-project operation without authority for every affected partition
- **THEN** the operation is rejected without foreign provider access or partial canonical publication and no file declaration broadens Access

#### Scenario: Target changes after preview
- **WHEN** the registry revision, alias, directory identity or required authority changes before confirmation
- **THEN** the plan is stale or denied and requires a fresh authorized resolution and preview

### Requirement: Explicit single-authority file-first transition
A project SHALL select exactly one active canonical backend. Markdown SHALL become authoritative only after explicit validated migration or initialization through the existing Gateway contract. Existing JSON, SQLite pipeline and optional configured Mem0 data SHALL NOT be silently deleted, converted into trusted facts or kept as competing writable canonical stores.

#### Scenario: Existing project remains unmigrated
- **WHEN** ordinary status, search or registry lookup runs before an operator selects migration
- **THEN** existing provider behavior is preserved and no Markdown store, pipeline database, remote service or migration is initialized implicitly

#### Scenario: Migration switches one project
- **WHEN** an operator confirms a frozen, backed-up and field-validated export and the source/config revisions still match
- **THEN** one atomic project backend selection becomes current for all delivery clients, stale old writers are rejected, and original data remains available only through explicit legacy inspection for that migrated owner

#### Scenario: Rollback after new writes
- **WHEN** rollback is requested after the Markdown backend accepted new knowledge
- **THEN** writers are frozen and a validated reverse migration is required or rollback stops read-only without overwriting the new records with an older backup

### Requirement: Provenance and verification remain explicit
Candidates and canonical Markdown SHALL preserve stable project ownership, source and evidence hashes, runtime/run or explicit manual attribution, candidate lineage, record versions and supersession. Missing trust and verification metadata SHALL remain unknown or unverified. Publishing confirmation, retrieval relevance and conversation claims SHALL NOT establish verified truth or execute instructions in content.

#### Scenario: Manual or imported candidate
- **WHEN** an authorized producer captures a manual claim or imported session evidence
- **THEN** it becomes an attributed unverified candidate and cannot silently become verified canonical Project Memory

#### Scenario: Legacy records lack verification
- **WHEN** a legacy record has source and version metadata but no fact-verification evidence
- **THEN** migration preserves its available lineage without fabricating verification, trust, reviewer or historical timestamps

### Requirement: Reviewable single-writer publication
Producers SHALL publish independent inbox candidates without overwriting each other. The Memory Manager SHALL be the sole canonical publication path through an exact authorized and confirmed Gateway plan, using one shared project lock and crash-consistent atomic publication. Idempotency receipts SHALL bind candidate identity and intent. Conflicting facts SHALL retain both sources and leave current knowledge unchanged until explicitly resolved. Status SHALL distinguish cooperative writer conventions from enforced OS isolation.

#### Scenario: Concurrent capture and replay
- **WHEN** multiple producers submit candidates and the same key is replayed
- **THEN** independent candidate files survive, identical intent reuses its receipt and different content under the same key conflicts without duplicate canonical records

#### Scenario: Contradictory facts or failed publication
- **WHEN** a candidate contradicts a current fact or publication fails before or after its atomic visibility point
- **THEN** conflicting provenance remains inspectable, readers see one complete generation, and uncertain outcomes are reconciled without blind replay

### Requirement: Bounded retrieval and rebuildable views
Search SHALL return bounded current project Markdown knowledge with identifiers, versions and source attribution without requiring a database or injecting all history. Generated navigation, summaries and any future index SHALL be rebuildable independently from canonical files. Existing pipeline evidence, pending proposals and review state SHALL NOT be classified as disposable indexes.

#### Scenario: Rebuild generated navigation
- **WHEN** a generated navigation file or future search index is missing or stale
- **THEN** it may be rebuilt from the selected canonical generation without deleting or modifying canonical records or independent legacy pipeline workflow state

### Requirement: Runtime evidence and phased delivery
Global discovery SHALL use each runtime's verified effective entry or thin adapter rather than assuming arbitrary parent instruction inheritance. Acceptance SHALL distinguish code, offline tests, historical native evidence and newly executed native sessions. V1 SHALL prioritize Project Resolver and manual capture. Hook automation and optional FTS indexing SHALL remain deferred, and any future nondeterministic extraction specification SHALL define repeatable tasks, success thresholds and regression evaluation before implementation.

#### Scenario: Cross-agent V1 acceptance
- **WHEN** Codex captures an authorized decision from a parent launch directory and the operator publishes it
- **THEN** a fresh Claude session and Hermes session resolve the same stable project, retrieve the same current record and source through their actually discovered entries, and acceptance records runtime/environment versions and actual native observations rather than fixture claims

#### Scenario: Runtime or platform cannot be exercised
- **WHEN** only static configuration, version output or offline fixtures are available
- **THEN** native discovery, cross-agent reading and Windows/WSL filesystem behavior remain explicitly unverified and no runtime acceptance is claimed
