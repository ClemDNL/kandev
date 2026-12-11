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
- The worktree-only sweep keeps its ten-checkout policy. Its destructive
  boundary shares custody with history pruning for overlapping candidates.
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

### Upgrade and rollback boundary

The schema and deletion protocol require a coordinated cutover, even with
every limit off (`SELECT *` readers may not tolerate new run columns).
Before migration, take and verify a restorable pre-upgrade backup and
quiesce **all** old backends, pollers, and cleanup workers. Start one
compatible backend only after exclusive deployment ownership is established.
Use the existing coordinated-upgrade procedure in the operations guide. On
PostgreSQL, prevent old binaries from reconnecting to the upgraded database:
disable their deployment/restart path, terminate old connections and revoke
their login or rotate the access credential so only compatible deployments
receive the successor credential. A migration advisory lock alone cannot
exclude an already-running old writer that does not take it. On SQLite,
stop the old service and keep the migrated database in exclusive custody of
the replacement service; do not allow the old launcher to reopen it.

Do not use a rolling mixed-version cutover or share an upgraded database
with old binaries. Only compatible readers may drain retention cleanup
records; neither the managed-only decoder nor the old age-based reconciler is
compatible. Turning the limit off stops new claims but does not restore
pruned rows, replay evidence, or remove cleanup ownership. Roll back to a
binary that understands the schema/receipts/reservations, or restore the
verified matching **pre-upgrade** database and workspace data together before
starting an older binary. Document that restore can discard post-backup work.
Validate the procedure with a previous/current writer fixture: attempt legacy
admission and cleanup after the cutover, assert both fail before changing
state, then prove a compatible worker retains dedup and resumes cleanup.
For a compatible restore onto new storage, use the
[offline cleanup custody rebind](automation-run-history-task-cleanup.md#restoring-compatible-backups)
instead of weakening the live owner check.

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

   For an identified ordinary dispatch, the launch consumer must acquire an
   exact-run admission on the writer before task creation, continuation
   selection/mutation, or provider work. Authorize the still-dispatchable
   state and claim identity under the same automation row fence as pruning;
   never rely on `WithRetryRunLock`'s pre-lock lookup. A live or ambiguous
   dispatch claim protects the run until binding, terminal outcome, or
   reconciled cancellation. Do not retain SQL locks across launch I/O.
   Missing, terminal, or already-claimed IDs return a no-op before any
   side effects. Keep the legacy ID-less path distinct: identified dispatch
   failures update only their claimed exact run, never call `RecordRun`
   to manufacture a replacement or reenter the automation mutex.

   Persist ordinary dispatch ownership keyed by run ID, owner incarnation,
   attempt token, and the exact operation identity before external calls.
   Record preparation/bound task identity, queued start identity and
   acceptance evidence before transferring authority. A ceiling-deferred
   start hands off to the durable queued item with the exact run token;
   consuming that item can continue the claim once, not start a parallel
   dispatch. `ReconcileOpenRuns`, stop/cancel and launch settlement must
   respect this owner and use token-checked updates. Startup does not
   terminalize another live owner. Recovery after verified owner exit (or
   a provider-fenced takeover) resumes the same operation or settles a
   proven rejection. For unknown acceptance, keep the claim and dedup key
   pending until reconciliation, including when a displayed failure exists;
   never use an expired timer alone as proof that no task was created.

   Managed delivery uses a separate exact-run operation. Persist the original
   immutable destination and stable managed input occurrence ID before
   enqueue. `DispatchManagedAutomationRun` claims that operation under the
   same writer fence as pruning, then sends outside the lock. The managed
   host's durable input/operation ledger, not the run display status, owns
   delivery terminality. Look up by occurrence even if the acknowledgement
   or input ID response was lost. Reconcile unresolved operations regardless
   of run status; never redirect to a changed destination or discard unknown
   acceptance at the retry limit. Only proved terminal input or a definitive
   non-admission permits row-only pruning. Do not delete the managed
   conversation or its input ledger.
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
   Task-scoped PTY work is independent of agent state. Active or admitted
   shells, or unverifiable shell liveness, protect the task as well.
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

   Row-only pruning and manual history deletion must share this task/reference
   fence across automations. A manual keep-task decision made before run
   removal is not authoritative: recheck the other durable owners in the
   same short transaction that removes that reference. If that would leave a
   hidden task unowned, keep its run and reserve normal hidden-task cleanup
   under the fence. Release SQL locks before teardown; preserve ordinary
   manual error behavior and finish run removal only after the task lifecycle
   commits, or through its existing durable cleanup handoff. Do not create
   a gap with no discoverable run and no durable cleanup obligation. A manual
   removal that intentionally hands a visible task to its normal task lifecycle
   retains that behavior. Cover every manual path that removes a reference,
   including delete-all, and share the reservation checks with new bindings.

   Unscoped delete-all acquires a durable automation reset operation before
   **any** stop, teardown or other destructive side effect. In one writer
   transaction reauthorize retained runs and all receipts, persist the exact
   run cohort and its references under a unique reset token, and fence
   competing pruning, reset, new admission and new binding. A denied reset
   has no side effects. An in-flight launch remains owned until its stop or
   acceptance reconciles; the reset cannot cancel or remove an unrelated
   later task from a stale inventory. Later protected and unprotected
   firings defer without consuming their keys. Recheck task sharing when
   removing an owner. End the fence only after the authorized cohort
   and receipts are finalized or the operation safely aborts; committed
   cleanup is recoverable under the same token. Keep locks short and do not
   re-snapshot additional runs after preflight or hold SQL locks over I/O.

Task reservation, shared transaction, and cleanup recovery are specified in
[automation run history: task cleanup](automation-run-history-task-cleanup.md).

### Preserve admission evidence

Deleting a run must not become trigger replay. Before removing a nonempty
**history-backed** dedup key, store a minimal automation-owned receipt
(automation ID, key and existing protected creator ID, when present) in
the same transaction. The receipt identity includes the creator scope so
multiple distinct protections on a held key are preserved without replacing
or weakening one another. Admission checks both
the retained history and these receipts under the automation row fence from
check through insert. A duplicate skip without a key is not a receipt.
Receipts outlive pruned history, are not exported, and are cleared atomically
by explicit delete-all or automation/workspace deletion. Individual manual
run deletion does not create one.

The locked admission check returns a typed, definitive duplicate result when
either row or receipt already holds the history-backed key. Return the normal
duplicate outcome through `finishAdmissionWrite` on both ordinary and retry
admission; do not dispatch or report firing failure. Preserve the existing
skip audit semantics, ordered under the same automation fence so a concurrent
delete-all reset cannot be undone by late audit insertion. Audit remains
best-effort and failure to save it does not change the duplicate outcome.
Do not recover this outcome by re-reading an already-reset key. Advisory
`HasRunWithDedupKey` callers that check whether a key is held, including the
PR evaluator, must see receipts; exact-run lookups are unchanged. Keep the
database uniqueness guard for competing live rows.
A positive advisory read also takes the locked decision path before returning
duplicate or appending a skip. If explicit reset won since the read, re-evaluate
as a new admission; do not append an audit or key based on the old decision.
Use the same decision result for ordinary and retry admission.

The existing unscoped delete-all resets history-backed dedup on a nonempty
history. Keep the legacy `automation.runs.list` array unchanged. Extend its
existing opt-in `page` and per-automation retry-history envelopes with the
authorized boolean `can_reset_pruned_dedup` when history is globally empty
and receipt-only reset is available. Never expose receipt keys or counts.
The editor offers **Reset trigger deduplication** only in the empty **All**
view with a fresh true value. Confirm through the ordinary
destructive settings dialog/drawer, explaining that previously processed
deliveries may run again. This is separate from opting into retention.
Send dedicated WS action `automation.runs.reset_pruned_dedup`. Never encode
this as an option on delete-all and never fall back to delete-all: old
backends must reject the unknown action, including after a client reconnects
with a reset dialog open. The dedicated handler reauthorizes and rechecks
total history emptiness under the automation row fence. If a replacement run
has appeared, return a conflict and refresh; never delete it. Clear only
history-backed receipts, refresh the projection, and leave tasks,
continuations, queue state, or independent webhook receipts unchanged.
Both the dedicated reset and unscoped delete-all must check protected creators
from receipts under the same writer fence used for clearing them, enforcing the
existing creator restrictions as if the protected runs were still present.
The empty-history flag additionally requires reset authority over all receipts.
Reject a collaborator who lacks the required creator scope without changing
anything. Never expose the creator evidence through the run-list projection.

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

Both `ListRetryHistory` and `ListWorkspaceRetryHistory` page only groups
with retained attempts. Derive the scoped visible group IDs from retained
retry-run rows, with indexes on the run scope/group association as needed.
Use that same relation for page selection and high-water so empty terminal
groups do not consume slots or issue per-group reads. Keep tombstones needed
for replay even when not visible. Preserve the existing group ordering and
cursor encoding for retained groups.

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

Multi-backend retention uses a shared NATS transport for both scoped WS
invalidation and peer legacy-reclaim wakes; an in-process bus is valid only
for a standalone backend. Pin the deployment's transport identity and role
configuration for the shared database, validate actual common transport
connectivity before allowing retention or accepting a retention-participating
peer gateway, and refuse mismatched or unconfigured transport in that mode.
Each gateway must subscribe for fanout, not load-balance a single delivery.
Reconnect or transport recovery reloads the authoritative list. With
retention disabled, existing retry-only participation stays supported.

The automation editor's `RunsSection` also subscribes through
`useAutomationRuns` for its workspace and automation. Reuse the hook's
history mode, request-order and mutation-epoch checks. While manual delete
or another guarded read owns the run store, retain one invalidation and
refresh after it settles; never overwrite its optimistic reconciliation or
restore. Carry a pending invalidation in the per-automation store until the
matching read starts so unmount/remount during deletion does not lose it.
After successful individual deletion (including status-filtered deletion),
invalidate reset availability. When optimistic deletion empties the local
view, fetch the authoritative page envelope even if no notification arrived.
Run that read through the same scoped mutation/read guards. Keep reset
hidden until a successful current read establishes both global emptiness
and receipt availability; an error or replacement row cannot leave it
enabled from the previous snapshot.
If an empty status-filtered view still holds a non-All selection, retain a
usable **All** control on desktop and phone rather than unmounting navigation
with the last row. Reset remains hidden until the user actually switches to All.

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
  even on an unrelated save. Otherwise keep a distinct revision for the dirty
  draft and update the displayed server baseline separately. Advance the
  draft's revision only when the server acknowledged this editor's submitted
  policy and accepted that pair. If an unrelated acknowledgement carries a
  different revision, show the current policy, retain the in-flight draft,
  and mark it stale until a deliberate edit against the now-visible policy.
  Stale policy drafts are omitted from subsequent unrelated saves; never
  implicitly rebase them onto that acknowledgement. Apply the same rule to
  an explicit conflict response. Never retry a stale policy mutation.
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

The [implementation plan](../../../plans/automation-run-history-limit/plan.md)
maps acceptance criteria to focused store, lifecycle, transport, and browser
tests on the affected paths. Run deletion safety tests on both SQLite and
PostgreSQL; contested PostgreSQL cases require independent connections.
