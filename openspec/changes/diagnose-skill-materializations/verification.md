# IOG2-9 verification and #76 acceptance evidence

## Baseline and scope

Isolated clone of `origin/main` at `980d2022dcae42bc179bc7aadc2f2b89d37ffc5d`. PR #78 (`5b030fd`) was read as design evidence only; its documents are not included. No DirectoryBrowser, Hermes adapter, Memory or user checkout changes are included.

The implementation extends existing Doctor and delegates cleanup to existing lifecycle removal, operation locking, batch recovery and scope journals. It does not run Skills, install dependencies, fetch sources, infer usage, or assign publisher trust.

## Operator behavior

```sh
agent-manager doctor --project /absolute/project --json
agent-manager doctor --global --json
agent-manager doctor --global --cleanup /absolute/home/.codex/skills/example
# Review the printed destination and recovery guidance, then explicitly confirm:
agent-manager doctor --global --cleanup /absolute/home/.codex/skills/example --yes
agent-manager undo --global
# Review the Undo plan, then add --yes to confirm.
```

Project cleanup accepts `--project /absolute/project` instead of `--global`. Cleanup requires an exact absolute supported placement, and refuses ambiguous, unmanaged, absent, changed, replaced, unsupported or stale targets. Unknown copies are not compared to library content to invent ownership. Managed copy findings require existing journal materialization fingerprints and matching after-state snapshots. The latest effective after-state per destination wins; tombstones, forks and Undo prevent historical false positives.

In Web, Diagnostics shows Project and Global findings; without a registered project it shows Global findings. Removal is a separate preview and confirmation. Existing session/origin protections and plan expiry remain in force. Project removal can be undone in Operations or CLI; **Global removal Undo uses CLI `undo --global`**. Web Resync Undo remains limited to Resync. The preview explains this existing client limitation rather than suggesting Resync can undo cleanup.

## Automated evidence

| Behavior | Evidence |
|---|---|
| Global/Project healthy, missing, edited, replaced by file/link, baseline-free copies | `internal/diagnostic/materialization_test.go: TestDoctorCopyEvidence` |
| Latest effective record, unrelated later operation, fork, remove, Undo of activation/removal | Same test, real scope journals and lifecycle operations |
| Exact preview; declined, changed/journal-stale/expired refusal; source retention and same-scope Undo | `TestDoctorCleanupConfirmationStaleFailureAndUndo` |
| Unmanaged file/directory/dangling link, out-of-scope destination and wrong scope journal | `TestDoctorCleanupRejectsWrongJournalAndUnmanagedTargets` |
| Batch preflight failure preserves target; committed journal-sync failure reports applied state and remains undoable | `TestDoctorCleanupConfirmationStaleFailureAndUndo` |
| HTTP Global copy evidence/removal with Project journal untouched | `internal/webconsole/diagnostic_cleanup_test.go: TestDoctorGlobalCopyCleanupAndScopeUndo` |
| Global diagnostics/removal without a project | `TestDoctorGlobalWithoutRegisteredProject` |
| HTTP edited/identically replaced destination, expiration, forged scope/force refusal | `TestDoctorCleanupRejectsStaleAndCrossScopeRequests` |
| New endpoints retain authentication and origin checks | `TestDoctorGlobalRoutesRequireSessionAndOrigin` |
| CLI Global diagnosis, preview without confirmation, confirmed removal, Global Undo | `internal/cli/doctor_cleanup_test.go: TestDoctorGlobalCleanupPreviewConfirmationAndUndo` |
| Web evidence, unknown copy without removal, explicit confirmation, English/Chinese, with/without project | `web/src/DoctorCleanup.test.tsx` |

Existing reconciliation, Git guidance, lifecycle rollback/recovery, adapters and project journal validation remain covered by the full Go suite. The changed legacy Doctor API test now requires `management: unknown` for a directory without a copy baseline while retaining its stable `doctor.unmanaged_resource` code.

## Original GitHub #76 AC, item by item

1. **Evidence-based inventory/gap list:** PR #78 supplies the four-Agent matrix; this change supplies the diagnostic increment and regression mapping above. PR #78 is not assumed merged. No second diagnostic domain or recommendation system is introduced.
2. **Four Agents in WSL:** not verified here. No Linux, Windows, WSL filesystem, `/mnt/c`, cross-boundary or real-Agent discovery claim is made. Hermes implementation/native acceptance belongs to IOG2-8 / PR #80, which is still an incomplete draft.
3. **Local import → chosen version/Agent/scope → guarded activation and Web/file agreement:** existing import/installation tests are retained. This slice adds Global/Project diagnostic/file-state agreement and guarded removal; it does not complete the Web installation/version selection gaps assigned to IOG2-7 or supply a real-Agent activation session.
4. **Unmanaged/conflicting/broken links and failure safety, reversible operations:** this slice reports evidence and preserves unknown/unmanaged targets, refuses forged/stale cleanup, tests pre-publication failure and post-commit failure state, and validates scope Undo. Existing lifecycle rollback and recovery are reused. Global removal's Web Undo UI is not implemented; CLI scope Undo is explicitly documented. Native permission/failure acceptance remains unverified.
5. **Project recommendations retain evidence/context:** recommendation code is unchanged; its Go tests remain part of the suite. This slice does not substitute diagnostics for recommendation facts or claim new recommendation/native evidence.
6. **Core, adapters, file failures and Web tests; actual results/limits:** full Go and Web commands, OpenSpec validation, embedded build and baseline comparison are recorded below. Native and WSL coverage remains missing. These offline checks do not close #76.

## Limits and review

- The existing ownership contract uses journal snapshots and fingerprints, not persisted inode identity. A byte-identical same-type replacement before a scan cannot be distinguished from the recorded state. Cleanup additionally pins the observed object and ancestors between preview and confirmation, and tests identical replacement in that interval. No stronger OS isolation or atomic snapshot claim is made.
- Missing/modified copies remain manual-only; historical evidence never authorizes deleting their current contents. Cleanup also needs a lifecycle-supported, recoverable removal plan; historical-only or relocated-source evidence may produce guidance without an action.
- A browser screenshot was attempted against an isolated local fixture, but browser attachment failed with: “Browser attachment requires a network policy. Update the Codex desktop app to the latest version and retry.” The temporary server was stopped; no real-browser layout/keyboard validation or screenshot is claimed.
- No independent reviewer tool was available. The author performed a separate whole-change review; human review is required before merge. No automatic merge, release, issue closure or four-Agent acceptance is requested.
- The first baseline Web run had 5 failures; the additional `removes a batch preview when selection changes` and `retains a blocked preview returned with a string error after stale batch apply` failures did not recur on a separate pristine-main rerun. That first run included a very long elapsed interval; its cause is not established. Both the independent rerun and final implementation suite have the same 3 known failures below.

## Command results

Environment: macOS arm64, Go 1.27.4, Node 22.22.3, OpenSpec 1.10.0.

- `openspec validate diagnose-skill-materializations --strict --no-interactive`: valid.
- `openspec doctor --json`: healthy, no findings.
- Pristine-main Web rerun: `npm test -- --maxWorkers=1`, **46 passed / 3 failed**.
- Implementation Web suite: **48 passed / 3 failed** (the two new scoped/locale tests pass).
- The same failing tests in both suites: `shows marker evidence and handles SubAgents without compatibility agents`, `previews installation for one or more selected Skills with explicit targets`, `bootstraps the token, reads a Skill, previews its installation, and confirms through the local API`.
- `npm run build`: TypeScript and Vite build pass; output is rebuilt in `internal/webconsole/ui`.

- `go test ./...`: passes on the final Go tree and rebuilt embedded assets.
- `go build -o /dev/null ./cmd/agent-manager`: passes.
- Independent `npm exec vite -- build --config vite.config.ts --outDir dist --emptyOutDir`: its three files match `internal/webconsole/ui` byte for byte.
- `git diff --check`: passes.

The English/Chinese cleanup tests were observed failing before their missing UI/locale behavior was fixed. CLI Global flags, HTTP Global inventory and no-project routes were also observed failing before implementation. Review follow-ups cover expired plans after lock acquisition and correct unknown-baseline guidance. The final full Web run retains only the three named baseline failures.
