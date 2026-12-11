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
- Return `run_history_policy_revision` with the saved automation. An update
  without the limit leaves the policy and actor untouched. A limit update,
  including explicit `0`, requires the last observed revision as
  `expected_run_history_policy_revision`. Compare under the automation row
  lock with the write; on mismatch return a typed conflict with the current
  policy and apply none of that request. Create does not require the revision.
- Validation in the service, shared by create and update:
  `limit == 0 || 1 <= limit <= MaxRunHistoryLimit` with
  `MaxRunHistoryLimit = 10000`. Any other value returns a validation error
  before any write (AC-001.4).
- `automation.update` maps the typed stale-policy error in
  `automationMutationError` to `ErrorCodeConflict`, with `details.kind =
  "run_history_policy_conflict"`, `details.run_history_limit`, and
  `details.run_history_policy_revision` from the authorized current policy.
  Leave unrelated conflict mappings untouched. Route malformed numeric or
  null values, and missing/invalid revision on explicit updates, to
  `ErrorCodeValidation`; absence of the limit means no policy mutation.
- The generic MCP `settings.update` patch does not expose this destructive
  policy. Omit the limit and its revision from writable discovery and reject
  them in generic changes (`settings_handlers.go`); this surface cannot carry
  the typed precondition. Automation-specific create/update remain supported.

### Export

Map the persisted setting in `buildExportAutomation`; the DTO declares it
immediately after `MaxConcurrentRuns` as `yaml:"run_history_limit,omitempty"`.
The single YAML and per-automation ZIP entries both use that mapping. Update
the AC-22 field disposition and AC-40 order. Do not export the policy revision
or actor, and do not add an import path.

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

The monotonically increasing policy epoch is the API policy revision.
A value change advances it in the automation update transaction; evidence
from older epochs stops qualifying, including off → on → off → on.
Unrelated edits do not invalidate a pass.

The committed run row is the durable request signal. In the **same insert
statement**, stamp nullable `prune_request_epoch` from the enabled policy
read under the existing automation admission boundary; off yields `NULL`.
Apply this to `CreateRun`, retry admission and follow-up, and plugin webhook
admission. No separate prune-state write, lease, or callback can fail or
block dispatch of the new run. Rollback leaves no evidence. The run-recorded
observer wakes the worker only after commit; its delivery is best-effort.
Never infer the recording epoch from today's policy after the insert.

If a manual per-run delete (including a status-filtered bulk deletion) would
remove an unconsumed signal for the current enabled epoch, move that signal
to one pending carry record per automation and epoch in the same delete
transaction under the automation row fence. The worker claims and clears
that record under the same fence as pending run rows. A later manual deletion
can recreate the carry after consumption; it cannot be overwritten by the
old claimant. An already claimed signal needs no transfer. Policy changes
invalidate stale carries; explicit delete-all clears all signals and carries
without transferring them. This preserves the firing across restart without
adding any worker bookkeeping to run admission.

`Components.Start` owns one coalescing worker, joined by `Stop`. Scan a
partial index of non-null request epochs and pending carry records, joined
to the current enabled revision, on wake, restart, or a missed-wake check. Only the
worker writes claim and consumer state. In a short transaction it selects a
bounded cohort of pending run IDs and binds them to an automation/epoch
claim with a durable cursor and an expiring ownership token. Claiming
acknowledges those exact signals in the same transaction, not a wall-clock
watermark: neither later commits nor equal timestamps can be swallowed.
An interrupted claim resumes under the same policy with a new token. An
explicit delete-all invalidates pending and in-flight work in the reset
transaction. A candidate failure is not a new request.

Authorize a delete and acknowledge pass completion only for the current
claim owner; renew bounded leases and rotate pending automations between
bounded pages. Do not remove outside-cohort pending signal rows in a pass
until a claim consumes them; a subsequent claim starts from the oldest
candidate with a fresh cursor. No transaction spans a pass or teardown.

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
   state. `WAITING_FOR_INPUT` alone is not protection: check the durable
   current turn, the pending-interaction query used by `ListPendingInteractions`,
   and answers accepted for delivery but not yet handled. A completed parked
   turn without outstanding work is idle; a later user turn with a live
   interaction protects the task regardless of the originating run's status.
   Across automations, inspect other bound runs, shared continuation pointers,
   PR continuations, task intents and retry operations. A committed operation
   or intent counts as a cleanup owner only if linked to a different surviving
   run discoverable by `ListRunTaskIDs`. The candidate's own records are not
   foreign references. Detached terminal records are not owners; unresolved
   accepted or ambiguous records (even detached ones) protect the candidate
   until reconciliation. An idle task with a
   retained reference results in row-only pruning, not task deletion; a
   running task causes both records to be kept. Preserve its authority at the
   same locked snapshot: compare effective creator access and the owner set
   used by `GetAutomationMCPBinding` before and after the delete. Also retain
   any row used as the surviving task's exact automation-run binding (including
   `MetaKeyAutomationRunID` used for recovery and terminal credentials), and
   the row selected by `ProtectedRunForTask` for prompt/exec authorization.
   Never assume same creator means same credential snapshot; this feature
   does not rewrite task metadata or credential selection. Keep the row if
   it is an authority dependency or if the owner set changes. A PR pointer
   alone does not provide an MCP binding today. Never promote an ambiguous
   binding to a grant. Unreadable or conflicting ownership fails closed.
   In the prune transaction retire candidate-owned terminal operation records
   before their terminal intents when no replay or recovery still needs them;
   preserve separate launch/receipt tombstones and pending work. If a necessary
   terminal tombstone is detached, it remains a replay guard, not a task owner.
   Never rely on a terminal record that becomes `run_id = NULL` as the retained
   task's only cleanup reference. Test that the final real owner still routes
   to task cleanup after row-only pruning.
   Shared-thread and per-PR continuation pointers are replaceable and protect
   the task from deletion, but do not count as its only lasting cleanup owner.
   Row-only pruning needs another surviving run with a discoverable binding
   to this task, directly or through that run's operation. Otherwise keep the
   candidate until the reference goes away and the task becomes eligible for
   full deletion. Pointer replacement must not orphan the previous task.

### Idle task deletion and recovery

- Use a retention-specific prepare path at the task lifecycle boundary, not the
  ordinary cascade prepare mutations. Preparation may persist the durable
  reservation, a read-only resource inventory, and the token-owned usage
  preservation state below. Do not reparent children, transfer workspace
  ownership, release group membership, remove dependencies, cancel runs,
  finalize sessions, or delete workspace bytes before commit.
  Treat tasks with surviving children, shared environments/group owners, or an
  incoming blocker edge from any extant task as nonexclusive. In particular,
  pruning cannot release a failed blocker on another task. Row-only pruning
  requires both unchanged authority and another durable owner for subsequent
  task cleanup. Revalidate under the task fence. For an eligible leaf, stage
  removal of outbound links, group membership and vacancy in the joint
  transaction. No incoming blockers of surviving tasks are removed. Defer
  normal task change notifications until commit. Use existing workspace
  preflight without discard consent.
- Treat any task-scoped canvas lifecycle row, including a draft or an active
  release, as a nonexclusive resource that prevents retention from deleting
  the task. Recheck `canvas_lifecycle_metadata.task_id` under the task fence.
  Workspace-scoped canvases with only `origin_task_id` do not participate and
  must remain unchanged. Do not call destructive canvas deletion before the
  joint commit or assume the resource cleanup job handles canvases.
  Task-scoped creation and installation must take that same task-row fence
  and validate the task and reservation in the transaction that admits
  canvas metadata/authority. A concurrent admission that wins protects the
  task; one that loses cannot persist a canvas for a missing/reserved task.
  Follow the existing canvas admission lock before taking the task row; the
  prune transaction does not take a canvas lifecycle lock or perform canvas
  mutations. Use same-database writer admission, not a read-replica check.
- Use a typed **retention** reservation in the prepared cleanup job, not a
  `managed_delete` marker or an ordinary age-cancelled preparation. It carries
  task identity, run ID and the owning prune claim token. Treat reserve and
  complete inventory as two uncommitted phases; tag them as committed only
  inside the successful joint delete. The idle check and reservation share the
  transaction and task row fence. The start/resume barrier must recognize
  this reservation as well as existing kinds; never stop a live task.
  The worker keeps the owning claim alive through preparation. Reconciliation
  bypasses the generic age-based cancel for retention. Under the same task
  row fence, cancel only a still-uncommitted reservation whose claim was
  released or is expired; use the exact token for cancellation, renewal and
  final commit. A takeover must retire the old reservation before claiming
  the task with a fresh token. Check both ownership and expiration again at
  commit; a stalled old worker cannot revive its reservation, commit deletion,
  or touch the new cleanup job. Recovery never cancels a currently owned
  reservation just because another backend started.
- Reservation is reciprocal with ordinary delete (including Keep Files),
  archive, cascade, and archive/workspace reclaim. Before changing ownership
  or consent, normal producers must reject/defer a live retention reservation,
  and retention must refuse any foreign prepared or active cleanup, under the
  same task-row lock. Check the actual lifecycle entry and all underlying
  reservation writers. `resource_cleanup.go` activation, cancel, restore and
  snapshot CAS paths must recognize retention: only the committed phase can
  activate; only the exact owner can prepare or cancel while uncommitted (or
  token-fenced expiry reconciliation can cancel). Generic callers cannot
  overwrite consent, activate an uncommitted job, cancel or revive it.
  This fence does not depend on Usage History being enabled.
- Serialize reservation and final commit with all task admission paths
  (new or existing sessions, prompt/queue admission, resume, launch recovery)
  and task-reference writers. Extend the existing shared row fence rather
  than adding a process-only lock. A writer must verify the live task and
  check the barrier in the same transaction that admits work or binds the
  reference. `managedSessionStateWriter` is the start/resume state-write
  boundary; `taskCleanupBarrierLocked` already protects session/worktree
  creation. Inventory remaining writers, including retry and both continuation
  policies, with a path-specific regression for each family. For dependency
  insertion, both `CreateTaskBlocker` and `ReplaceTaskBlockers` must acquire
  both endpoint task row fences in canonical task-ID order and validate live
  endpoints in that transaction; SQLite must reserve its writer first. A
  committed edge protects the candidate; a late edge is rejected rather than
  dangling. `task_blockers` has no task FK, so a preflight read is insufficient.
  If a writer wins first, revalidation sees its admission/reference. If
  retention wins first, the losing writer defers or returns the lifecycle's
  busy/not-found result without launching against the claimed task.
- Use the task deletion transaction (`deleteTaskWithVacatedStep`) to commit
  task/session removal together with qualified run deletion, dedup evidence
  and the committed cleanup marker. Wire a narrow internal transaction
  participant from backend assembly, not automation SQL in task service code.
  On PostgreSQL keep the task lifecycle's normal hierarchy/step/task order:
  the task participant obtains the task row before attempting the automation
  row, as the existing retry identity trigger does at session/turn insert.
  Attempt the automation row lock with `FOR UPDATE NOWAIT` when already
  inside that boundary; contention rolls back/skips the prune candidate,
  never the foreground admission. Taskless pruning needs only the automation
  row. No retention path holds the automation row while waiting for any
  task/hierarchy/session/turn lock: take all needed lifecycle locks first,
  and acquire no further contended locks after the automation lock. Where a
  new binding-side barrier check is needed inside an existing automation-first
  writer, do not introduce a blocking task acquire; enter the task fence
  first, or defer a busy binding using its existing retry outcome. SQLite
  reserves the writer before first read. No admission mutex or transaction
  spans preflight, inventory capture, process exits, teardown or publication.
  Row-only deletion uses the same writer eligibility and access checks
  without reserving task cleanup.
- Aborting before commit leaves both rows, hierarchy, dependencies and
  workspace ownership unchanged and releases only this operation's barrier.
  After commit, task history is gone and file teardown can be pending: the
  existing resource cleanup worker starts or retries the explicitly committed
  job after restart. Never activate a reserved/prepared retention job merely
  because the task is missing. Never report post-commit failure as rollback.
  The task-deleted event follows normal lifecycle semantics; the prune event follows
  the run commit. Publish failure does not roll back deletion; reconnect or
  foreground reads still return current history.

### Preserve retained usage

The retention path must not use the unowned `PreserveTaskUsage` /
`ReleaseTaskUsage` pair. With Usage History enabled, reserve first and use
the existing usage capture/cursor mechanism with ownership by the same
retention operation and claim token. Extend the preservation fence with that
ownership, matching task incarnation as well. Serialize with ordinary task
deletion and refuse a different owner's fence; do not overwrite or release
it. Each copying page, ready transition, abort, and completion must verify the
exact token under the task/usage fence. Usage projections keep their existing
idempotent keys; copied records are accounted once, not duplicated on retry.

Release a retention fence and its cursors on abort or abandoned-reservation
recovery only when the exact token still owns the uncommitted reservation,
under the same task-row boundary; release both parts atomically before an old
task becomes admissible. A successor copies any usage since the old fence's
release using fresh high-water marks; old pages and releases cannot touch the
successor. At the joint commit, validate the ready fence and detach retained
usage links with `CompleteTaskUsageTx` using the matching owner, before the
task row is removed. Do not detach on abort. No retention usage fence is
necessary when Usage History is disabled, but always reconcile existing
fences despite a flag change. If it becomes enabled before commit, require
completed preservation or abort the attempt without deleting either row.

### Preserve admission evidence

Deleting a run must not become trigger replay. Before removing a nonempty
**history-backed** dedup key, store a minimal automation-owned receipt
(automation ID and key only), in the same transaction. Admission checks both
the retained history and these receipts under the automation row fence from
check through insert. A duplicate skip without a key is not a receipt.
Receipts outlive pruned history, are not exported, and are cleared atomically
by explicit delete-all or automation/workspace deletion. Individual manual
run deletion does not create one.

Plugin webhooks dedup separately by binding and body digest in their durable
webhook ledger with a seven-day expiry. The run's generated plugin receipt ID
is not a history-backed identity: do not copy it to prune receipts. Neither
pruning nor delete-all clears or extends the plugin ledger. Within or after
its TTL, a repeated body follows exactly the current plugin policy.

`MaxReviewRequestGeneration` allocates from the union of retained keys and
prune receipts; keep the existing PR-prefix parsing and pending-reservation
handling. Receipt reset matches the existing history reset. A reopened PR or
recreated trigger can allocate a higher generation without reopening the old
key for replay.

Retry-group matching first reads its retained first attempt, as today.
Only when **automatic pruning** removes that attempt, capture its key
(including the legitimate empty key) as the group's pruned-first-attempt
fallback under the automation row fence in the prune transaction. Use `NULL`
for no fallback. When a retained first attempt is deleted manually, do not
populate this field; a missing attempt with no prune fallback still matches
the old empty key. Do not backfill from live rows and do not repopulate on
manual deletion. Leave unresolved admission/retry operations in place.

## Failure and recovery

| Interruption | Result |
| --- | --- |
| Policy changes, newer run is manually removed, task/reference changes, or claim is lost before commit | Revalidate; no unauthorized delete and no irreversible teardown. |
| Dirty workspace, failed prepare, or task transaction rollback | Both rows remain; log and advance the cursor. Retry on new recorded work. |
| Restart after reservation or inventory capture, before commit | Both rows and all prior ownership remain. Recover by cancelling only an expired/abandoned token, never a live foreign owner. |
| Restart after joint commit, including cleanup activation failure | Both rows remain deleted. Reconcile the explicitly committed marker and resume teardown. |
| Prune worker stopped, queue exhausted, or notifications unavailable | Durable request remains if interrupted; no fresh destructive pass is manufactured by startup. Clients recover via authoritative reads. |

## Refresh

`lib/ws/handlers/automation-runs.ts` handles `automation.runs.pruned` for the
active workspace and emits `{ workspace_id, automation_id }` on the existing
channel in `lib/automation-run-recorded.ts`. The channel listener type narrows
to those two fields, which is all that `useAutomationRunRecorded` reads. Use
a 300 ms coalescing window anchored to the first matching notification, not
restarted by later events. Keep request-order guards in the Automations page,
history page, and sidebar.

The automation editor's `RunsSection` also subscribes through
`useAutomationRuns` for its workspace and automation. Reuse the hook's
history mode, request-order and mutation-epoch checks. While manual delete
or another guarded read owns the run store, retain one invalidation and
refresh after it settles; never overwrite its optimistic reconciliation or
restore. Carry a pending invalidation in the per-automation store until the
matching read starts so unmount/remount during deletion does not lose it.

## Frontend

- `lib/types/automation.ts`: `run_history_limit: number` on `Automation`.
- `automation-payload.ts`: derive the numeric API value from the enabled
  switch and raw input string, preserving invalid edits for inline validation.
  `automation-editor.tsx` loads the saved limit and defaults new automations to
  off with `50` as the initial enabled draft.
  Carry its baseline policy revision at submit time. On update, omit both
  policy fields if the limit did not change; explicit disable is a changed
  value of `0`. Three-way reconcile the complete switch/count pair:
  if live controls still equal the submitted pair, update them to the
  accepted server pair as well as updating the saved baseline and revision,
  even on an unrelated save. Otherwise update the baseline/revision but keep
  the deliberate in-flight edit. On conflict, show the current server policy
  beside the unsaved draft and require an explicit new policy edit before
  resubmitting policy fields; never turn a stale attempted value into an
  implicit write on the next unrelated save.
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
- Distinguish an idle completed parked turn from a later live turn, pending
  user interaction or accepted answer awaiting delivery. Race creation and
  replacement of an incoming blocker edge against pruning in both orders;
  assert dependency admission is unchanged and no late edge dangles.
- PostgreSQL on independent connections: real retry session/turn triggers
  competing with an excess candidate for the same task, in both acquisition
  orders. No deadlock and no foreground transaction aborted by pruning.
- Stop/reopen at reserved and captured phases; simulate takeover of an
  expired lease and a second backend starting beside a live owner. Old tokens
  must not change the successor job; shared tasks and user data remain intact.
- Reopen the store at the prepare/commit/activation boundaries and verify both
  rows and actual cleanup handles. Assert cancellation before commit does not
  activate resource deletion and a failed activation recovers without a new
  firing.
- Stop after usage fence reserve and after usage is ready. Restart; verify
  fences release for a surviving task, old owners cannot affect takeover, and
  new usage writes succeed. On commit verify usage is retained exactly once.
  Compare manual first-attempt deletion (limit off) against automatic pruning,
  then match retries for both nonempty and empty first-attempt keys.
- Gateway/workspace scoping, fake timers during sustained notifications, and
  Playwright proof that deletion refreshes both surfaces after the create
  refresh is already settled, as specified in the work orders.
