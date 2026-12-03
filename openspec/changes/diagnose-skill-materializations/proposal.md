# Evidence-based Skill diagnostics and cleanup

## Why
Doctor currently inspects project links but misses global activations and missing or changed journal-owned copies. Operators need the same evidence and guarded removal in CLI and Web.

## What Changes
- Share scope-aware Doctor scanning, retaining project-only Git and memory guidance.
- Read the newest surviving after-state per journal path without requiring a current filesystem match. Missing, changed/replaced and baseline-free targets remain non-actionable.
- Expose management, scope, source and baseline evidence. Never infer usage or publisher trust.
- Preview and explicitly confirm exact-path cleanup through the existing lifecycle removal and scope journal/Undo. Refuse unmanaged, unknown, stale and out-of-scope targets.

## Impact
- Affected capabilities: guarded-operations-and-diagnostics, web-diagnostic-repair.
- Affected code: operation journal read API, diagnostic, CLI Doctor, Web diagnostics and guarded plans, console presentation.
- No Agent adapter, DirectoryBrowser, network or Skill execution changes.
