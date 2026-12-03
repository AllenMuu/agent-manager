## Background and goals

A stable opaque project ID owns memory. A matched filesystem root explains the current target; it does not select a second database. The same ownership algorithm serves recall and capture. The trusted boundary index includes children inaccessible to the caller and stale roots that must block fallback to a parent.

## Alternatives and decision

| Approach | Benefit | Cost and risk | Decision |
|---|---|---|---|
| Extend exact Lookup alone | Small compatibility surface | Cannot handle nested real targets or detect denied child boundaries | Keep only as a compatibility wrapper |
| Introduce a separate identity database | Rich identity index | Creates competing authority, migration and synchronization work | Reject for this slice |
| Revisioned existing registry plus shared resolver | One explicit identity authority, stable IDs, reusable authorization | Requires integration and stale-state checks at every delivery boundary | Adopt, with fail-closed regression fixtures |

## Registry v2 and upgrade

The existing `<config>.projects.json` or explicit registry contains `schemaVersion: 2`, positive `revision`, and `projects[]`. Each entry has its existing opaque `id`, `roots[]` with trusted host `namespace`, canonical absolute `directory`, and a locally captured directory `identity`. `pipelineRoot` is fixed per ID; optional `memoryRoot` stays absent unless explicitly bound by later slices. Resolving does not create either root.

The host binds namespace using a cached host/machine identity plus OS, not a request field. Directory identities combine volume/device, inode and birth time on supported Darwin/Linux filesystems, avoiding path-derived IDs and inode reuse. Linux filesystems unable to provide birth time fail closed. Identity tokens are local state, not portable authorization.

Legacy arrays open read-only. Upgrade previews all IDs/data roots, binds the original content digest and revision, writes a no-overwrite backup, and commits the v2 envelope under the existing filesystem lock/atomic replacement protocol. IDs remain unchanged and pipelineRoot is the old Directory. Malformed or duplicate keys, unknown fields/schema, duplicate IDs, conflicting lexical/real directories, invalid encoding and unsafe state aliases reject opening. Stale v2 roots stay in the complete index. Old binaries reject the envelope rather than silently converting it back to v1; this does not claim old-writer isolation for future canonical migration.

## Ownership and access

```mermaid
flowchart LR
  T[Real absolute targets or bounded read CWD] --> B[Complete same-namespace boundary snapshot]
  B --> O[Deepest path-component owner plus canonical target]
  O --> A[Exact intent-specific owner authorization]
  A --> V[Validate identity and inert declaration]
  V --> R[Resolution with revision and path observations]
  R --> C[Revalidate before confirmed action]
  C --> G[Gateway or pinned pipeline database]
```

The resolver has no provider. It evaluates the entire target batch and returns no partial resolutions on failure. Authorization denial wins over stale/ambiguous diagnostics and returns only metadata-free `ownership-denied`. Lexical registered boundaries are preserved even when canonicalization fails or a replaced child points into a parent. Authorized callers receive stale diagnostics, never a parent fallback. `/repo/admin` is distinct from `/repo/administrator`.

An explicit ID and optional project.yaml can constrain, but cannot override, the real target owner. YAML accepts only schema_version 1, project_id and optional bounded relative module; tags/anchors/aliases, duplicate or unknown keys, symlink declarations, traversal and payloads over 16 KiB reject. A nested independent Git repository/worktree is an inert boundary hint requiring explicit registration. Neither remote URL nor basename merges identities. There is no recursive repository scan or model inference.

Read/resolve may use CWD when no target exists, without searching child memories. Capture/consolidate without targets require an explicit ID; CLI mutations retain explicit `--project <directory>`. The trusted CLI can select operator authority; MCP retains its fixed startup owner and cannot turn a model target or declaration into access.

## Delivery roots and compatibility

- `matchedRoot`: target ownership only, from the selected worktree.
- `pipelineRoot`: the original project directory holding `.agent-manager/memory.db`, fixed across aliases.
- Evidence CWD: retained verbatim with native source digest and original content hash semantics; validated through the same resolver. It is not rewritten to pipelineRoot.
- `memoryRoot`: reserved optional binding, never created or activated here.

All pipeline init/import/extract/consolidate/search/summary/evidence/proposal/candidate paths and role context resolve the owner and pinned root. Ordinary reads use read-only SQLite and never initialize an absent DB or change schema/journal mode. SQLite may manage WAL sidecars for an existing WAL database. Missing DB reports `not initialized`; roles can still read bounded canonical memory. Task and Skill inputs stay in the selected worktree. Configurations without a canonical provider still use the registry to find alias pipeline summaries.

MCP trusted access files optionally bind `registry` and `projectDirectory`. Requests with targets require this binding; old owner-only access files continue bounded owner operations and reject target resolution as unsupported. A bound server pins startup revision. Targeted weak-write previews retain path observations until confirmation. Gateway independently authorizes exact owners before provider access. Neither global owner enumeration nor access widening is exposed as an MCP tool.

### Operator command contract

```sh
agent-manager --config config.yaml memory project registry upgrade        # preview only without y
agent-manager --config config.yaml memory project registry upgrade --yes
agent-manager --config config.yaml memory project alias add project-id --project /work/tree --yes
agent-manager --config config.yaml memory project alias remove project-id --project /work/tree --yes
agent-manager --config config.yaml memory project resolve --target /work/tree/src/a.go --target /work/tree/new.go
agent-manager --config config.yaml memory pipeline init --project /work/tree --preview
agent-manager --config config.yaml memory pipeline init --project /work/tree --expected-revision 2 --yes
```

Existing `pipeline init --project DIR` remains an explicit, non-interactive initialization request, including stdin EOF: success is exit 0 with the existing projectId/path/fts5 fields and additional pipelineRoot/revision/initialized fields. It initializes only the fixed pipelineRoot. `--preview` returns 0 and the plan without creating state; it cannot be combined with `--yes` or `--confirm`. `--confirm` displays the plan and asks for y; refusal/EOF is `not-confirmed`, exit 1. `--confirm --yes` explicitly confirms the displayed plan. `--expected-revision` rejects stale plans with exit 1. Invalid input, stale identity, unauthorized targets and uninitialized pipeline queries return nonzero (the command executable uses exit 1). These flags do not introduce automatic registration or reinterpret a directory as an ID.

Registry upgrade, alias and rebind commands display previews and require y/--yes before writes. An unconfirmed registry management preview returns success with no mapping changes, matching existing mapping commands. A stale/revoked confirmation returns a nonzero diagnostic.

### Physical relocation and pipeline rebind

`memory project relocate ID --project NEW --yes` explicitly replaces ownership roots but keeps pipelineRoot pinned. Pipeline operations then fail stale until repair; a new clone cannot create an empty replacement DB. For a physical same-filesystem move, use `memory project pipeline rebind ID --project NEW` to inspect the existing database read-only, selected owner and pending proposal IDs, with DB/WAL digest. Confirm with --yes or y. The registered new root must retain the old directory identity, the old pipelineRoot must be stale, the database must contain the owner, and revision/identity/digest/proposals must remain unchanged through confirmation. Failure preserves the original binding and pending data. Cross-filesystem copies/new clones cannot prove original identity and are rejected; explicit data migration is deferred.

## Risks and evolution

- Trusted local registry and operator CLI are authority; arbitrary same-UID edits are outside this boundary. Do not present this as OS isolation.
- Filesystem and registry observations are revalidated before use/confirmation; they do not create an OS-wide transaction with arbitrary external filesystem edits. Keep replacement regression tests and review local race boundaries.
- Native Windows backend remains unsupported. Drive/UNC, foreign host and WSL distro fixtures are offline rejection/isolation evidence only; Linux/Windows/WSL native runs and cross-agent sessions are unverified in this delivery.
- The existing canonical JSON/Mem0 and legacy SQLite stores remain active. File-first inbox, Manager migration, old-writer isolation, hooks and indexing belong to later slices; no implicit migration or dual writing occurs.

## Verification map

| Acceptance | Automated evidence |
|---|---|
| Deepest component owner, CWD bounds and all intents | memory/project_resolver_test.go |
| Denied/stale child, mixed batches, metadata-free errors, zero provider writes | memory/project_resolver_test.go; memoryintegration/project_resolver_test.go |
| v1 backup/ID preservation, alias pinned DB/pending, task worktree | cli/memory_project_test.go |
| Init script compatibility, no DB reads, physical move/rebind | cli/memory_project_test.go |
| Real native CWD/source hash retention and nested foreign rejection | cli/memory_project_test.go |
| YAML, target replacement, revision and permission revalidation, foreign namespace fixtures | memory/project_resolver_test.go; memoryintegration/project_resolver_test.go |

Run the full Go suite, CLI build, strict change validation, OpenSpec doctor JSON, and whitespace validation. Human review should focus on complete-boundary authorization, root/data separation, confirmation-time races, v1 backup and physical-move repair limits. The branch receives author self-review; an independent human review remains required before merge.
