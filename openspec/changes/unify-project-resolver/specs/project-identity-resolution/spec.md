## ADDED Requirements

### Requirement: Explicit versioned project registry
The system SHALL store trusted project boundaries in the existing registry as a schemaVersion 2 envelope with positive revision and projects, retaining opaque IDs, namespace-scoped canonical roots with captured directory identity, a fixed per-ID pipelineRoot, and optional memoryRoot. Reads SHALL NOT initialize storage. Legacy v1 arrays SHALL be read-only until an explicit preview, backup and confirmation upgrades them without changing IDs or the original pipeline data directory.

#### Scenario: Upgrade preserves identity and historical data
- **WHEN** an operator confirms a preview of a valid v1 registry with existing workflow data
- **THEN** the original bytes are backed up without overwrite and each old ID and Directory becomes the same ID, single root and fixed pipelineRoot in v2
- **AND** unconfirmed reads/previews leave the registry and data unchanged

#### Scenario: Invalid or conflicting registry
- **WHEN** schema, encoding, path, duplicate key/ID, directory ownership or real-directory validation fails
- **THEN** opening the registry fails closed without dropping a boundary or rewriting the file

#### Scenario: Explicit alias confirmation
- **WHEN** an authorized operator previews and confirms alias add or removal at the unchanged registry revision and directory identity
- **THEN** only the selected project's roots change and its pipelineRoot and opaque ID remain unchanged
- **AND** revoked access, changed revision or replaced new directory rejects the confirmation

### Requirement: Complete-boundary ownership before authorization
The shared memory.ProjectResolver SHALL resolve absolute real targets using the complete same-namespace boundary snapshot, including inaccessible and stale nested roots. It SHALL determine deepest path-component ownership before intent-specific exact owner authorization. Explicit project ID, declaration, CWD, basename and Git remote SHALL NOT override target ownership or grant access.

#### Scenario: Nested project defeats parent and string prefix
- **WHEN** registered /repo, /repo/admin and /repo/gateway contain selected targets
- **THEN** each target belongs to its deepest component root and /repo/administrator does not belong to admin
- **AND** read, resolve, capture and consolidate agree on target ownership

#### Scenario: Parent permission cannot borrow a child
- **WHEN** a caller with only parent access selects a child target, including by explicitly naming the parent ID
- **THEN** the result is metadata-free ownership-denied with no child ID, name, path or health status
- **AND** no provider, candidate or parent-memory operation occurs

#### Scenario: Invalid child remains a blocking boundary
- **WHEN** a registered nested child is missing, replaced, or redirected by symlink to its parent or another project
- **THEN** authorized child access receives stale and unauthorized access receives the same metadata-free denied result
- **AND** the target never falls back to the parent

#### Scenario: Ambiguous ownership is refused
- **WHEN** input and canonical boundaries disagree or equally deep different owners conflict
- **THEN** an authorized caller receives ambiguous or conflict without selecting an arbitrary owner
- **AND** unauthorized callers receive metadata-free denied before such diagnostics

#### Scenario: Entire batch is authorized before provider access
- **WHEN** a multi-target request contains any denied, stale, ambiguous or unresolved target
- **THEN** the whole batch is rejected with no partial resolutions, provider calls or candidate writes
- **AND** content is not redirected to a permitted owner or private unassigned area

#### Scenario: Bounded CWD fallback
- **WHEN** a read has no explicit targets
- **THEN** an explicitly selected project is used before the read-only CWD fallback, without scanning child memories
- **AND** a targetless capture or consolidate requires an explicit project identity

### Requirement: Inert bounded declarations and filesystem observations
Optional .agent-manager/project.yaml SHALL accept only schema_version 1, project_id and an optional relative module under the verified root. Unknown fields, duplicate keys, tags, aliases, symlink declarations, oversized or invalid payloads and escaped modules SHALL be rejected. Resolutions and mapping previews SHALL bind revision, directory identities, observed target/parent paths and current trusted access for confirmation-time revalidation.

#### Scenario: Forged or unregistered declaration
- **WHEN** a declaration names another ID or a known ID in an unregistered worktree
- **THEN** the former conflicts and the latter remains unresolved with explicit alias-preview guidance
- **AND** neither changes access, registers a root or activates a memory location

#### Scenario: Proposed file parent changes
- **WHEN** a missing final target has a verified parent at preview and that parent is replaced before confirmation
- **THEN** confirmation is stale and no memory mutation occurs

#### Scenario: Links and unsafe path text
- **WHEN** an ancestor or terminal symlink escapes the authorized boundary, or a path contains NUL, invalid encoding, traversal, or an unbased relative target
- **THEN** resolution fails closed without provider access

### Requirement: Consistent production data roots
Canonical CLI reads/searches/mutations, all pipeline commands, Roles context and target-aware MCP operations SHALL use the same ProjectResolver. Matched root, fixed pipelineRoot and evidence CWD SHALL remain separate. Legacy --project directory arguments SHALL retain exact registered root or alias selection without reinterpretation as IDs or automatic registration. Gateway SHALL independently check exact owner access.

#### Scenario: Main root and alias share existing workflow state
- **WHEN** a v1 project with a DB and pending proposal is upgraded and a worktree alias is explicitly added
- **THEN** canonical retrieval, pipeline queries/proposals and Roles from both roots use the same ID and original DB/pending proposal
- **AND** task/Skill files come from the selected worktree and no alias DB is created

#### Scenario: Pipeline-only Roles through an alias
- **WHEN** the registry and workflow DB exist without a configured canonical provider
- **THEN** Roles from a registered alias reads the fixed DB summary rather than treating the alias as an uninitialized project

#### Scenario: Missing DB on an ordinary read
- **WHEN** a query or Roles context selects a valid project with no initialized DB
- **THEN** pipeline queries report not initialized and Roles retains bounded canonical-only retrieval where configured
- **AND** no DB or directory is created and no schema/journal-mode change is performed

#### Scenario: Native import keeps source identity
- **WHEN** explicit Codex/Pi evidence has a real CWD under the selected primary root or registered alias
- **THEN** the resolver verifies its exact owner while retaining original CWD and source digest/hash semantics
- **AND** nested foreign or unregistered CWD is rejected without importing any part of a failed discovery batch

#### Scenario: MCP cannot widen startup owner
- **WHEN** a model supplies targets in a child outside the fixed trusted startup owner
- **THEN** read/search/weak capture fail before provider access even if the parent owner is explicitly supplied
- **AND** target-aware requests without a trusted registry binding are unsupported

### Requirement: Compatible explicit pipeline initialization
Pipeline init SHALL initialize only the verified fixed pipelineRoot. Existing non-interactive init --project directory requests SHALL continue to succeed without prompting, including at stdin EOF. New preview, confirmation and expected-revision options SHALL have explicit behavior and stable nonzero failure semantics.

#### Scenario: Existing script and optional preview
- **WHEN** a script invokes init --project directory or init --project directory --yes
- **THEN** initialization is explicit and non-interactive, returns exit 0 on success and retains projectId/path/fts5 output with pipelineRoot/revision/initialized additions
- **AND** --preview instead displays pipelineRoot/revision with exit 0 and no state changes

#### Scenario: Confirmation refusal and stale plan
- **WHEN** --confirm receives refusal or EOF, or expected revision or directory identity changes
- **THEN** initialization fails with exit 1 and no new DB
- **AND** --preview combined with --yes or --confirm is invalid input

### Requirement: Validated physical pipeline relocation
Ownership relocation SHALL keep pipelineRoot pinned. A separate trusted preview/confirmation SHALL rebind it only to an explicitly registered physical move retaining the original directory identity, an existing readable owner DB, unchanged DB/WAL digest and pending proposals, stale old data root, unchanged registry revision and current access. Failure SHALL preserve data and the old binding.

#### Scenario: Physical move requires explicit repair
- **WHEN** a project directory containing an old DB and pending proposal is physically moved and its roots relocated
- **THEN** pipeline use fails stale until explicit rebind validation and confirmation
- **AND** successful rebind preserves the pending proposal and never creates a replacement DB

#### Scenario: Clone or changed evidence is not a rebind
- **WHEN** the proposed root is a clone/copy with a different identity, DB lacks the selected owner, data changes during confirmation, or access/revision changes
- **THEN** rebind is rejected without changing the old binding or pending data

#### Scenario: Fixed data root replaced during proposal confirmation
- **WHEN** a valid alias remains selected but its pinned pipelineRoot is replaced after proposal preview
- **THEN** confirmation returns stale and the original proposal remains pending

### Requirement: Honest local and foreign namespace support
Namespace SHALL be bound by the trusted host rather than model arguments. The system SHALL NOT apply global drive-letter-to-WSL string rewriting. Windows native structured-local/registry SHALL remain unsupported, and unverified foreign namespace roots SHALL NOT become local mappings.

#### Scenario: Offline Windows and WSL paths
- **WHEN** drive, UNC or foreign WSL-distro namespace fixtures are resolved on the local host
- **THEN** unsupported paths or foreign ownership are rejected without acquiring local access
- **AND** offline fixture success is not represented as native Windows/WSL or cross-agent runtime validation
