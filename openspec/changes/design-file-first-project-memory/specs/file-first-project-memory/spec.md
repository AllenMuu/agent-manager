## ADDED Requirements

### Requirement: Shared stable project resolution
Capture, consolidation, recall and search SHALL use the same stable Project Resolver extending the existing trusted project registry. Existing opaque project IDs SHALL remain stable. Resolution SHALL use actual target paths and the longest matching path-component root within an explicitly registered namespace, and SHALL NOT derive permanent identity from CWD, basename, Git remote or an untrusted declaration alone. The trusted Resolver SHALL determine ownership against the complete registered boundary snapshot before checking caller authority. Unauthorized and stale nested roots SHALL remain blocking boundaries and SHALL NOT be filtered out to permit parent fallback.

#### Scenario: Parent directory launch and nested module
- **WHEN** an authorized caller starts in a parent directory but captures and recalls knowledge about a target inside a registered monorepo module
- **THEN** both operations resolve the same deepest module Project ID and do not write to the parent or a similarly prefixed sibling

#### Scenario: Relocation and worktree aliases
- **WHEN** an operator previews and confirms a relocated root or another worktree alias for an existing project
- **THEN** the stable ID and single approved memory root remain unchanged and stale or replaced paths cannot silently acquire that identity

#### Scenario: Unknown or ambiguous declaration
- **WHEN** a declaration names an unknown project or conflicts with registered roots or multiple equally specific identities
- **THEN** resolution fails closed without provider access, candidate creation or parent fallback; only a separate operator-confirmed request for truly unregistered input with no blocking boundary may create a private unassigned candidate

#### Scenario: Windows and WSL aliases
- **WHEN** a path uses another host, volume or WSL distro namespace
- **THEN** only an explicitly confirmed alias with independently validated target-side access may resolve and unsupported backends remain unsupported rather than being enabled by string conversion

#### Scenario: Parent authority cannot absorb a child target
- **WHEN** a caller authorized only for a registered parent requests read, search or capture for a registered child target, including by explicitly selecting the parent ID
- **THEN** the request is denied before any parent or child provider access or candidate creation, and the response and client-visible logs reveal no child ID, name, root, memory or boundary status

#### Scenario: Stale child remains a boundary
- **WHEN** a registered nested root is missing, replaced or changed to a symlink leading into the parent or another project
- **THEN** targets passing through that registered boundary cannot fall back to a shallower root after canonicalization; authorized child operators receive a stale diagnostic and unauthorized callers receive the same metadata-free denial as for a live unauthorized child

#### Scenario: Mixed target batch is rejected before effects
- **WHEN** a batch contains an authorized parent target and an unauthorized, stale or ambiguous child target
- **THEN** the entire request is rejected before any provider access or candidate creation, including unassigned quarantine, without reassigning child content to the parent

### Requirement: Identity aliases preserve workflow data placement
Resolver slice A SHALL integrate existing canonical owner selection in `memory_gateway.go`, all `pipelineProject` callers and evidence-provider construction in `memory_pipeline.go`, and role context in `roles.go`. Matching roots, the fixed legacy pipeline data root, evidence workspace paths and the approved canonical memory root SHALL remain distinct. Upgrading a v1 registry SHALL preserve its ID and original Directory as the legacy pipeline root. Registering an alias SHALL NOT relocate or duplicate workflow storage. Existing directory-valued `--project` arguments SHALL remain supported.

#### Scenario: Main root and alias share existing pending workflow
- **WHEN** a v1 fixture with an existing database and pending proposal is upgraded and another worktree is explicitly registered as an alias
- **THEN** canonical reads, pipeline queries and role context from either root resolve the same ID and pending proposal in the same fixed pipeline database, while task and Skill files still come from the selected worktree

#### Scenario: Native evidence retains its actual workspace
- **WHEN** native evidence is imported from the main root or an alias for a session whose actual CWD resolves to that same authorized project
- **THEN** the import uses the fixed pipeline database and preserves the original CWD and source hash; foreign nested or unregistered session CWDs are rejected rather than inferred from touched files or rewritten to the database root

#### Scenario: Missing workflow database does not initialize on read
- **WHEN** ordinary pipeline or role-context retrieval resolves a project with no pipeline database
- **THEN** pipeline reports not initialized and roles retain bounded canonical-only retrieval without creating database files or directories or changing journal or schema; explicit pipeline initialization requires preview and confirmation of the fixed pipeline root and never creates an alias-local second database or repairs a stale data root implicitly

### Requirement: Authority is independent from identity
Resolver results and project declaration files SHALL NOT grant permissions. Delivery boundaries SHALL retain independent trusted exact PROJECT read and write authority, and the Gateway SHALL authorize before provider access. Preview confirmation SHALL revalidate registry revision, target identity and current authority.

#### Scenario: Declaration attempts cross-project access
- **WHEN** a project file names another owner or a caller requests a multi-project operation without authority for every affected partition
- **THEN** the operation is rejected without foreign provider access or partial canonical publication and no file declaration broadens Access

#### Scenario: Target changes after preview
- **WHEN** the registry revision, alias, directory identity or required authority changes before confirmation
- **THEN** the plan is stale or denied and requires a fresh authorized resolution and preview

### Requirement: Explicit single-authority file-first transition
A project SHALL select exactly one active canonical backend. Markdown SHALL become authoritative only after explicit validated migration or initialization through the existing Gateway contract. Existing JSON, SQLite pipeline and optional configured Mem0 data SHALL NOT be silently deleted, converted into trusted facts or kept as competing writable canonical stores. Cutover and rollback SHALL drain in-flight writes and verify old-writer isolation independently of registry revisions or the new Markdown lock. Protocol-aware writers SHALL check owner binding epoch and freeze state on every commit; unmodified clients SHALL be stopped and denied old write capability, including restart through old configuration. Unverifiable isolation SHALL prevent cutover.

#### Scenario: Existing project remains unmigrated
- **WHEN** ordinary status, search or registry lookup runs before an operator selects migration
- **THEN** existing provider behavior is preserved and no Markdown store, pipeline database, remote service or migration is initialized implicitly

#### Scenario: Migration switches one project
- **WHEN** an operator confirms a frozen, backed-up and field-validated export and the source/config revisions still match
- **THEN** one atomic project backend selection becomes current for all delivery clients, stale old writers are rejected, and original data remains available only through explicit legacy inspection for that migrated owner

#### Scenario: Already-open CLI and MCP cannot write the old binding
- **WHEN** a CLI is paused before confirmation with its provider already open, a persistent MCP holds an old Gateway, or a client restarts using old configuration during cutover or rollback
- **THEN** protocol-aware stale commits are rejected by the trusted owner epoch gate, unmodified clients are stopped and prevented from reopening the writable source, and old-owner hashes remain unchanged; registry updates, new locks or file permissions alone do not count as proof that open handles are revoked

#### Scenario: Shared source or remote credentials cannot be isolated
- **WHEN** old local writers cannot be fenced per owner or Mem0 clients retain cached write credentials
- **THEN** all affected shared-source writers must be explicitly coordinated and stopped, or remote write credentials must be revoked or narrowed server-side and old-token writes verified rejected after draining requests; if other owners still require unfenced source writes or rejection cannot be verified, migration is refused without silently moving other owners

#### Scenario: Rollback after new writes
- **WHEN** rollback is requested after the Markdown backend accepted new knowledge
- **THEN** new and old writers for that owner are frozen, validated owner-scoped reverse migration preserves records, lineage and receipts, or rollback stops read-only on conflict or unrepresentable metadata without overwriting new records with an older backup

#### Scenario: Rollback preserves other owners after the snapshot
- **WHEN** owner B acquires new records, versions or receipts after owner A's backup and A is rolled back, with or without new Markdown writes
- **THEN** rollback restores only A's binding after validating unchanged source state or restores only A's validated partition under the shared backend transaction or lock, preserving B's new data, workflow state and bindings; whole-store JSON, SQLite, registry or configuration backup replacement is forbidden and unsupported partition recovery stops read-only

#### Scenario: Legacy publication spans a backend switch
- **WHEN** a legacy proposal remains publishing or reconcile_required across cutover or rollback
- **THEN** reconciliation checks its original owner, backend publication epoch or generation and receipt/history with exact source and evidence, never concludes non-publication from absence in the new current backend, and leaves uncertain or missing-generation evidence for explicit manual reconciliation without replay; pending acceptance delegates to the current Manager

### Requirement: Provenance and verification remain explicit
Candidates and canonical Markdown SHALL preserve stable project ownership, source and evidence hashes, runtime/run or explicit manual attribution, candidate lineage, record versions and supersession. Missing trust and verification metadata SHALL remain unknown or unverified. Publishing confirmation, retrieval relevance and conversation claims SHALL NOT establish verified truth or execute instructions in content.

#### Scenario: Manual or imported candidate
- **WHEN** an authorized producer captures a manual claim or imported session evidence
- **THEN** it becomes an attributed unverified candidate and cannot silently become verified canonical Project Memory

#### Scenario: Legacy records lack verification
- **WHEN** a legacy record has source and version metadata but no fact-verification evidence
- **THEN** migration preserves its available lineage without fabricating verification, trust, reviewer or historical timestamps

### Requirement: Independently initialized candidate storage
Slice B SHALL work after slice A with an absent memoryRoot and without slice C or a pipeline database. A trusted operator with exact project write and registry-binding management authority SHALL preview and explicitly confirm inbox-only initialization of one memoryRoot per Project ID. The preview SHALL bind the project, registry revision, namespace, selected absolute root, parent directory identity and intended candidate-only effects. Confirmation SHALL revalidate authority, boundaries, paths and revision, serialize initialization through a stable registry-side per-project lock and CAS, and persist a root-identity-bound descriptor and initialization receipt before permitting capture. Binding memoryRoot SHALL NOT enable Markdown authority or change the active canonical provider. Aliases SHALL share this binding and inbox. Capture SHALL validate the current binding and directory identity; operations taking both locks SHALL acquire the registry-side project lock before the root lock. Incomplete initialization SHALL NOT admit candidates.

#### Scenario: Slice A completes without a memory root
- **WHEN** a project has a v2 registry but no memoryRoot or pipeline database and slice C is unavailable
- **THEN** capture and inbox inspection report not initialized without creating files, ordinary resolution and status remain read-only, and an authorized preview/confirmation initializes only inbox and private coordination, descriptor and receipt state; no memory directory, CURRENT, canonical generation, pipeline database or backend switch occurs

#### Scenario: Worktrees share initialization and capture
- **WHEN** registered worktrees initialize or capture concurrently for the same Project ID
- **THEN** they use one approved inbox, repeated initialization of the same valid root returns the original initialization receipt without modifying candidates, receipts or registry revision, and competing different roots cannot both become active; a different bound root or another owner's occupied or overlapping storage conflicts

#### Scenario: Initialization becomes stale or incomplete
- **WHEN** authority is revoked, the registry or parent/root identity changes after preview, or initialization fails before its descriptor and registry binding are complete
- **THEN** confirmation is denied or stale and no candidate is created; incomplete directories remain unusable pending explicit recovery and are never silently adopted, overwritten or treated as Markdown authority

#### Scenario: Slice C adopts an existing inbox in place
- **WHEN** slice C freezes capture using the same lock order, inventories and backs up B candidates and receipts, and separately confirms canonical activation under the migration and publication-authority gates
- **THEN** it reuses the same root and inbox without reimport, renumbering, automatic acceptance or changes to original identity, intentHash, provenance, submission receipts or review state; canonical publication receipts remain separate
- **AND** captures committed before the freeze remain present, blocked captures revalidate after unfreezing, and retries including lost responses return their original B receipt without creating a second candidate or inbox; failed, interrupted, repeated or rolled-back adoption preserves all candidate state and prevents unconfirmed canonical publication

### Requirement: Stable candidate identity and intent-bound replay
Slice B SHALL use the fixed identity tuple K = (projectID, runtime, nativeRunID, candidateID) with bounded, unambiguous encoding. sourceHash, extractorVersion, memoryRoot and calling worktree SHALL NOT be part of K. Manual claims without a native run SHALL use an explicitly manual stable capture batch ID retained from the first preview rather than fabricate run evidence or allocate a new batch on retry. A versioned canonical UTF-8 intent envelope SHALL cover K, exact content and Type, trigger, original workspace and touched files, all source/evidence references and hashes, extractor name/version, submitted createdAt, initial trust/verification and explicit revision lineage. The schema SHALL define deterministic key ordering, array order and missing values, reject unknown fields, preserve content bytes and exclude only server-generated receipts/timestamps and transport/storage metadata. The trusted boundary SHALL compute and validate SHA-256 intentHash independently of the caller. K, intentHash and the original submission receipt SHALL become visible together in one immutable no-replace candidate envelope. Authorized replay SHALL look up K before considering intent differences.

#### Scenario: Same identity and intent across worktrees
- **WHEN** authorized producers concurrently submit or retry the same K and intent from different registered worktrees, retaining the original source workspace and submitted timestamp
- **THEN** exactly one candidate and submission receipt exist and every successful replay returns that original receipt without changing timestamps or review state, even after later canonical publication

#### Scenario: Content or provenance changes under the same identity
- **WHEN** the same K is submitted with changed content, sourceHash, evidence reference or extractorVersion, including a race between different intents
- **THEN** the changed intent conflicts instead of obtaining a new key or file; at most one initial intent succeeds and the original envelope, receipt and review state remain unchanged

#### Scenario: Explicit re-extraction creates a new candidate
- **WHEN** an operator explicitly confirms re-extraction or revision using changed evidence or an extractor version
- **THEN** a new candidateID and intent are allocated with revises pointing to the previous K and intentHash, preserving the old candidate and receipt without automatic trust elevation, acceptance or canonical publication

#### Scenario: Candidate response is lost or process crashes
- **WHEN** candidate submission fails before atomic visibility or its response is lost after visibility and the producer retries after restart or B-to-C adoption
- **THEN** lookup by the original K and validated intent creates at most one complete candidate or recovers its original receipt; success requires syncing the complete temporary envelope before no-replace publication and the parent directory afterwards, unknown durability is explicitly reconciled without allocating a new identity, and corrupt or incomplete committed envelopes require explicit recovery rather than replacement

### Requirement: Reviewable single-writer publication
Producers SHALL publish independent inbox candidates without overwriting each other. The Memory Manager SHALL be the sole canonical publication path through an exact authorized and confirmed Gateway plan, using one shared project lock and crash-consistent atomic publication. Idempotency receipts SHALL bind candidate identity and intent. Conflicting facts SHALL retain both sources and leave current knowledge unchanged until explicitly resolved. Before slice C enables publication, maintainers SHALL approve enforced OS isolation or explicitly accept the cooperative-only acceptance difference from issue #69. Status SHALL report that choice accurately. Producer-facing add, update, supersede, import, forget and legacy proposal acceptance SHALL submit candidates or requests, delegate to the trusted Manager, or reject rather than bypass its authority. A confirmation flag SHALL NOT establish Manager authority.

#### Scenario: Concurrent capture and replay
- **WHEN** multiple producers submit candidates and the same key is replayed
- **THEN** independent candidate files survive, lookup uses the stable K independently of sourceHash and extractorVersion, identical intent reuses its original submission receipt and changed content or provenance under K conflicts; any later canonical publication requires its own approved plan and receipt

#### Scenario: Contradictory facts or failed publication
- **WHEN** a candidate contradicts a current fact or publication fails before or after its atomic visibility point
- **THEN** conflicting provenance remains inspectable, readers see one complete generation, and uncertain outcomes are reconciled without blind replay

#### Scenario: Publication authority is accepted before slice C activation
- **WHEN** slice C is proposed for activation
- **THEN** acceptance covers add, update, supersede, import, forget, legacy proposal accept and MCP mutation confirmations separately, proving producers cannot directly publish through supported entry points and trusted Manager operations require exact approval; enforced mode additionally proves real OS or credential write denials, or maintainers explicitly accept and status reports cooperative-only limitations, otherwise activation is blocked

#### Scenario: Git reviews only selected long-term Markdown
- **WHEN** an operator selects sanitized long-term changes for Git review in a fixture containing working files, inbox candidates, raw sessions and runtime state
- **THEN** within the memory workspace the staged diff and tracked-file set contain only the selected long-term Markdown and expose reviewable knowledge and source changes, while working, inbox, raw sessions, credentials, pipeline databases and publication runtime state are not incidentally tracked; already tracked sensitive content blocks acceptance rather than being hidden by ignore rules, and no automatic commit occurs

### Requirement: Bounded retrieval and rebuildable views
Search SHALL return bounded current project Markdown knowledge with identifiers, versions and source attribution without requiring a database or injecting all history. Generated navigation, summaries and any future index SHALL be rebuildable independently from canonical files. Existing pipeline evidence, pending proposals and review state SHALL NOT be classified as disposable indexes.

#### Scenario: Rebuild generated navigation
- **WHEN** a generated navigation file or future search index is missing or stale
- **THEN** it may be rebuilt from the selected canonical generation without deleting or modifying canonical records or independent legacy pipeline workflow state

### Requirement: Runtime evidence and phased delivery
Global discovery SHALL use each runtime's verified effective entry or thin adapter rather than assuming arbitrary parent instruction inheritance. Acceptance SHALL distinguish code, offline tests, historical native evidence and newly executed native sessions. V1 SHALL prioritize Project Resolver and manual capture. Hook automation and optional FTS indexing SHALL remain deferred, and any future nondeterministic extraction specification SHALL define repeatable tasks, success thresholds and regression evaluation before implementation.

#### Scenario: Cross-agent V1 acceptance
- **WHEN** fixed-version Codex, Claude Code and Hermes sessions each use actually discovered entries from parent launch contexts to submit their own authorized candidates, and the Manager publishes the Codex decision
- **THEN** all three independent runtime-attributed candidate IDs, source hashes and non-overwriting submissions are observed without direct producer canonical writes, a fresh Claude session accurately restates the decision with a verifiable source, and Hermes recalls the same current canonical ID, version and hash in the same stable project
- **AND** acceptance records OS and runtime/adapter versions, launch CWD, target paths, registry revision, candidate/evidence hashes, approval decision and actual native tool observations; offline Windows/WSL rejection fixtures do not substitute for real same-ID and permission acceptance on those platforms

#### Scenario: Runtime or platform cannot be exercised
- **WHEN** only static configuration, version output or offline fixtures are available
- **THEN** native discovery, cross-agent reading and Windows/WSL filesystem behavior remain explicitly unverified and no runtime acceptance is claimed
