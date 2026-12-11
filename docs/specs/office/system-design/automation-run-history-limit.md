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
deletes. The task service owns task deletion, including sessions, messages, and
worktree cleanup; pruning calls it through the existing `TaskDeleter` port and
does not reimplement it. The WebSocket gateway owns delivery and workspace
scoping of the pruned notification. The editor and run pages own presentation
and refresh.

Adjacent contracts used, not owned here:

- Run-recorded observer and `automation.run.created` in
  [run-recorded events](automation-run-recorded-events.md).
- Manual delete semantics in [automation runs](automation-runs.md).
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
- No index is added. Selection filters by `automation_id`, which existing run
  indexes serve, and each pass reads only one automation's runs.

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

- `events.AutomationRunsPruned = "automation.runs.pruned"` with data
  `workspace_id`, `automation_id`, and `deleted_count`, published once per
  pruning pass that deleted at least one run.
- `ws.ActionAutomationRunsPruned = "automation.runs.pruned"`, forwarded by a
  `SystemEventBroadcaster` subscription modelled on
  `subscribeAutomationRunCreated`: it copies only `workspace_id` and
  `automation_id`, drops an event without a workspace, and sends through
  `BroadcastToWorkspaceOrDrop`.

## Pruning

### Trigger

`NewService` composes the store's run-recorded observer: it keeps
`publishRunRecorded` and adds `requestRunHistoryPrune(automationID)`. The
observer fires after every committed run insert (`CreateRun`, retry admission,
retry failure follow-up, webhook receipt), so every recorded run, including
skipped ones, requests a pass (AC-002.1). Saving an automation requests nothing
(AC-002.2).

The observer is called on the recording caller's goroutine, often while the
caller holds `automationRunLock`. `requestRunHistoryPrune` therefore only marks
the automation ID pending in a mutex-guarded set and signals a buffered channel;
it never reads or writes the database (AC-002.8).

### Worker

`runHistoryPruner` is one goroutine started by `Components.Start` and joined by
`Components.Stop`, beside the webhook and managed-delivery workers. It drains
the pending set one automation at a time. A request that arrives while that
automation's pass runs re-marks it pending, so one more pass follows; requests
are coalesced, never queued per run. `Service.PruneRunHistory(ctx,
automationID)` is the synchronous pass the worker calls and the unit tests call
directly.

### One pass

1. Read the automation. Return when it is missing or `RunHistoryLimit == 0`
   (AC-002.9).
2. Select a page of up to 100 candidate runs with
   `Store.ListPrunableRuns(ctx, automationID, keep, limit)`:

   ```sql
   SELECT ar.* FROM (
     SELECT ar.*, ROW_NUMBER() OVER (ORDER BY ar.created_at DESC, ar.id DESC) AS rn
     FROM automation_runs ar WHERE ar.automation_id = ?
   ) ar
   LEFT JOIN tasks t ON t.id = ar.task_id
   WHERE ar.rn > ?
     AND NOT <openRunPredicateSQL>
     AND (ar.retry_group_id = '' OR ar.retry_state IN (<terminal retry states>))
     AND NOT EXISTS (SELECT 1 FROM task_sessions ts
                     WHERE ts.task_id = ar.task_id AND ts.state IN (?, ?))
   ORDER BY ar.created_at ASC, ar.id ASC
   LIMIT ?
   ```

   Ranking covers every run, open or not, so open runs occupy their place among
   the newest (AC-002.3). `openRunPredicateSQL` is the concurrency cap's
   definition, so pruning and the cap cannot disagree about an open run. The
   terminal retry states are those in `retryRunIsTerminal`. The session states
   come from `runWorktreeInUseArgs`. Oldest candidates go first.
3. For each candidate, call `pruneRun` under `automationRunLock(automationID)`,
   taken per run so firings are not blocked for the whole pass:
   1. Re-read the run. Skip it when it is gone, open, or no longer retry
      terminal.
   2. Resolve its task like `deleteRunTaskIfUnreferenced`: `run.TaskID`, or the
      committed retry operation's task.
   3. Re-check `Store.RunWorkspaceInUse(taskID)`. Skip the run when the task is
      live or held by a PR continuation.
   4. Delete the task when `deleteRunTaskForPrune` allows it, then delete the run
      with `Store.DeleteRun`.
4. Repeat from step 2 until a page returns no candidates, a page deletes no run,
   or the context is cancelled. Skipped runs stay for the next pass.
5. When at least one run was deleted, log the count at info and publish
   `automation.runs.pruned`.

### Task deletion rule

`deleteRunTaskForPrune` shares the reference checks of
`runTaskHasReferences`: another run of the automation, the continuation pointer,
or another automation keeps the task (AC-002.5). It differs from the manual path
in one origin rule: it deletes a task whose origin is
`TaskOriginAutomationRun` or `TaskOriginAutomationTask` (AC-002.4), and never a
task of another origin or an unknown task (AC-002.6).
`TaskWorkspaceAndAutomationOrigin` exposes only the hidden-origin boolean, so the
origin lookup adds a method returning the origin string; the manual delete keeps
its current hidden-only rule. Deletion goes through
`TaskDeleter.DeleteTask`, which maps to `DeleteTaskWithLifecycle` and removes
sessions, messages, and worktrees. `ErrTaskNotFound` counts as deleted.

The pass runs on a background context with no request identity, which every
other automation background path uses. `credentialRunOwnedByCaller` treats an
identity-less context as permitted, and task workspace authorization is skipped
for an unscoped caller.

## Failure and recovery

| Situation | Behavior | AC |
| --- | --- | --- |
| Task deletion returns an error other than not-found | Run row kept; warn log with `automation_id`, `run_id`, `task_id`, error; pass continues | 002.7 |
| Run went live between selection and delete | Re-checks skip it; reconsidered next pass | 002.3 |
| Candidate query fails | Warn log; pass ends; next recorded run retries | 002.7, 002.8 |
| Shutdown mid-pass | Context cancelled; the current run finishes or is untouched because the task is deleted before the run row and `DeleteRun` is one transaction | 002.11 |
| Task deleted but run row delete fails | Run row stays, task gone; next pass finds the task missing and deletes the row | 002.11 |
| Limit turned off during a pass | Each page re-reads the automation; the pass stops at the next page | 002.9 |
| Automation deleted during a pass | Read returns nil; pass stops | 002.6 |
| Nothing deleted | No event published | 002.10 |

A pass never returns an error to a firing: the worker logs and moves on.

## Refresh

`lib/ws/handlers/automation-runs.ts` handles `automation.runs.pruned` for the
active workspace and emits `{ workspace_id, automation_id }` on the existing
channel in `lib/automation-run-recorded.ts`. The channel listener type narrows
to those two fields, which is all that `useAutomationRunRecorded` reads. The
Automations page, the history page, and the sidebar then refresh through their
existing 300 ms debounce and request-order guards (AC-002.10).

## Frontend

- `lib/types/automation.ts`: `run_history_limit: number` on `Automation`.
- `automation-payload.ts`: form fields `runHistoryLimitEnabled: boolean` and
  `runHistoryLimit: number`; the payload sends `0` when disabled and the number
  otherwise. `automation-editor.tsx` derives both from the saved automation and
  defaults new automations to off with `50`.
- `automation-editor-groups.tsx`: `RunHistoryLimitField` renders after
  `MaxConcurrentRunsField` inside `RepeatRunsSection`, which adds both form keys
  to its dirty check. It uses the existing `Switch`, `Input type="number"`, and
  help-text styles, keeps 44 px targets on coarse pointers, and wraps its help
  text. An out-of-range or non-integer value shows an inline message and makes
  the editor's existing `canSave` false.
- New copy keys in `automations.json` for all supported locales.

## Security

Only callers allowed to update the automation can set the limit; create and
update keep their existing authorization. The pruned notification carries
identifiers and a count only, and reaches only clients scoped to the workspace.

## Observability

- Info log per pass that deleted runs: `automation_id`, `deleted`, `kept`
  (skipped candidates), `limit`.
- Warn log per failed task deletion or failed query.
- `automation.runs.pruned` event for clients.

## Testing

- Store tests on SQLite and PostgreSQL (`KANDEV_TEST_POSTGRES_DSN`): ranking,
  tiebreak, open-run exclusion, retry-pending exclusion, live-session exclusion,
  and that other automations' runs are never selected.
- Service tests: hidden and visible tasks deleted; referenced, continuation,
  PR-continuation, and foreign-automation tasks kept; non-automation task never
  deleted; task delete failure keeps the run and continues; limit `0` deletes
  nothing; saving deletes nothing; validation bounds; observer requests a pass
  without touching the database.
- Gateway test for the pruned notification payload and workspace scoping.
- Web tests for the field, payload mapping, validation, and the pruned handler.
- Playwright desktop and mobile flows in the plan.
