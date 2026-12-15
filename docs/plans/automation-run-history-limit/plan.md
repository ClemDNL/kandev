---
created: 2026-12-09
status: draft
requirements:
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002
system_design:
  - ../../specs/office/system-design/automation-run-history-limit.md
  - ../../specs/office/system-design/automation-run-history-task-cleanup.md
  - ../../specs/office/system-design/automation-run-history-admission.md
  - ../../specs/office/system-design/automation-run-history-worktree-removal.md
  - ../../specs/office/system-design/automation-run-history-events.md
  - ../../specs/office/system-design/automation-run-history-legacy-worktrees.md
  - ../../specs/office/system-design/automation-run-history-protected-branches.md
legacy_specs: []
---

# Implementation Plan: Automation Run History Limit

## Overview

Add an opt-in, per-automation limit on the number of runs kept. When a run is
recorded, a background pass deletes the automation's older finished runs with
their tasks, transcripts, and workspaces.

Order: the persisted setting and API contract land first because pruning and the
editor both read it. Pruning (backend) and the editor (frontend) follow in
parallel on disjoint files. Browser E2E and public documentation close the
package once both halves exist.

## Scope

### In scope

- `automations.run_history_limit`, revision-checked automation API updates,
  and YAML export.
- Durable firing requests for pruning, idle-only task deletion through the
  task lifecycle, trigger dedup and retry identity preservation, recoverable
  cleanup, and the `automation.runs.pruned` notification.
- **Limit run history** switch and **Runs to keep** field in **Repeat runs**,
  payload mapping, validation, localized copy, and refresh on the pruned
  notification.
- Desktop and mobile Playwright coverage and the public automation guide.
- Manual deletion protocol and UI changes, with the limit on or off: the
  versioned reset with its preview and stale-confirmation rejection,
  pending/recovery status, corrected confirmation copy, and webhook `503`
  responses while a reset is busy.

### Out of scope

- Time-based retention, scheduled or on-save pruning, confirmation dialogs,
  workspace defaults, YAML import, and branch deletion (pruning writes no
  refs, so automation branches accumulate; public docs state this).
- Changes to the ten-checkout worktree-only policy; overlapping removals
  use the shared custody and idle checks.
- Changes to manual **task disposition**: manual deletion keeps deleting only
  hidden run tasks, with the limit on or off.

## Technical approach

### Contract (Task 01)

- `internal/automation/store.go`: `run_history_limit INTEGER NOT NULL DEFAULT 0`
  in the fresh `CREATE TABLE`, a `migrateRunHistoryLimitSQL` entry in the
  `ALTER TABLE` list, `automationColumns`, the create insert, and
  `Store.UpdateAutomation`. `store_managed_schedules.go` column list.
- `internal/automation/models.go`: limit and policy revision projections,
  create/update fields and `MaxRunHistoryLimit = 10000`. Require the observed
  revision for explicit updates. An omitted limit leaves the saved policy intact.
- Service create/update validation beside the existing
  `reuse_thread requires max_concurrent_runs = 1` check in `service.go`.
- `buildExportAutomation` maps the persisted limit into `exportAutomation`.
  Test both export formats and update the order/omission contract and AC-22
  disposition for the limit and internal policy fields.
- Generic MCP `settings.update` continues to reject policy fields; only the
  automation-specific API accepts the limit and its revision precondition.

### Pruning (Task 02)

- `internal/automation`: include the request epoch in each eligible run
  insert and write claim state only on the worker. Use the existing
  run-recorded observer as a wake signal. Page with a stable cursor;
  recheck claim, authority, policy, rank and eligibility at commit.
- `internal/task` and `internal/backendapp`: route idle-only, no-cascade
  pruning through the existing durable cleanup preparation and task deletion
  transaction. Fence start/resume, queued interactions, blockers and other
  task references. Commit task and run removal together; reuse cleanup job
  recovery and bind the usage preservation cursor to the same claim.
  Do not hold the admission lock across slow work.
- Check task ownership/reference state across bound rows, retry operations,
  shared tasks and PR continuations. Preserve existing credential privacy and
  delete authority. Store minimal dedup receipts and the group's fallback
  identity for automatically pruned first attempts only.
- `internal/events/types.go`, `pkg/websocket/actions.go`, and
  `internal/gateway/websocket/automation_notifications.go`: emit and forward
  the scoped prune notification after committed deletions without waiting for
  resource cleanup.

### Editor and refresh (Task 03)

- `lib/types/automation.ts`: expose the limit and policy revision; narrow the
  run-recorded channel listener type to `{ workspace_id, automation_id }`.
- `components/automations/automation-payload.ts` and `automation-editor.tsx`:
  `runHistoryLimitEnabled`, `runHistoryLimit`, defaults, a revision-checked
  payload for changed policies only, conflict handling and `canSave`.
- `components/automations/automation-editor-groups.tsx`: `RunHistoryLimitField`
  after `MaxConcurrentRunsField`; dirty keys added to `RepeatRunsSection`.
- `lib/ws/handlers/automation-runs.ts`: workspace-scoped prune handler; update
  the shared refresh hook to coalesce from the first event without starvation.
- `src/locales/*/automations.json`: switch label, field label, help text,
  validation message in every supported locale.

## ASCII UI preview

Desktop, automation editor, **Repeat runs** card, limit on (AC-001.1, .3, .5):

```text
Repeat runs                                                  [changed]
How runs share tasks and how many may run at once.
+--------------------------------------------------------------------+
| Task for each run   ( New task each run )( One shared task )( ... )|
| Each firing creates its own task.                                  |
|                                                                    |
| Max concurrent runs                                        [  1  ] |
|                                                                    |
| Limit run history                                          [ (o) ] |
| Runs to keep                                               [ 50  ] |
| New runs permanently delete older eligible runs and their tasks,    |
| including visible Kanban tasks, transcripts, and workspace files.  |
+--------------------------------------------------------------------+
```

Desktop, limit off (AC-001.1, .2): the **Runs to keep** field and help text are
absent.

```text
| Max concurrent runs                                        [  1  ] |
| Limit run history                                          [ ( ) ] |
+--------------------------------------------------------------------+
```

Desktop, invalid value (AC-001.4): inline message under the field; **Save
changes** is disabled with the editor's existing reason.

```text
| Runs to keep                                               [ 0   ] |
| ! Enter a whole number from 1 to 10,000.                           |
```

Phone (AC-001.7): same order inside the single-column card; the switch row and
input keep 44 px targets; help text wraps below the input.

```text
+------------------------------+
| Max concurrent runs  [  1  ] |
|                              |
| Limit run history    [ (o) ] |
|                              |
| Runs to keep         [ 50  ] |
| New runs permanently delete  |
| older eligible runs and      |
| their tasks, including       |
| visible Kanban tasks,        |
| transcripts, and workspaces. |
+------------------------------+
```

Empty Recent Runs **All** view with receipts (AC-002.12):

```text
Recent Runs      All
No runs yet
[ Reset trigger deduplication ]
```

On desktop use the existing confirmation dialog. On phone keep the empty
state in the same scroll surface, with a 44 px action opening the settings
confirmation drawer. Cancel leaves dedup untouched.

## Tests

| Acceptance criteria | Evidence |
| --- | --- |
| 001.2, 001.4, 001.6 | `internal/automation/run_history_limit_test.go`: `TestRunHistoryLimit_DefaultsOffAndPersists`, `TestRunHistoryLimit_RejectsOutOfRange` |
| 001.2 | `internal/automation/run_history_limit_test.go`: `TestRunHistoryLimit_MigrationDefaultsExistingRowsOff` |
| 001.8 | Export integration test seeded through the store; assert enabled/off and key order in single YAML and each ZIP entry |
| 002.1–.3, .7, .9 | `TestPruneRunHistory` and `TestListPrunableRuns`: newest N, epoch/rank changes, all insert paths, sole-signal handoff/restart, activity exclusions, keyset progress |
| 002.3–.8 | `TestAutomationRetention`: session and PTY admission races, pending interactions, blockers/canvases, cleanup producer exclusion, exact credential bindings and lasting cleanup owner |
| 002.10 | `TestAutomationRunsPrunedNotification`; WS workspace scoping; sustained burst and `use-automation-runs-delete.test.ts` invalidation through manual deletes |
| 002.11 | `TestAutomationRetention`: restart, compatible custody rebind, real SSH stop/removal safety, legacy reclaim overlap and late cleanup recovery |
| 002.12 | `TestPruneRunHistory`: receipt-backed duplicate races for both admission paths, empty-All reset, plugin TTL, retry identity; desktop and phone reset flows |
| 001.6, 002.2 | `automation-editor-save.test.ts` and desktop Playwright: two baselines, repeated unrelated saves, conflict and divergent in-flight edit without rebasing |
| 001.1, 001.3, 001.4, 001.5, 001.6 | `automation-editor-groups.test.tsx`, `automation-payload.test.ts` |

## E2E tests

| Flow | AC | File | Project |
| --- | --- | --- | --- |
| Turn the limit on, save, reload, see 50 and help text; invalid value blocks save | 001.1, 001.3, 001.4, 001.5, 001.6 | `e2e/tests/automations-run-history-limit.spec.ts` | `chromium` |
| Limit 2, seed runs; on both history pages and Recent Runs observe the create refresh before releasing pruning, then verify removal without reload | 002.1, 002.10 | `e2e/tests/automations-run-history-limit.spec.ts` | `chromium` |
| Phone: configure and save the limit; verify the visible-Kanban warning, 44 px targets, and wrapping | 001.5, 001.7 | `e2e/tests/mobile-automations-run-history-limit.spec.ts` | `mobile-chrome` |

## Work orders

- [x] [Task 01: Run history limit setting](task-01-run-history-limit-setting.md)
- [ ] [Task 02: Prune excess runs](task-02-prune-excess-runs.md)
- [ ] [Task 03: Editor field and pruned refresh](task-03-editor-field-and-refresh.md)
- [ ] [Task 04: E2E and public docs](task-04-e2e-and-docs.md)

Dependency order: 01, then 02 and 03 (parallel-safe), then 04.

## Verification results

Task 01 passed. See the [work order results](task-01-run-history-limit-setting.md#results),
including the extended timeout needed by store conformance.

## Risks

- A run whose task deletion is refused (for example a workspace the task
  service will not delete without discard consent) stays above the limit and is
  retried on every recorded run, logging a warning each time.
- Visible Kanban tasks the user still uses are deleted once their run ages out,
  unless a session is starting or running. The help text is the only warning,
  by user decision.
- The first recorded run after enabling a low limit on a long history deletes
  many tasks in one background pass; the pass is per run and cancellable, but
  task deletion is the slow step.
- Out-of-band host or SSH writes made after the final destructive check can
  be lost; the guarantee covers Kandev-managed writers only (maintainer
  decision, issue #5804). Public docs state this.
- Automations on Docker, Kubernetes, Sprites or plugin executors keep
  excess runs whose tasks own data-bearing resources; each pass logs them.
- The storeconformance upgrade fixtures may need the new column; run the
  conformance suite in Task 01.
