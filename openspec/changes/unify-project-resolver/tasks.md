## 1. Registry and shared resolver

- [x] 1.1 Preserve the previous implementation in a fresh isolated main clone; validate legacy and v2 schema, backup/upgrade and opaque ID compatibility.
- [x] 1.2 Resolve complete nested boundaries before authorization, including denied/stale children and mixed batches, with bounded inert declarations and revalidation.
- [x] 1.3 Add explicit alias and physical-move data-root repair with preview/confirmation, revision and identity validation.

## 2. Production integration and regressions

- [x] 2.1 Use the shared owner resolver for canonical CLI/Gateway, every pipeline entry, native evidence, Roles and target-aware fixed-owner MCP.
- [x] 2.2 Keep pipelineRoot fixed across aliases, selected worktree task files separate, and native CWD/hash intact; preserve init non-interactive compatibility and read-only no-init behavior.
- [x] 2.3 Complete regression tests for alias-only pipeline Roles, replacement at confirmation, stale mapping/data changes and no-write failure cases.

## 3. Delivery verification

- [x] 3.1 Pass go test ./... and go build -o /dev/null ./cmd/agent-manager.
- [x] 3.2 Pass openspec validate unify-project-resolver --strict --no-interactive, openspec doctor --json and git diff --check.
- [x] 3.3 Review the complete diff against scope and security invariants; record author self-review and native-platform limitations in the Draft PR.
