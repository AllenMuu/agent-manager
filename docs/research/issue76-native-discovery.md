# IOG2-6 verification and native discovery record

Date: 2026-11-29 UTC (November 29–30 in Asia/Shanghai). Baseline: `980d2022dcae42bc179bc7aadc2f2b89d37ffc5d`.
This record supplements the [capability matrix](issue76-skill-capability-matrix.md).
Fixture names and paths below are synthetic; no user Skill content, credentials,
or private configuration is included. No model turn or Skill-provided code was run.

## Baseline verification

All commands were run in a clean independent clone before documentation edits.
The Web build reproduced the tracked embedded assets without a Git diff.

| Command | Result | What it establishes |
|---|---|---|
| `go test ./...` | PASS, all packages | Existing domain, CLI, adapter, HTTP, filesystem and recovery tests on macOS; not real Agent/WSL acceptance |
| `go build -o ../audit-agent-manager ./cmd/agent-manager` | PASS | CLI builds with Go 1.27.4 on darwin/arm64 |
| `npm ci --ignore-scripts --no-audit --no-fund` (web) | PASS, 107 packages | Locked Web dependencies installed; no install scripts run |
| `npm test` (web) | **FAIL: 46 passed, 3 failed / 49** | Baseline has existing failing UI tests; no claim of a green Web suite |
| `npm run build` (web) | PASS | TypeScript check and Vite build; embedded assets unchanged |
| `openspec validate project-skill-installation --type spec --strict` | PASS | Existing three-mode and Resync contract is valid |
| `openspec validate webui-skill-source-sync --type spec --strict` | PASS | Existing source-import contract is valid |
| `openspec validate unify-skill-browse-and-install --strict` | PASS | Existing installation change is valid |
| `openspec validate web-diagnostics-repair --strict` | PASS | Existing diagnostic-repair change is valid |
| `openspec validate track-skill-sources-and-updates --strict` | PASS | Existing provenance/update change is valid |
| `openspec doctor` | PASS: root ok, no declared references | Relationship-health output; not behavior verification |

No new product requirement is introduced here, so no new OpenSpec change or
scenario is added. Follow-up behavior changes must update the relevant existing
specifications before implementation.

The three Web baseline failures, all in `web/src/App.test.tsx`:

| Test | Observed failure | Evidence boundary / follow-up |
|---|---|---|
| `shows marker evidence and handles SubAgents without compatibility agents` | Line 463 cannot find `skill-6` | Fixture has six recommendations; Workspace currently limits its initial display. Confirm intended pagination/summary behavior in IOG2-7 rather than changing product behavior merely to satisfy this assertion. |
| `previews installation for one or more selected Skills with explicit targets` | Line 725 expects two IDs, receives the first request's one ID | The assertion uses `calls.find(...)` after a second preview, selecting the first matching request. This failure alone does not prove the second request omitted a Skill; inspect the latest request when repairing the test. |
| `bootstraps the token, reads a Skill, previews its installation, and confirms through the local API` | Line 1019 looks for checkbox `codex`, accessible name is `Codex` | Fixture label and assertion differ in case. Keep target IDs separate from user-facing labels. |

These failures were observed with **zero tracked-file changes**. They are
reported as baseline failures, not repaired by this documentation PR. They do not
justify weakening source-inventory, preview, authentication, or ownership checks.

## Installed tools

```text
codex --version   -> codex-cli 0.172.0
claude --version  -> 2.1.326 (Claude Code)
pi --version      -> 0.85.1
hermes --version  -> Hermes Agent vgit.8c9fe96 (2026.9.24), upstream 8c9fe964
openspec --version -> 1.10.0
go version       -> go1.27.4 darwin/arm64
uname            -> Darwin 25.6.0 arm64
wsl.exe          -> not found
```

Version inspection is not a discovery or installation test. Hermes's installed
source commit is `8c9fe964009096e46f44292d036c1e0ac33c3026` and its remote is
`https://github.com/NousResearch/hermes-agent.git`. Pi is the installed
`@earendil-works/pi-coding-agent` package, not an assumed old package name.

## Codex: read-only discovery RPC

Create a disposable project fixture and separate source directories. Each Skill
has a unique `iog2-probe-*` name, a short description, and an inert instruction;
there are no scripts. At each of `.agents/skills` and `.codex/skills`, place one
ordinary directory and one absolute directory symlink to a separate source.
The actual probe used a synthetic `.git` directory marker. It did not test
ancestor traversal, a linked worktree, user-scope placement, or custom roots.

Start `codex app-server` over stdio. Send one JSON line at a time, waiting for
the preceding response before sending the next request:

```json
{"id":1,"method":"initialize","params":{"clientInfo":{"name":"iog2-doc-audit","version":"1"},"capabilities":{"experimentalApi":true}}}
{"method":"initialized","params":{}}
{"id":2,"method":"skills/list","params":{"cwds":["<absolute-fixture-project>"],"forceReload":true}}
```

Only fixture entries in response `id:2` were retained; other discovered Skills
were excluded from the record. Close stdin and wait for the spawned app-server
to exit. No `thread/start` or `turn/start` was sent.

Observed fixture entries (all `scope: repo`, RPC error absent):

```text
iog2-probe-agents-copy -> <fixture>/project/.agents/skills/.../SKILL.md
iog2-probe-agents-link -> <fixture>/sources/iog2-probe-agents-link/SKILL.md
iog2-probe-codex-copy  -> <fixture>/project/.codex/skills/.../SKILL.md
iog2-probe-codex-link  -> <fixture>/sources/iog2-probe-codex-link/SKILL.md
```

This confirms local **Project discovery** of both layouts in 0.172.0. It does
not prove Global `.codex/skills` compatibility, minimum supported versions,
Agent Manager installation/removal/Undo integration, or any Windows/WSL behavior.
Do not change or dual-write the Codex adapter path solely because the rolling
official documentation now describes `.agents/skills`.

## Pi: installed native loader

The installed `dist/core/skills.js` exports `loadSkills`. It was imported directly
with Node, passing a dedicated fixture `agentDir`, fixture CWD, `skillPaths: []`,
and `includeDefaults: true`. Each `skills` root had both a real directory and an
absolute directory symlink with different harmless fixture names.

Reproduction shape (pass the installed package directory and fixture root):

```sh
node --input-type=module - <installed-pi-package-directory> <fixture-root> <<'JS'
import { resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
const { loadSkills } = await import(pathToFileURL(resolve(process.argv[2], 'dist/core/skills.js')).href)
const root = resolve(process.argv[3])
const result = loadSkills({
  cwd: resolve(root, 'project'),
  agentDir: resolve(root, 'pi-profile'),
  skillPaths: [], includeDefaults: true,
})
console.log(result.skills.filter(s => s.name.startsWith('iog2-probe-')).map(s => s.name))
JS
```

Observed, exit 0, no fixture diagnostics:

```text
iog2-probe-global-copy
iog2-probe-global-link
iog2-probe-pi-copy
iog2-probe-pi-link
```

This is a native **low-level loader** probe, not the complete Pi resource loader
or CLI session. The full installed `core/package-manager.js` additionally handles
`.agents` paths, settings and project trust; these were inspected but not exercised
by this probe. In particular the low-level loader is insufficient evidence that
an untrusted project would be loaded by the CLI. No extension or model was run.

## Hermes and Claude limits

For Hermes, a dedicated `HERMES_HOME` with harmless Global/Project fixtures was
used for `hermes skills list`. It exceeded a 30-second subprocess deadline and
was terminated; no successful listing was obtained. The failure's root cause is
**unknown**. It is not evidence that the directories are unsupported. No update,
dependency installation, trust command, or user-profile mutation was requested.
The source and official-document findings remain C/document evidence, not R.

Claude Code's version and rolling official discovery/configuration rules were
checked, but no native skill-discovery session was run. Its discovery remains U.
Neither a fixture loader result nor an installed binary proves WSL support.

## Review and remaining acceptance

The current snapshot already implements three modes, Resync, scope journals,
source imports and several Undo workflows. This PR corrects descriptions of
those existing contracts. It does not resolve the three baseline UI failures,
add Hermes, add custom-root mapping, or claim #76's WSL acceptance.

The [matrix's real-environment record](issue76-skill-capability-matrix.md#required-real-environment-record)
defines the evidence needed before IOG2-8 / #76 can claim real WSL completion.
IOG2-6 can be reviewed independently while those platform records remain missing.

## Review precision corrections (2026-11-30)

The follow-up to `c42a431` rechecked the same product baseline and changed only
these five Markdown documents. It adds no new native Agent or WSL runtime claims:

- [`webui/server.go`](../../internal/webui/server.go) maps explicit
  `replaceConflicts` to `ConflictReplace + Force`; the existing Project API test
  confirms replacement of an unmanaged file after review and confirmation.
  Default refusal and that existing override are separate compatibility cases.
  New Global/Hermes paths must not silently inherit the override. IOG2-7/8 must
  test unmanaged files, directories and broken links in ordinary and forced
  requests, preserving targets where replacement has not been approved.
- [`doctor.go`](../../internal/diagnostic/doctor.go) enumerates existing paths
  and labels non-links unmanaged. [`RecordedMaterialization`](../../internal/operation/journal.go)
  returns ownership only for matching current after-state and fingerprints.
  IOG2-9 therefore needs read-only comparison against each scope's latest
  effective target records to distinguish missing, modified, replaced and
  unknown-baseline copies, while suppressing old records superseded by later
  removals/Undo. Historical evidence alone must not authorize cleanup or Undo.
- [`PreviewResync`](../../internal/lifecycle/resync.go) includes verified
  managed activations, including valid absolute library-version links without
  prior journal entries; copies need matching journal ownership and fingerprints.
  The confirmed conversion writes a scope journal. Web Resync Undo additionally
  requires that scope's latest operation still to be that Skill Resync and its
  recorded after-state still to match.
- Hermes has generic read-only unsupported-directory identification, with project
  CLI entry enumeration, despite lacking a managed lifecycle adapter. Resync and
  reference-migration Undo use scope journals; upstream Undo uses the separate
  [`upstream-skills.json` journal](../../internal/webconsole/upstream_journal.go).

The original Go/Web results above remain the original baseline run. This
documentation-only follow-up does not rerun those suites or native probes.
Follow-up checks passed: 63 local Markdown file targets, the five strict OpenSpec
validations listed above, `openspec doctor`, and `git diff --check`.

Additional review precision: the current ADR and implementation also admit
manually created valid absolute library links to Resync; retaining that eligibility
is a human decision, not a behavior change in this audit. IOG2-7 occupancy must use
normalized `(targetPath, scope)`, with version as the binding (same-version
idempotency and guarded different-version switch), and show management state per
target rather than inferring it from a source group's Managed label. IOG2-8 must
distinguish classified link-creation permission/privilege errors from failures at
other stages; only the former link-unavailable classification permits auto's copy
fallback. The matrix links the Unix and Windows classifiers as implementation evidence.
