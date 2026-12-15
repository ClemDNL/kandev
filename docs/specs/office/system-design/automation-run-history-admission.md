---
status: draft
system: office
requirements:
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002
---

# Automation Run History: Dispatch and Reset Admission

## Purpose and boundaries

This companion to [automation run history limit](automation-run-history-limit.md)
owns the ordering of ordinary publication, managed delivery, and manual
unscoped reset against pruning. It does not own retention policy or physical
task cleanup. Existing retry-specific operation and launch ownership remains
in force.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002` | Ordinary publication and launch; Plugin webhook dispatch; Managed delivery settlement; Unscoped reset; Protected prune authorization; Parent deletion |

## Ordinary publication and launch

Insert the admitted ordinary run with its pending-publish ownership in the
same transaction. This record identifies the exact run, publisher incarnation,
handoff token, and the existing trigger/dedup identity. Do not store raw
webhook payload or initial input: preserve existing redaction/projection.
The publisher offers the same run and handoff token using the current
execution transport. `ReconcileOpenRuns` does not use its generic unbound-run
fallback on a pending handoff, even before a consumer exists.

The writer fence changes `pending_publish` to a single exact-run dispatch
claim before any task creation, continuation selection/mutation, or provider
work; do not rely on `WithRetryRunLock`'s pre-lock lookup. Missing, terminal,
wrong-token, or already-consumed deliveries have no side effects. Keep the
ID-less legacy path separate: identified failures update the exact run only,
never create a replacement via `RecordRun` or reenter the automation mutex.

A live publisher renews its ownership through handoff. Recovery may fence
a lost publisher with a token-checked writer transition against consumption.
If no consumer has ever been admitted, the winning recovery transition can
re-offer the same occurrence only when the existing safe persisted inputs
are sufficient. Otherwise settle proven non-launch and apply existing
webhook retry semantics for a proven taskless failure. A stale event carrying
the invalidated token cannot launch. If the consumer won, keep the exact
launch claim, never infer non-launch or release the key because the publisher
or its transport disappeared.

For a consumed claim, retain owner incarnation, attempt token, exact
operation identity, and preparation/task, queued start and acceptance
identities. Ceiling deferral hands off the same claim to the exact durable
queue item; consuming it can continue once. Startup reconciliation,
stop/cancel, provider settlement and queue completion use token-checked
updates. Resume an accepted/ambiguous operation only after previous-owner
fencing and authoritative reconciliation. Preserve its dedup key while
acceptance is unknown. A timeout alone is not proof of no side effect. Do not
hold SQL locks across launch I/O.

The old `releaseStaleFailedWebhookDedupKeys` repair runs only as a recorded
pre-protocol migration, not on store opening. Before marking migration
complete, release only proved legacy taskless non-launches; an old failed
managed occurrence without a receipt is not proved absent. After migration,
no schema repair, startup reconciliation or steady-state terminal writer
(`MarkRunTerminal` included) may clear a webhook key from `failed` plus
empty `task_id` alone. Only the exact token-checked proven non-launch
transition can clear it under the automation row fence, and only before any
accepted operation. A proven legacy taskless non-launch keeps its historic
redelivery behavior. Unknown acceptance stays deduplicated.

### Plugin webhook dispatch

Plugin deliveries do not keep a second, unfenced claim. Under the writer
fence, the receipt's `dispatch → processing` transition and consumption of
the common exact-run claim commit in one transaction. The receipt records
the same owner incarnation and attempt token. Completion
(`CompletePluginWebhookRun`) compares that token and exact run.
`recoverWebhookClaims` no longer fails every `processing` receipt on
startup: it settles only receipts whose owner incarnation is proven gone
under the ordinary claim's owner-liveness rule. A live peer's claim
continues. A dead owner's indeterminate claim is marked failed without
repeating task creation, as today. The body-digest receipt and its
seven-day TTL stay independent.

## Managed delivery settlement

Before enqueue, persist an exact-run claim and the immutable original managed
destination and stable input occurrence ID. The host pins the selected
session and queue incarnation with its durable admission of that occurrence.
`DispatchManagedAutomationRun` sends outside the writer fence. Pruning and
startup reconciliation consult host-owned, status-only settlement evidence
keyed by original destination/installation, occurrence, and original queue
incarnation. This is a private host path, not a bypass for plugin reads. The
host retains terminal identity long enough to settle outstanding occurrences
across session replacement, reinstall, approval revocation, or detachment.
If the acknowledgement was lost, resolve its original admitted incarnation
from the host ledger; never consult the replacement queue to infer absence.

Reconcile pending operations even if the run displays Failed or the enqueue
retry limit was reached. Unknown or evicted evidence cannot prove absence.
Only definitive non-admission under the original identity or a proven
terminal input permits row-only pruning. Never redirect, launch a replacement
input, or delete the conversation or its input ledger during settlement.

An empty host lookup is not a negative acknowledgement. For an abandoned,
cancelled or exhausted occurrence, the private host settlement path can
**settle or close** that exact original destination/installation and occurrence.
Take the same writer fence as managed input admission. If it finds no accepted
operation, durably close the occurrence before returning definitive
non-admission; every subsequent admission must reject that closure, even
from an old in-flight sender. If admission won, return its existing input
identity and pinned queue incarnation without closing it, then use terminal
settlement evidence. Keep the closure as a replay guard independent of
prunable history. Passive status queries do not close a dispatchable
occurrence. No provider permission or conversation state is changed by
settling a receipt.

## Unscoped reset

Writer-side admission happens before cancellation, teardown, or other
destructive effects. In one transaction check creator authority across both
runs and receipts; persist the authorized exact run cohort, task and launch
references, reset operation ID and owner token. A denied reset does not stop
anything. Fence new admission/binding, prune claims, and competing resets.
Previously admitted operations can settle under their exact enrolled identities
and record the resulting task reference for this cohort, never an unrelated
run. Do not add runs to the frozen cohort after admission.

Manual resets keep today's task disposition, with or without a limit: they
delete only hidden automation-run tasks, like `DeleteAllRuns` and per-run
delete, and remove run rows while visible automation-created tasks and
their workspaces survive. Only automatic pruning deletes tasks of both
origins.

Single-run deletion, including each per-run call of a status-filtered
delete-all, is admitted on the writer before any stop, retry cancellation
or teardown. Under the automation row lock it checks the reset gate and
prune claims and passes the writer-side authorization in
[Protected prune authorization](#protected-prune-authorization), then
records a durable delete claim for the run with an
operation ID, owner token and the exact effects it will issue. A held reset
gate, or a prune claim on that run, returns retryable busy with no effects.
Recording a delete claim advances the history revision. Reset admission
returns retryable busy while any delete claim of the automation is
unsettled, and rechecks the confirmed revision before its first effect.
The claim settles in the transaction that removes the run row or records a
refusal. Restart recovery by owner token completes the recorded effects, or
releases a claim that issued none. Pruning skips a run with an unsettled
delete claim. A per-row, filtered item or group request from the new
client carries a client logical operation ID bound to its claim; the
per-row control looks unchanged but uses this path. The unkeyed
one-shot `automation.run.delete` stays for older callers and is not safe
to retry. After an uncertain reply the editor reads
that operation's state rather than resending; an unknown ID is resolved
with a scoped `not_admitted` tombstone under the writer fence, as for the
unscoped reset, and a destructive request is never resent as a new claim.
Every durable destructive claim, single-run or group, ends in an immutable
terminal `partial` result when any effect committed or was authoritatively
confirmed (a stop, a retry or outbox revocation, or a teardown) and a later
step then meets a definitive refusal, even if no run row was removed. Only
a definitive refusal before any effect is a no-effect outcome. The result
lists exactly which
effects completed. Once every issued effect is resolved it releases the
claim's gate; refused and unattempted rows keep their dedup keys and
ownership. Replay with the same logical ID returns that result and
repeats nothing.

A per-run call of an Attempts-view filtered delete carries an
`attempt_only` scope. The ordinary per-run delete cancels the whole retry
group (`cancelRetryGroupForDelete`, `RevokeRetryAdmissions`), so under this
scope the writer refuses without effects when deletion would change another
attempt, a launch, the group generation or an outbox entry. Per-row delete
keeps its existing group-wide behavior.

A retry-timeline filtered delete sends one group-scoped request per shown
retry group, carrying the frozen attempt IDs and the group generation from
the filtered preview below; a shown row without a retry group gets an exact
per-run request. The writer admits a group request once, under the
automation fence and before any stop: a group whose current attempts or
generation differ is rejected as stale with no effects. The request also
carries the selecting run ID, the selected status, the group generation
and the preview's frozen `{run_id, status_revision}` vector for every
attempt in the group. Missing, duplicate, extra or mismatched entries are
rejected, and the claim compares that whole vector at the same linearization point,
so a sibling whose task, session or launch target changed rejects the
claim before any stop, revocation or teardown. Otherwise it
records a group delete claim that keeps new attempts and launch admission
out of that group until the claim settles, so group-wide cancellation acts
only on the confirmed attempts.

Opening a status-filtered delete dialog calls `automation.runs.reset_preview`
with purpose `filtered`, the view and the exact displayed run IDs. After
authorizing them, one writer-consistent snapshot evaluates each ID with the
same eligibility predicate the writer uses at admission. Filter membership
uses one canonical status-filter predicate shared by preview and
admission: Running matches both projected Triggered and Task Created rows,
and every other filter token matches its documented projection. In Attempts, an
attempt whose deletion would need any group, generation, launch or outbox
change is skipped, including a sole scheduled retry or several displayed
attempts of one live group, and the dialog points to timeline group
deletion. For timeline groups the snapshot also returns the full attempt
IDs and generation, and skips a group unless the frozen loaded attempt set
covers every attempt of the group; the dialog reports it as skipped, so a
filtered delete never reaches an attempt outside the loaded window. It
also returns the
selected status and each selecting row's status projection version,
including task-derived archive and cancel state. The dialog shows those
counts and freezes the snapshot. Each destructive request carries the
selected status and the version of its selecting row. The writer
revalidates them before any effect; a row that left the
filter, even with unchanged IDs and generation, is rejected as stale. For a
timeline group it validates the matching row, then allows the confirmed
other-status siblings.

That revalidation and the delete-claim insert are one linearization point.
Each run carries a `status_revision`. It covers both the displayed status
and the effect target (task, session, turn, launch or delivery identity).
Every writer of any input of the displayed status (`runObservedStatusSQL`)
or of that target identity bumps it in its own transaction:
run terminal writers (`MarkRunTerminal`, `MarkRunTerminalByBinding`), retry
promotion and cancellation (`retry_claim.go`, retry controls), plugin
receipt failure (`plugin_webhook_worker.go`), task archive, cancellation
and deletion (`task.go`), session deletion (`session.go`),
primary-session switches (`session_primary.go`), ordinary binding and
adoption (`Store.BindRun`, which sets `task_id` and `task_created`),
scoped and ordinary unarchive (`task.go`), managed delivery and
observation settlement (`UpdateManagedRunDelivery`,
`UpdateManagedRunObservation`), pre-bind task publication (`BindRunTask`)
and retry launch reservation (`reserveRetryLaunchTuple`), and every writer of the
primary session's state, which decides Cancelled: state and CAS updates
(`session.go`), terminal transitions through `managed_deletion_session.go`
and bulk stop and resume. Task- and session-side writers bump it after
their task row, as today, in the task-then-run order. The claim transaction
compares the request's version with `status_revision` and inserts the
claim with a conditional update on that row, taking it `FOR UPDATE
NOWAIT`; a mismatch is stale, contention returns retryable busy, and no SQL
lock is held across teardown.

Stop Run, Disable and their cancellation writers take the same writer
admission: `StopRun`'s retry stop request and run stopper call, and the
webhook receipt cancellation and bulk stop and retry cancellation of both
disable paths (`service.go`): the dedicated `DisableAutomation` action and
an update with `enabled: false`. Both run one writer-side sequence: validate
every update precondition, including the policy revision, then commit the
disabled state together with the exact cancellation obligations it permits
before any ledger change or I/O. A rejected update records no obligation
and issues no stop or receipt change. While a reset or delete claim owns an
enrolled run, a new stop on it returns retryable busy, and disabling leaves
cancellation of enrolled runs to the owning claim. A stop or disable
cancellation admitted first is recorded as a durable cancellation
operation; reset and delete admission enroll it by identity and wait for
its settlement before their own teardown, so each run receives one
effective cancellation and no retry or plugin ledger change happens
outside an owner token.

Every stop a claim issues is exact. It carries the task, session, turn,
execution generation and operation token into the lifecycle stop, and is
consumed at the same admission boundary as a new turn, queue or resume
(`task_operations.go`), not after a separate pre-check
(`event_handlers_automation.go`). If the target turn has settled or a
successor turn holds the session, the stop does nothing and the claim
records no effect for that run; it never falls through to a session-wide
stop.

Hidden-task teardown is exact in the same way. For single and group
deletes and the versioned reset, the claim takes the task's teardown
reservation at the task admission boundary for its enrolled work, either
before any successor can be admitted or atomically at teardown after
revalidation. If newer work won, teardown is refused: the task-wide
cancellation in `DeleteTaskTree` (`cancelDeleteRuns`) never runs for a
stale target, the run stays as the cleanup owner, and the claim reports a
no-effect refusal or `partial` according to its earlier effects.

An authenticated, valid HTTP webhook that reaches a busy reset gate receives
the same retryable 503 with `Retry-After`, regardless of whether it would be
filtered, duplicate, or new. Serialize that decision with audit recording
and admission. Decide reset-busy before returning any filter or dedup
disposition; no skipped row or key is consumed while closed. Outside reset,
keep the existing uniform 200: a filtered skip must be durably recorded
before acknowledging it. Manual Run reports a typed conflict. Schedule and
provider pollers defer without advancing the occurrence past the gate;
already accepted plugin deliveries remain in their durable queue for retry.
For the plugin worker, reset-busy is a non-attempt: check the gate under the
writer fence before `reserveWebhookAttempt` spends budget, and reschedule
`next_attempt_at` with bounded backoff without incrementing
`attempt_count`, changing state, or dropping the payload or occurrence.
A dispatch already admitted into the frozen reset cohort follows the cohort
rules below.
Receipt-only reset keeps its separate empty-history precondition.

GitHub App push and completed check-run deliveries are acknowledged by a
different ingress and are not poller-backed. Before marking the verified
delivery processed, use an execution-side admission sink (not a best-effort
bus publish) to retain normalized occurrences for all matching automations,
with original workspace, event/trigger cohort, delivery ID and existing
dedup identity. Use the existing normalized push/check-run projection; do
not persist raw request bodies. Atomically persist the frozen delivery cohort
and its occurrence rows before a worker can consume any. Make this commit
idempotent by delivery and automation/occurrence. After commit, retrying the
same delivery reuses the admitted cohort without rematching. If intake is
incomplete, report a retryable failure rather than marking it processed.
Keep bus notification separate from execution-side intake and never dispatch
the same durable occurrence through both paths.

Drain normalized occurrences on the execution-capable side after commit and
on restart. A reset-busy result leaves its per-automation entry pending
without changing keys or blocking another automation's entry. A completed
admission consumes that entry atomically with the run or a definitive
duplicate, no-match, or documented terminal outcome; recovery must not
replay an already admitted execution even when the run itself was pruned.
Recheck existing GitHub installation/workspace authorization at dispatch
without re-matching an acknowledged delivery to a different cohort.

Scope intake and its receipt to the authenticated GitHub App registration
and delivery ID. Commit an intake marker even for a definitively empty
cohort. A concurrent `received` claim, without committed intake, is not
successful duplicate evidence. An overlapping request must observe the
committed marker or return a retryable failure; only the current owner token
may commit intake or complete its ingress status. On owner death, allow
authorized redelivery to recover, and expose failures for explicit GitHub
redelivery; do not assume GitHub retries failed deliveries automatically.

Freeze the exact matched trigger IDs and revisions. At the automation writer
admission boundary revalidate those IDs, enabled state, workspace and captured
revisions. Disabled, removed or changed members settle obsolete without
rematching to replacement triggers. Preserve any other still-valid original
match and its existing execution and dedup semantics.
The automation row lock is reciprocal: trigger creation, update, disable,
replacement and deletion take that same writer fence before touching trigger
rows. Pin one lock order (automation row, then trigger rows); the worker
holds it through revision validation and atomic consumption/admission.
Include direct store and provider-managed writers; a process-local service
mutex or an unlocked store write is not sufficient.

Linked PR merge is also an edge, not repeatable polling state. In the
transaction that records the task-linked merged transition, persist the
normalized per-task/PR occurrence and matching automation/trigger revision
cohort before advancing the observation or retiring the watch. Reuse the
existing merge dedup identity and authorization/loop guards. Route execution
through the durable occurrence drain, not a second subscriber on the
best-effort post-commit event. Restart and reset deferral retain the occurrence;
an unchanged PR need not publish another transition to execute it.

Reset phases are `admitted`, `executing`, and `finalized`. While executing,
persist the outcome for each exact cancellation and task cleanup, or reconcile
it against its durable operation and resource-cleanup record before trying
again. Unresolved provider acceptance keeps the fence. Recheck task sharing
under the reference fence at each removal. The owner token covers state writes
and the provider operation identity; do not transfer the claim while an old
owner can still issue non-idempotent effects. On request cancellation or
restart, recover by the original token and cohort, independent of future
firings. Before effects, an owned operation may safely abort after draining
admitted work; after any irreversible effect, resume/reconcile instead of
unfencing an incomplete reset. Do not hold SQL locks across I/O.

A definitive refusal of a later task deletion after an earlier effect
committed is not an unknown outcome. Once every issued effect has settled,
finalize the reset as terminal `partial`, even when the committed effects
were only stops or revocations and zero rows were deleted. The `partial`
final transaction reconciles only proven completed effects: rows already
deleted stay deleted, refused and unattempted rows keep their dedup keys,
authority and cleanup references, and receipts are cleared only if that
clear itself committed, as the result records. Persist that result and
reopen admission in one transaction. Only genuinely unknown provider outcomes keep the gate
fenced. A replayed logical ID returns the stored `partial` result and
repeats no deletion.

The `succeeded` final transaction removes only the admitted cohort and
authorized receipts, settles the reset operation, and releases the gate
together.
The new client uses the versioned unscoped `automation.runs.reset_history`
action with a logical operation ID and the opaque history revision shown at
confirmation. The revision is never taken from a list page or merged
timeline. Opening either reset dialog calls a dedicated, purpose-scoped
`automation.runs.reset_preview` read, which first authorizes that reset for
the caller and discloses nothing otherwise. For `history` it returns, from one
writer-consistent snapshot under the automation row fence, the
whole-automation revision and run count; the dialog shows that count. That
snapshot is the confirmed cohort: a run recorded before the preview is
included, and any later run membership, receipt cohort or delete
ownership/continuation change advances the revision and rejects the
operation before effects. For `receipts` it requires global emptiness and
returns the receipt revision, with no counts. The dialog freezes purpose,
scope and revision at open. A later accepted refresh disables confirm and
requires reopening only when it shows a change to the confirmed scope:
run membership, or an attempt or group entering or leaving it. An
unchanged poll, such as a scheduled-retry poll, leaves confirm enabled. A
refresh never updates the frozen revision; the writer's revision check
stays authoritative for unseen changes.
Check the revision under that fence before first admission. Bind the logical ID to
automation, workspace, caller, purpose, and confirmed revision. Preserve it
through uncertain replies and reuse it with a new transport correlation ID.
Reauthorize retrieval and return the existing outcome, never capture a new
cohort under a replayed ID. Keep the terminal acknowledgement until deletion of its
automation, so expiry does not turn a replay into a new delete. A new
logical ID requires a fresh confirmation. Unknown action on an older backend
fails closed; no automatic fallback to `automation.runs.delete_all`.
Existing unkeyed callers retain one-shot delete-all behavior, not safe retry:
on uncertain delivery, read fresh history and obtain explicit confirmation
before a new destructive request. The receipt-only reset remains distinct.
When ownership is ambiguous, block competing mutation until reconciliation
rather than reporting false success.

The versioned action returns `{operation_id, state}` with `pending` distinct
from terminal `succeeded`, `partial` or `aborted` (safe error details). On
`partial` some effects already happened, even if no run was deleted, so the
editor shows an error toast
and marks the list stale. It never restores the pre-delete snapshot and
never treats its optimistic clear as authoritative. A scoped invalidation
stays pending until an authoritative history read is accepted, with bounded
retry and no second reset. Until then destructive controls and the
receipt-only reset stay disabled. A status read
cannot start another reset. If the ID is unknown after an uncertain send,
resolve by recording a scoped `not_admitted` tombstone under the same writer
fence, or returning the already-admitted operation if it won. The tombstone
rejects a late original frame; no cleanup starts during this resolution.
After `not_admitted` or a stale revision conflict, refresh and require a new
explicit confirmation. The editor holds its mutation slot through bounded
status polling. On timeout/disconnect retain the ID and unresolved state,
then resume the same read on reconnect or remount. At any terminal result,
`succeeded` or `partial`, mark the scoped list invalid, keep destructive
controls and the receipt reset unavailable, and retry authoritative reads
with bounded backoff while the scope is shown; release the slot only when
a post-result read applies, and never reset again. Do not rely on run
events to show completion.

## Protected prune authorization

Persisting the policy setter's ID proves who enabled the limit, not that
they still have delete authority. The joint prune commit is the
authorization linearization point. The setter's decision can come from
direct membership, workspace ownership or unit-inherited reach, so locking
one membership row is not enough. Use a single durable `access_generation`
row. Every writer that can change a resolved workspace access decision
takes it `FOR UPDATE` and bumps it in its own transaction. That covers
`UpsertWorkspaceMember`, `RemoveWorkspaceMember`, `unit_members` changes in
`orgunit/store.go`, workspace unit placement and ownership changes; inventory
every other input of `service_access.go`. As its last lock, the prune
transaction takes the row `FOR SHARE NOWAIT` (SQLite: inside the reserved
writer), resolves the full decision with the same rule as the ordinary
check, and defers on contention. A revocation that commits first prevents
deletion, including for the matching creator. One that waits observes the
committed prune. Rows that need no protected authority are unaffected.

Manual resets and single-run deletion use the same fence. First admission
of the versioned history reset, of the receipt-only reset, of the legacy
unkeyed delete-all and of each single-run delete (including a
status-filtered delete-all item) re-resolves the exact run or cohort, its
workspace and the caller's current access and creator authority on
the writer, before any delete claim is persisted. Take the automation row,
then `access_generation` `FOR SHARE
NOWAIT` as the last lock, and hold it through the durable claim or the
receipt-reset commit. Contention returns a retryable busy result without
any effect. The earlier service-level access check stays, but it never
authorizes a destructive claim on its own. A claim admitted before a
revocation may still reconcile and resume after restart; a request
admitted after it persists no claim and starts nothing.

Explicit retention policy writes use the same fence, because enabling the
limit authorizes later unattended deletion. An update or create that
changes `run_history_limit` re-resolves the caller's current workspace
update authorization on the writer: take the automation row, then
`access_generation` `FOR SHARE NOWAIT`, and hold it through the policy,
actor and revision commit. Authority is resolved before any policy
conflict details are returned. A revocation that commits first makes the
write fail with no change; a policy committed before the revocation stays
valid for unprotected rows.

A policy-only update (the narrow request with only `run_history_limit` and
its expected revision) changes only the limit, the policy actor and the
revision. It enforces current access and legacy-reservation checks but does
not re-resolve untouched execution configuration, such as a managed
destination (`service.go`), so a manager can always save Off after a
destination is detached or revoked. Mixed saves keep their existing
execution validation.

## Parent deletion

Ordinary automation deletion, managed-schedule deletion and workspace
deletion must take the same durable lifecycle gate before any stop, cleanup
or cascade. Acquire under the automation writer fence; workspace deletion
first fences creation/admission for the workspace and enrolls existing
automations in stable ID order before teardown. Fence new trigger and task
bindings except exact settlement belonging to already enrolled claims.

An admitted reset cannot lose its cohort to parent deletion: defer deletion
until reset settles, or first finish the authorized reset under its original
operation. For ordinary or managed claims, settle or durably transfer each
remaining task/cleanup obligation before removing its run or automation.
Unknown provider/host acceptance blocks deletion until authoritative
settlement; for managed input use the original occurrence and closure
boundary above, not the current conversation. Preserve the existing
durable task cleanup and authorization scope through actual teardown.
Apply the final token check to every parent-delete store path, including
direct managed-schedule removal and workspace bulk deletion; a DB cascade
must never be used as settlement. Do not hold SQL locks across I/O.

Parent deletion is reciprocal with destructive claims under the same
writer fence. Once the parent gate is taken, a new single or group delete,
Stop Run or disable cancellation returns retryable busy with no effects.
Delete and cancellation claims admitted earlier are enrolled by exact
owner token; the parent waits for or reconciles their recorded effects,
including an uncertain provider result, before issuing its own stop or
cleanup and before removing the rows those claims settle against. This
applies to every parent-delete path above, including direct
managed-schedule removal (`store_managed_schedules.go`).

The parent gate is equally reciprocal with retention. Prune claims, legacy
reclaim reservations and the joint prune commit check it under the same
writer fence. If the parent wins, no new retention claim, reservation or
commit is admitted, and the parent drains or token-aborts each uncommitted
retention reservation, releasing its retained-usage reservation, before
any cascade. If a prune commits first, its committed cleanup job keeps its
original custody, the parent excludes that exact deletion from its own
teardown, and the cascade never removes or reroutes the job.
