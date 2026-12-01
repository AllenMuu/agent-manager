## Why

Project Memory ownership must survive worktree aliases while nested projects retain their own access boundaries. Exact-directory lookup alone cannot safely resolve real file targets, and choosing a database by the current worktree loses existing pipeline proposals.

Refs #69 and #75. This is IOG2-14, slice A of the file-first design; it does not enable a new memory backend.

## What Changes

- Introduce the shared `memory.ProjectResolver`, using the complete trusted registry before exact owner authorization, including stale and inaccessible nested boundaries.
- Explicitly upgrade legacy registries to a revisioned v2 envelope, retaining opaque IDs and the original pipeline data root; support confirmed worktree aliases.
- Validate optional bounded project declarations as inert hints, never as access grants or implicit registration.
- Route canonical CLI, pipeline, role context and MCP target checks through the same resolver; keep selected task files and evidence CWD separate from the pinned DB root.
- Add read-only resolve/upgrade/alias previews and explicit physical-move pipeline rebind validation. Preserve non-interactive `pipeline init --project` compatibility, with optional preview and confirmation flags.
- Keep Windows native structured-local/registry unsupported and cross-host namespaces isolated.

## Capabilities

### New Capabilities

- `project-identity-resolution`: Stable project ownership, complete-boundary authorization, registry upgrade/alias management, and consistent legacy delivery data roots.

### Modified Capabilities

None. Canonical provider selection, exact Gateway authorization, and existing pipeline publication protocols remain in place.

## Impact

Only memory, memorypipeline, memoryintegration, memory CLI/roles and their tests change. No Web or Skill adapter changes, new dependencies, canonical migration, inbox implementation, runtime hooks or external agent configuration installation. Legacy v1 files remain read-only until explicitly upgraded; the exact original bytes are backed up before upgrade. Human review and merge are required.
