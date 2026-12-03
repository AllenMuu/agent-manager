# Design and implementation plan

The approved IOG2-9 scope and PR #78 at 5b030fd are the design authority.

Reuse Doctor plus lifecycle removal (selected): one diagnostic core and existing guarded mutation/recovery. A second scanner would drift; deleting arbitrary problematic content would discard the ownership and recovery guarantees. Neither alternative is appropriate.

Journal reads return the newest after-state for each path, including tombstones; undone entries are already removed by existing Undo. Diagnostics validate adapter placement before inspecting any recorded destination. Only a materialization with a trusted fingerprint and matching captured after-state proves copy ownership; changed content/type is unknown, legacy copies without materialization evidence are unknown. Current content alone never establishes ownership. Existing fingerprint/snapshot semantics do not distinguish a byte-identical same-type replacement; no stronger inode ownership claim is made.

`ScanScope` feeds CLI and Web; `Scan` remains the project compatibility wrapper. Project-only memory and Git diagnostics stay project-only. Each activation finding includes scope, target, management status and available evidence. No use count means no unused inference; provenance does not become trust.

Cleanup selects exactly one current managed finding and delegates to `lifecycle.Service.Remove[Global]`. Preview binds journal, filesystem fingerprint and plan; confirmation repeats scan and validation, then uses the existing anchored lifecycle removal, operation lock, journal and rollback. Missing/changed copies have manual guidance and cannot be cleaned automatically. Project cleanup Undo uses the existing Operations preview/confirm or CLI `undo --project`. Global cleanup Undo uses CLI `undo --global`; Web Resync Undo is intentionally limited to Resync and cannot undo ordinary removal. The cleanup preview explicitly explains this existing delivery-client limitation. Global diagnostics and cleanup work without a registered project.

## Plan
1. Add a read-only latest target evidence API and tests for tombstones, unrelated later operations and Undo.
2. Add scope-aware diagnostics and real filesystem tests for healthy/missing/modified/replaced/baseline-free copies, broken links, refused boundaries and read-only scans.
3. Add exact-path cleanup with stale/confirmation/ownership/failure/Undo tests; reuse lifecycle mutations.
4. Wire CLI `doctor --global`/`--cleanup` and Web scoped findings/cleanup into existing guarded plans; test API and console behavior.
5. Validate OpenSpec, full Go tests/build, full Web tests/build and embedded output, diff checks. Record six original #76 AC and remaining native/WSL gaps in PR. Author self-review because no subagent tool is available. Push one branch and Draft PR with Refs #76; never merge or close #76.

## Risks and limits
Journal and local operator remain the existing trust boundary. A fingerprint proves the recorded state, not publisher trust, usage or immutable object identity. Unsafe/ambiguous paths fail closed. Linux/Windows/WSL and native discovery require separate real-environment acceptance; this work cannot satisfy it.
