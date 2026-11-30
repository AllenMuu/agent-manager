## 1. Design-only delivery for #75

- [x] 1.1 Inspect #69/#7/#23/#56, latest main, active changes and existing Memory/Gateway/registry/pipeline evidence.
- [x] 1.2 Map V1 requirements and distinguish offline tests, historical runtime evidence and unverified behavior.
- [x] 1.3 Compare alternatives and propose Resolver, authority, provenance, migration, rollback and rebuild contracts.
- [x] 1.4 Define independently acceptable vertical slices and defer Hook/index implementation.
- [x] 1.5 Check official global discovery entries and document actual versions and unverified native acceptance.
- [x] 1.6 Validate this proposal and relevant existing specs; run applicable offline checks and record results in the Draft PR.

## 2. Review contract amendments (design only)

- [x] 2.1 Specify complete-boundary ownership before authorization, stale-child barriers, metadata-free denials and all-or-nothing batch AC for slice A.
- [x] 2.2 Separate matching roots, fixed legacy pipeline storage and evidence CWD; include existing canonical, pipeline and roles entry points and no-implicit-init AC.
- [x] 2.3 Specify old CLI/MCP handle and configuration fencing, Mem0 credential rejection, owner-scoped rollback and original-publication reconciliation AC for slice C.
- [x] 2.4 Move Manager permission-mode acceptance to C, cover all mutation and legacy acceptance paths, and add long-term-only Git review and three-runtime candidate/native recall AC.
- [x] 2.5 Re-run applicable offline tests, strict OpenSpec validation and doctor; record actual results in the Draft PR.

## 3. Slice B review amendments (design only)

- [x] 3.1 Define operator-confirmed inbox-only initialization in B with optional A memoryRoot, one per-project binding across worktrees, repeat/conflicting initialization and interrupted-init AC, independent of C and SQLite.
- [x] 3.2 Specify C's in-place handoff, capture freeze and original candidate/intent/receipt/review-state preservation AC, to execute during C without blocking B or A.
- [x] 3.3 Fix candidate identity independently of mutable provenance, define canonical intentHash, original receipt replay, content/source/extractor conflicts, explicit re-extraction lineage and crash/retry AC.
- [x] 3.4 Re-run applicable strict OpenSpec validation, doctor, related Markdown link checks and diff checks; record actual results in PR #77.

No implementation task is marked complete here. Follow-on code work requires separate reviewed slices.
