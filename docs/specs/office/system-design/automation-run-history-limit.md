---
status: draft
system: office
requirements:
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002
---

# Automation Run History Limit System Design

## Purpose and boundaries

This design maps
[automation run history limit](../requirements/automation-run-history-limit.md).
The automation service owns the setting, the pruning pass, and the run rows it
deletes. The task lifecycle owns idle admission, no-cascade task deletion, and
durable resource cleanup. Pruning uses that lifecycle, not the manual run
delete wrapper, which can stop a live task and suppress post-commit errors.
The WebSocket gateway owns notification delivery and workspace scoping. The
editor and run pages own presentation and refresh.

Adjacent contracts used, not owned here:

- Run-recorded observer and `automation.run.created` in
  [run-recorded events](automation-run-recorded-events.md).
- Manual delete semantics in [automation runs](automation-runs.md).
- Task resource cleanup keeps its existing lifecycle boundary:
  [separate task deletion from cleanup](../../../decisions/2026-10-19-separate-task-deletion-from-cleanup.md).
- The worktree reclaim of `run_retention.go`
  (`DefaultRunWorktreeRetention`, `PrunableRunTaskIDs`), which stays unchanged.
- Export DTO and key order in
  [YAML export part 4](automations-yaml-export-04.md) (AC-40).

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001` | [Data and contracts](#data-and-contracts), [Frontend](#frontend) |
| `REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002` | [Pruning](#pruning), [Failure and recovery](#failure-and-recovery), [Refresh](#refresh) |

## Data and contracts

### Persistence

- New column `automations.run_history_limit INTEGER NOT NULL DEFAULT 0`,
  added through the existing `ALTER TABLE automations ADD COLUMN` migration list
  in `internal/automation/store.go` and the fresh-install `CREATE TABLE`.
  `0` means off (AC-001.2: every existing row migrates to off).
- `automationColumns`, the update statement in `Store.UpdateAutomation`, the
  create insert, and the managed-schedule column list in
  `store_managed_schedules.go` carry the column.
- Use the existing `(automation_id, created_at, id)` history index. New
  durable state is limited to the policy epoch, firing work signal, and
  admission evidence described below; no second resource cleanup queue.

### Model and API

- `Automation.RunHistoryLimit int` with `json:"run_history_limit"`,
  `db:"run_history_limit"`.
- `CreateAutomationRequest.RunHistoryLimit int` (absent decodes to `0`) and
  `UpdateAutomationRequest.RunHistoryLimit *int` (absent keeps the saved value),
  matching the existing optional-update shape.
- Validation in the service, shared by create and update:
  `limit == 0 || 1 <= limit <= MaxRunHistoryLimit` with
  `MaxRunHistoryLimit = 10000`. Any other value returns a validation error
  before any write (AC-001.4).
- The settings catalog (`internal/settingscatalog/defaults.go`) declares
  `automation.run_history_limit` as a writable integer owned by automations, and
  `apps/web/lib/settings-discovery/contract.generated.json` is regenerated with
  `go run ./cmd/settings-catalog`.

### Export

`exportAutomation` gains `RunHistoryLimit int` tagged
`yaml:"run_history_limit,omitempty"`, declared directly after
`MaxConcurrentRuns`, so the key follows `max_concurrent_runs` and is omitted at
`0` (AC-001.8). The AC-22 field-disposition table in `export_ac22_test.go`
records `RunHistoryLimit` as exported. There is no import path to change.

### Events

- `events.AutomationRunsPruned = "automation.runs.pruned"` with
  `workspace_id` and `automation_id`. Notify after a committed deletion batch,
  before processing another batch; also flush completed deletions before a
  long task cleanup or exiting a pass. Do not wait for workspace teardown.
- `ws.ActionAutomationRunsPruned = "automation.runs.pruned"`, forwarded by a
  `SystemEventBroadcaster` subscription modelled on
  `subscribeAutomationRunCreated`: it copies only `workspace_id` and
  `automation_id`, drops an event without a workspace, and sends through
  `BroadcastToWorkspaceOrDrop`.

## Pruning

### Trigger and worker

The saved limit has an internal monotonically increasing policy epoch. A
value change increments it and clears outstanding requests for the old epoch
in the same transaction, including off → on → off → on. Unrelated edits do
not invalidate a pass.

Every insert path (`CreateRun`, retry admission, retry follow-up, plugin
webhook admission) uses the same transaction helper to signal pruning only
when the limit is enabled **in that transaction**. Under the automation row
fence, it advances one durable request generation per automation, bound to
that policy epoch. The post-commit run-recorded observer only wakes the
worker; it carries no authority to prune and may never derive it by loading
today's limit for yesterday's insert. Rollback produces no request. Saving
changes the epoch, not the request generation.

`Components.Start` owns one coalescing worker, joined by `Stop`. It reads
durable requests on wake and on restart, with a bounded periodic check for
missed wakes or requests committed by another backend. It does not scan
automations without outstanding requests. A bounded pass uses the generation
it read; acknowledgement compares that generation and cannot consume a later
one. A candidate failure is not an implicit new request. An interrupted pass
can resume under the same epoch. Serialize a pass per automation across
processes, using writer-side claim/lease ownership with token fencing at
deletion and acknowledgement; never hold a transaction open for the pass.
Use bounded claims renewed while owned and recover expired claims. Work other
pending automations between bounded pages.

### Candidate traversal and final admission

1. Select at most 100 excess rows in ascending `(created_at, id)` order after
   the pass cursor. Rank all history entries, including open and protected
   rows, newest first by the same composite key. Apply the cursor and candidate
   exclusions **after** ranking. Advance past every examined row, including a
   refused one, so even a page of only failures does not starve the next page.
   The next recorded run starts a new pass at the beginning.
2. Check eligibility on the writer at the destructive commit, not just at
   selection. In the short write transaction lock the automation row using the
   admission/update boundary, verify request ownership, policy epoch and
   `limit > 0`, and require at least N currently present newer rows.
   Serialize with manual history deletion. Recheck `openRunPredicateSQL`,
   terminal retry state, unresolved retry launches, and pending deliveries and
   outbox work. The group’s state and pending work, not the attempt's displayed
   status, determine whether an unresolved operation still needs that row.
   Unknown or unreadable state is not eligible.
3. Resolve the real associated task from the run binding or committed retry
   task-create operation. If external acceptance or the binding is ambiguous,
   keep the run until reconciliation resolves ownership. Under the task row
   barrier check both automation origins, exact workspace and task identity,
   and effective creator protection. A positively missing task may allow a
   row-only deletion; an error or scope mismatch does not.
4. Detect live or admitted task work separately from persistent references.
   Cover all sessions, queued/accepted work that can still launch, any other
   open run for the task, and the task lifecycle's authoritative admission
   state. Reference checks include bound runs, shared continuation pointers,
   PR continuations, task intents and committed or ambiguously accepted
   retry task-create operation IDs, across automations. An idle task with a
   retained reference results in row-only pruning, not task deletion; a
   running task causes both records to be kept. A known non-automation task
   is never deleted. If a surviving task derives its creator restriction
   from the pruned row, keep that row rather than weakening the restriction.
   Multiple ambiguous references or conflicting creators fail closed.

### Idle task deletion and recovery

- Add a retention-only admission option to the existing task delete lifecycle,
  without cascading to child tasks, bypassing dirty-workspace checks, or
  granting discard consent.
  Before external preflight or capture, conditionally reserve the existing
  prepared cleanup barrier under the task row lock, only for an idle task.
  A refused reservation does not authorize stopping a task. Pruning must skip
  the manual lifecycle's forced cancellation path; never stop a live run or
  finalize its session before commit to make it eligible.
- Serialize reservation and final commit with all task admission paths
  (new or existing sessions, prompt/queue admission, resume, launch recovery)
  and task-reference writers. Extend the existing shared row fence rather
  than adding a process-only lock. A writer must verify the live task and
  check the barrier in the same transaction that admits work or binds the
  reference. `managedSessionStateWriter` is the start/resume state-write
  boundary; `taskCleanupBarrierLocked` already protects session/worktree
  creation. Inventory the remaining writers, including retry and both
  continuation policies, with a path-specific regression for each family.
  If a writer wins first, revalidation sees its admission/reference. If
  retention wins first, the losing writer defers or returns the lifecycle's
  busy/not-found result without launching against the claimed task.
- Use the task deletion transaction (`deleteTaskWithVacatedStep`) to commit
  task/session removal together with qualified run deletion, dedup evidence
  and the already prepared cleanup operation. Wire a narrow internal
  transaction participant from backend assembly, not automation SQL in task
  service code. Acquire automation before task locks whenever both are
  needed; use the same order in run binding and continuation mutations.
  Keep the lock order compatible with the task repository's hierarchy and
  workflow-step locks; no path holding the task row may then acquire the
  automation row. Both SQLite writer serialization and PostgreSQL row
  locking must preserve the same result. Do not hold the admission mutex
  (or a DB transaction) during preflight, inventory capture, process exits,
  workspace cleanup, or event publication. Row-only deletion uses the same
  writer-side eligibility and access checks without reserving task cleanup.
- Before commit, aborting leaves both task and run intact, compensates
  lifecycle preparation, and releases only this operation's barrier. After
  commit, task history is gone and file teardown can be pending: the existing
  prepared resource cleanup reconciler recognizes the committed task deletion
  and starts/retries the durable job after restart. Never report a post-commit
  cleanup error as a rollback or wait for a new firing to recover it. The
  task-deleted event follows normal lifecycle semantics; the prune event follows
  the run commit. Publish failure does not roll back deletion; reconnect or
  foreground reads still return current history.

### Preserve admission evidence

Deleting a run must not become trigger replay. Before removing a nonempty
dedup key, store a minimal automation-owned receipt (automation ID and key
only), in the same transaction. Admission checks both the retained history
and these receipts; use the automation row fence from the check through the
admission write so concurrent PostgreSQL admissions cannot miss a receipt
that was installed while replacing a deleted row. Audit ordinary/retry
admission and the plugin's own webhook receipt path; do not treat a duplicate
skip without a key as the receipt. Receipts outlive pruned history and are not
exported. Explicit delete-all clears them atomically with the history reset;
deleting an individual retained run does not create one. Automation/workspace
deletion cascades receipts. Leave the accepted delivery ledger intact.

Store the first attempt's immutable dedup key on the retry group at group
creation, also for the empty key. Backfill existing groups from their first
attempt before enabling pruning; group supersession reads this identity,
not the history. Leave unresolved admission/retry operations in place.

## Failure and recovery

| Interruption | Result |
| --- | --- |
| Policy changes, newer run is manually removed, task/reference changes, or claim is lost before commit | Revalidate; no unauthorized delete and no irreversible teardown. |
| Dirty workspace, failed prepare, or task transaction rollback | Both rows remain; log and advance the cursor. Retry on new recorded work. |
| Restart after cleanup prepare but before task/run commit | Neither row is pruned. Existing cleanup recovery cancels abandoned preparation; only existing durable firing work can authorize a pass. |
| Restart after task/run commit, including cleanup activation failure | Both rows remain deleted. Existing cleanup-job recovery activates or resumes teardown. |
| Prune worker stopped, queue exhausted, or notifications unavailable | Durable request remains if interrupted; no fresh destructive pass is manufactured by startup. Clients recover via authoritative reads. |

## Refresh

`lib/ws/handlers/automation-runs.ts` handles `automation.runs.pruned` for the
active workspace and emits `{ workspace_id, automation_id }` on the existing
channel in `lib/automation-run-recorded.ts`. The channel listener type narrows
to those two fields, which is all that `useAutomationRunRecorded` reads. The
Automations page, history page, and sidebar continue to use their request-order
guards. Replace the unbounded trailing debounce with a 300 ms coalescing window
anchored to the first matching notification, not restarted by later events.
Continuous notifications therefore cannot defer the next request indefinitely.

## Frontend

- `lib/types/automation.ts`: `run_history_limit: number` on `Automation`.
- `automation-payload.ts`: derive the numeric API value from the enabled
  switch and raw input string, preserving invalid edits for inline validation.
  `automation-editor.tsx` loads the saved limit and defaults new automations to
  off with `50` as the initial enabled draft.
- `automation-editor-groups.tsx`: `RunHistoryLimitField` renders after
  `MaxConcurrentRunsField` inside `RepeatRunsSection`, which adds both form keys
  to its dirty check. It uses the existing `Switch`, `Input type="number"`, and
  help-text styles, keeps 44 px targets at phone widths or on coarse pointers,
  and wraps its help text. Use the existing settings editor's single scroll
  surface and save action on both viewports. Invalid input shows a localized
  inline message and makes the editor's existing `canSave` false.
- Localize all copy, especially the permanent deletion warning naming visible
  automation-created Kanban tasks. Keep the warning inline, not in a tooltip.

## Security

Only callers allowed to update the automation can set the limit. A regular,
unprotected run uses service-owned pruning authority scoped to that automation
and workspace. For creator-protected runs, persist the authenticated policy
setter's user ID on enabling/changing the setting; only that exact creator
with current delete authority may opt their protected rows in. Resolve and
authorize the current actor through the task lifecycle; a missing, synthetic
or revoked actor is not delegated authority. Recheck it at admission. A
credential-protected run whose task must survive stays when removing it would
change the task's effective protection. No creator IDs, dedup keys, task IDs,
or run IDs are sent in the workspace-only prune notification.

## Observability

- Info log per pass that deleted runs: `automation_id`, `deleted`, and `limit`.
- Warn log per failed task deletion or failed query.
- `automation.runs.pruned` event for clients.

## Testing

- SQLite and PostgreSQL: stable ranking/keyset, stale request and epoch races,
  disable/raise/manual-delete after selection, later-page progress after 100
  refusals, replay after dedup history removal, reset, and retry supersession.
- Lifecycle tests with barriers: each admission order (including resume and
  reference binding), stalled cleanup with concurrent firing, ambiguous or
  foreign-workspace bindings, idle PR and retry-ledger references, and a
  surviving credential-protected task with creator/non-creator access checks.
- Reopen the store at the prepare/commit/activation boundaries and verify both
  rows and actual cleanup handles. Assert cancellation before commit does not
  activate resource deletion and a failed activation recovers without a new
  firing.
- Gateway/workspace scoping, fake timers during sustained notifications, and
  Playwright proof that deletion refreshes both surfaces after the create
  refresh is already settled, as specified in the work orders.
