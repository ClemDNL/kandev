---
status: current
system: tasks
requirements:
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-001
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002
updated: 2026-12-08
---

# Cancelled turn completion: dispatch and stream coordination

## Boundary and requirement mapping

The task system owns prompt admission, turn cancellation, and workflow completion.
This design supplements the [existing requirement](../requirements/workflow-cancelled-turn-completion.md).
It covers the concurrency contract in AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-001.1,
the task reconciliation outcome in criterion 001.2, and the
[unacknowledged cancellation stop](#unacknowledged-cancellation-stop) in
REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.

The [queued ownership design](queued-session-ownership.md#replay-and-reconciliation-locking)
continues to own task admission and review reconciliation locking.
The [UI progress design](../../ui/system-design/cancel-turn-progress.md) owns the
existing cancellation projection and desktop/phone presentation.
The preparation repair and acknowledgement amendment are implemented.
The [settlement deadlock package](../../../plans/cancellation-completion-delete-deadlock/plan.md)
records the acknowledgement and prompt-identity deadline regressions.

## Existing components

- `orchestrator.Service.promptTask` claims queued or lifecycle dispatch under the session guard.
- `preparePromptAdmissionCallback` releases the physical guard during callback-producing preparation, then reacquires it to revalidate logical dispatch ownership.
- `preparePromptDispatchCallback` releases the guard after provider acceptance and ownership publication.
- `executor.Executor` and `backendapp.lifecycleAdapter` carry admission and dispatch callbacks into `lifecycle.SessionManager`.
- `SessionManager.sendPrompt` serializes prompts with `AgentExecution.promptMu`.
- `preparePrompt` creates the effective prompt; `sendPrompt` materializes attachments and flushes prior stream/history before admission. It appends the new user message to history only after provider acceptance.
- `admitPrompt` allocates the prompt generation and performs the local buffer reset after admission.
- `streamCoalescer.add` and `flushBoundary` serialize publication with `emitMu`.
- `handleAgentStreamEvent` acquires the session guard during synchronous event publication.
- `runExplicitCancellationOwned` uses the same guard before calling lifecycle cancellation.

The former dispatch path held the session guard while waiting for `emitMu`.
An active publication held `emitMu` while waiting for the session guard.
Cancellation could not acquire that guard after this cycle formed.

## Preparation and final admission

Separate callback-producing preparation from final provider admission.
Keep the existing dispatch reservation as logical ownership while the physical session guard is released.
Do not add another queue, durable lease, or cancellation registry.

1. Under the session guard, capture the dispatch reservation, session incarnation,
   execution, turn, resume attempt, and workflow-entry binding where applicable.
2. Release the physical guard before lifecycle prompt serialization, prior completion
   waits, draining prior streamed assistant history, attachment preparation, or provider restart.
3. Drain the previous stream boundary through the existing ordered publication path.
   Keep each old frame's execution, turn correlation, and prompt generation intact.
4. At a new internal admission callback, reacquire the session guard and validate the
   captured ownership against current state. Return an error if it was cancelled or superseded.
5. Only the admitted attempt may allocate its new prompt generation and dispatch.
   Persist the new user message only after provider acceptance; rejection must leave it out of
   history and must not fail the still-accepted execution. Local buffer reset after admission
   must not flush streams or invoke guarded event consumers.
6. Retain the guard through provider acceptance and the existing ownership-publication callback.
   Release it before waiting for turn completion. Release it on every rejection or dispatch failure.

The callback is an internal runtime seam, not an HTTP or ACP contract.
Extend the existing callback path through executor, adapter, manager, and session manager.
Model-switch restarts send their initial prompt asynchronously, so register the same final
admission check with the startup callbacks. Fence an in-place model mutation and its persisted
snapshot with the cancellation revision; release the session guard before provider restart.
The initial-prompt callback reacquires and validates it after lifecycle preparation.
When a queued model-switch worker returns before that callback, keep its accepted reservation in
an awaiting-admission phase. Send Now remains blocked until provider acceptance promotes that
exact reservation to live, or admission failure clears only that reservation.
Production dispatch that requires admission must fail closed if the runtime lacks that seam.
Do not silently fall back to an implementation that skips revalidation.

Split `preparePrompt` so generation allocation and local reset do not precede final admission.
Moving only `flushBoundary` earlier is insufficient if another guarded path still invokes synchronous publication.
Audit model switches, fresh fallback, resumed prompts, queued prompts, and lifecycle automation.
Preserve accepted-turn ownership transfer in the [resume recovery design](../../agents/system-design/session-recovery-failures.md).

During the unlocked interval, cancellation may invalidate the captured dispatch reservation.
A completion, deletion, archive, replacement execution, or workflow move may also supersede it.
Final admission must reject each stale attempt without sending its prompt or closing a successor turn.
Keep existing queue disposition and retry rules; do not convert cancellation into automatic replay.

Capture the cancellation-pending revision when `promptTask` begins, before session preparation or a
model switch can release the physical guard. Explicit pause advances this revision even after its
operation is removed from the active cancellation registry. Restart admission and an in-place
switch continuation compare the captured revision under the session guard. A mismatch rejects the
attempt before provider dispatch; the in-place path checks before it creates or claims a successor
turn, and both paths check again at final provider admission. Do not rely only on the active
cancellation operation or a resume attempt, because an existing live session may have no resume
attempt and a completed pause no longer has an active operation.

## Locking invariants

| Boundary | Permitted work | Forbidden waits |
| --- | --- | --- |
| Session guard during preparation | Capture and validate ownership | Stream flush, prior prompt completion, provider restart, synchronous guarded callbacks |
| Lifecycle prompt serialization before admission | Prior stream drain and preparation | Holding the session guard while waiting for publication |
| Final admission through acceptance | Revalidation, generation allocation, transport acceptance, ownership publication | Turn completion or synchronous stream-consumer re-entry |
| Stream publication | Existing ordered delivery and guarded persistence | A reverse dependency from guarded dispatch to the same publisher |
| Cancellation reconciliation | Captured-identity validation and local writes | Lifecycle cancellation or settlement acknowledgement while holding the session guard |

Preserve `emitMu` ordering and `handleAgentStreamEvent` serialization.
Removing either lock or making each publication an independent goroutine would weaken existing guarantees.
Keep first-chunk, boundary flush, terminal-frame, history, and generation-isolation behavior.
Admission rejection uses a cleanup callback distinct from provider delivery failure, so a rejected
replacement cannot mark an already-running execution failed. Preparation failure callbacks must
run after any dispatch guard is released.

## Settlement acknowledgement and late completion

This amendment applies the existing lock invariant to retained-failure acknowledgement.
It covers AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-001.1 and .2.

`runExplicitCancellationOwned` retains logical operation ownership while it releases
the physical session guard before `AcknowledgeRetainedPromptFailure`.
That lifecycle call can wait for `promptLifecycleMu`.
Completion can hold that mutex while `flushMessageBuffer` waits for `emitMu`.
The publisher can hold `emitMu` while its synchronous consumer needs the session guard.
Acknowledgement under the guard therefore creates a circular wait after cancellation escalation.

The cancellation registry, captured execution identity, and prompt generation remain authoritative during this interval.
Concurrent cancellation sources still join the same operation.
Queued prompts remain parked. Acknowledgement validates the registered execution and generation before it changes settlement state.
A stale acknowledgement cannot release successor admission.

Reacquire through `lockedCancelInFlightGuard.relockWithContext` before any remaining guarded mutation.
Revalidate the captured cancellation identity after reacquisition.
If reacquisition expires, return the existing operation error and release only this operation's projection reference.
Do not dispatch a joined action after its operation expires.

`handleAgentTurnFailed` applies the same boundary after durable turn and delivery settlement.
Release its session guard before `acknowledgeRetainedTurnFailure` enters lifecycle code.
Keep runtime settlement fenced until the acknowledgement validates the captured generation.
Do not weaken stream serialization or change event-bus delivery to hide the circular wait.

Verification requires the real lifecycle completion handler, stream coalescer, and synchronous event bus.
Use barriers to overlap a timer publication, a late completion, and cancellation acknowledgement.
Prove exact transcript order, one cancellation outcome, cleared pending progress, and safe successor admission.
Separate service tests prove that both acknowledgement callers release their actual session guard.
An isolated fixture must terminate after an expected pre-fix failure without stranding the test process.

## Bounded cancellation guard acquisition

The existing `cancellationOperationTTL` remains the service-owned operation deadline.
Every guard acquisition performed by that operation must observe its context.
This includes initial preparation, reacquisition after lifecycle cancellation, explicit joined
reconciliation, and source-specific actions in `finishCancellationWithActions`.
`GetPromptGenerationForSession` also observes that context when it reads the identity under `promptLifecycleMu`.
A blocked prompt-identity read returns the context error without acquiring the mutex after expiry.

Use the same reference-counted guard registry with a FIFO, context-aware lock.
`LockContext` places a blocked caller in the waiter queue, and unlock hands ownership directly to
the oldest live waiter. `TryLock` fails while an owner or queued waiter exists, so nonblocking
callbacks cannot bypass cancellation. Check context before acquisition and after a waiter is
granted; release immediately if the deadline won. Do not poll, allocate repeated wait timers, or
start a goroutine that can acquire the lock after its caller returns. Keep ordinary stream-handler
serialization unchanged.

If acquisition expires, return the operation error and settle every joined waiter.
Skip source-specific mutations that require the unavailable guard.
Remove only the matching operation and release its projection reference exactly once.
Publish the existing revisioned pending=false state; do not synthesize successful cancellation.
A late lock release cannot dispatch a joined action, cancel a successor, or clear a newer operation.
A later user request may retry through ordinary authorization and admission.

The initiating request may disconnect without aborting the accepted operation.
Runtime cancellation escalation and its timeouts remain unchanged.
If runtime cancellation succeeded but reconciliation could not acquire its guard,
return an error and preserve existing retry reconciliation instead of claiming completion.

## Cancellation client lease and concurrent stop

`cancelAgentExecution` acquires one agentctl client lease and releases it on return.
Every cancellation helper uses that captured client through escalation and durable submission settlement.
These helpers must not acquire the lease again.
The [client lease design](../../platform/system-design/agentctl-client-lease.md) defines the existing reader and writer boundary.

`stopExecutionAgentctl` takes the write side to stop and close the transport.
Go blocks new readers behind a queued writer, including a second reader from an existing lease holder.
A nested read therefore prevents both cancellation and Stop from completing.
The caller's context cannot interrupt that `RWMutex.RLock` wait.

Pass the captured client explicitly through `waitForPromptFinishedAfterCancel`,
`cancelDispatchOnlyPrompt`, `waitForCapturedDispatchCompletion`, and `finishDispatchCancelTimeout`.
`escalateStuckCancel` requires that client argument and does not contain an implicit lease acquisition.
Immediate rejection, disconnected streams, missing dispatch gates, and timeout escalation use the same rule.
The contended-prompt path through `escalateCapturedDispatchWithoutPromptLock` retains its existing local settlement behavior.

The lease remains held through `CancelDeliverySubmission` for the captured submission.
Stop cannot close or replace that transport before settlement finishes.
Prompt, startup, execution, and turn fencing remain authoritative throughout this operation.
Escalation keeps its asynchronous ready publication and existing error semantics.
Neither a queued Stop nor successful local escalation authorizes deletion of an unconfirmed live runtime.

For session deletion, the existing [quiescence contract](session-delete-resource-cleanup.md#runtime-quiescence)
continues to stop the captured execution before removing the session row.
The cancellation lease must release so queued stop and deletion requests can proceed.
This rule applies to all cancellation sources that enter `cancelAgentExecution`.

Regression tests queue a real stop writer behind cancellation's client lease, then exercise each escalation branch.
They prove cancellation and teardown drain without manual lease release.
Additional cases preserve durable settlement, late completion ordering, and successor identity.
The [cancel/stop fix package](../../../plans/cancel-stop-client-deadlock/plan.md) defines the exact tests and commands.

## Unacknowledged cancellation stop

This section implements REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.
The [unacknowledged cancellation decision](../../../decisions/2026-12-08-unacknowledged-cancel-stops-agent.md)
records why Kandev stops the process instead of observing it.

### Current failure

agentctl's `Adapter.Cancel` sends `session/cancel`, then waits the prompt-cancel
join timeout (3 seconds by default) for the in-flight `session/prompt`. On
timeout it ends the turn locally, releases its prompt gate, and returns
`ErrTurnCancelNotAcknowledged`. `cancelAgentExecution` then escalates through
`escalateStuckCancel`, or `cancelDispatchOnlyPrompt` for a dispatch-only
prompt. Escalation marks the execution `Ready` and returns `ErrCancelEscalated`,
but nothing stops the agent process.

The agent's later frames carry prompt generation 0 because agentctl no longer
has a current turn. `recordActivity` treats them as an agent-started wakeup
turn, sets the execution to `Running`, and publishes `agent.running`; the
orchestrator then projects the session as `RUNNING` and the task as
`IN_PROGRESS`.

### Exact cancellation and authoritative peer outcome

Carry the captured session/turn, execution and prompt generation (plus
activity epoch where already required) through both lifecycle seams. Do not
reselect by session after releasing the session guard. At startup/verified
adoption capture the authenticated agentctl instance, `ProcessManagerID`, and
process generation as one immutable binding, including non-journal ACP.
Extend the authenticated startup/attachment response where needed; a
delivery descriptor alone is not a source for non-journal bindings. A changed
manager or process is not proof the old process has exited.

Use an exact-only agentctl cancel operation (and outcome lookup), distinct
from the legacy action whose nil payload selects the current adapter. Bind
the operation ID to that process binding and the peer's admitted prompt.
Register the peer prompt reservation before acknowledging async dispatch;
under the peer admission lock, either cancel the accepted-but-unsent work
with proof it never started, or pin the registered ACP prompt. Initial
dispatch, steer/handoff, and synthetic wakeups cannot start an overlapping
prompt after the cancellation owns the gate. If identity no longer matches,
return conflict before selecting or notifying any adapter. An actual native
async turn without an in-flight prompt RPC keeps its legacy behavior; the
accepted-but-unsent window is not this case.

Only one peer outcome owns the grace period. A genuine provider terminal
response may win before timeout (including natural completion); a local SDK
context return or the closing of `rpcDone` is not a provider acknowledgement.
Commit timeout to the captured peer operation before abandoning the SDK wait.
The prompt waiter and cancel response read this same committed outcome rather
than racing two timers. Peer duplicates and exact outcome lookup return the
retained outcome without a second `session/cancel`, even after the completion
consumer released the local prompt. Keep one unresolved receipt per process,
retired only after matching backend settlement; clearing a receipt must not
let a delayed duplicate notify a later turn. If the manager disappears the
backend still has the unresolved intent and cannot infer acknowledgement.
Pre-wire `RequestNotSent`/disconnect uses the existing
path. For a sent request with a lost response, use bounded exact lookup or
idempotent retry of that same operation. Unknown stays blocked; never send an
unbound cancel or replace the operation to turn an unknown into success.

### Recoverable quarantine

Reserve cancellation on the lifecycle execution under `promptLifecycleMu`,
mutually exclusive with final ordinary dispatch and bounded steer admission.
Release the mutex around callback-producing work and the cancel RPC. Before
the first exact request can be sent, persist one bounded pending intent as
typed `executors_running` metadata: operation ID, captured session/turn,
execution, prompt and peer process identity, plus durable submission/stream
identity when present. Write and clear it by exact conditional update; normal
inventory writers preserve it and cannot overwrite a rotated owner. If the
write fails, do not send. Revalidate the execution object, generation and
reservation before committing quarantine after the RPC. Ownership loss
returns `ErrPromptActivityNotOwned`; never mark or stop the successor.

An acknowledged or proven unsent result clears the matching intent through
normal acknowledgement/unsent handling. On a committed peer timeout,
quarantine is sticky for the abandoned execution; return
`ErrCancelNotAcknowledged` even when local cleanup returns nil or a deadline.
On an unresolved sent outcome retain the pending intent and both admission
fences, but do not claim a timeout or run the stop without the peer result.
While pending, hold state-changing terminal projection until the outcome is
known, without blocking prompt waiter notification or ordered persistence.
After acknowledged cancellation allow the legitimate ordered projection;
after quarantine never reapply it.

The intent remains through process proof, delivery confirmation, and guarded
settlement. Startup and reconnect must inspect it before live adoption or
prompt admission (including non-journal attach), block on malformed or
unverifiable ownership, and reconcile only the captured operation against
the authenticated peer. Reopen after timeout-before-stop by continuing exact
stop; reopen after reap-before-SQL by reading the same peer's reap receipt,
not issuing a second kill. If the peer is unreachable or replaced and no
exact proof is available, retain recovery state and fail closed. Use existing
recovery ownership, not a second retry scheduler. Recovery cannot replay
ephemeral actions from an interrupted request, including its prompt; retain
their queued inputs under existing claim recovery and require a new explicit
action when they cannot be deduplicated.

Both escalation helpers release only the captured local waiter. They do
not publish `AgentReady`, request background MCP reconfiguration, or project a
synthetic terminal outcome. Fence all revival and terminal paths: unnumbered,
numbered and submission-only claims, queued lifecycle notifications,
`handleAgentStreamEvent` raw complete/error and `handleAgentTurnFailed` retained
failures. Recheck under the session guard after every wait/relock and before
state, recovery, workflow, turn or queue mutations; do not retain a
pre-guard check as authority. Preserve ordered journal/transport commits
separately. Readiness, active generation for dispatch, prompt/steer entry
points, final `BeginPrompt`/dispatch and transport retries refuse a
quarantined or pending-unknown owner. A pre-wire rejection uses existing
unsent delivery disposition. The cancellation retry lookup still identifies
the quarantined execution.

### Exact stop and delivery settlement

Both `cancelAgentWhileUnlocked` and `cancelAgentWhileUnlockedForPrompt`
consume the same captured outcome. They proceed on exact proof regardless of
any local error joined to the peer timeout. Use the existing exact teardown
claim for arbitration, with `preserveActiveTurn=true` and token-scoped
completion/deletion. The generic `cleanupCompleted` bit, `NotFound`, a bare
`STOPPED` row, and missing registration are not exit evidence. Check
incomplete foreign ownership even when the registration disappeared. Accept
only the authenticated receipt for this operation and process, or its
conditional durable mirror. A foreign claim without proof never settles
cancellation; retry exact stop or fail closed. A successor identity neither
authorizes a stop nor receives the old cancellation's reconciliation.

Send `POST /api/v1/agent/stop-exact` to the authenticated instance with the
operation ID, manager and process generation. This route cannot degrade to
legacy agent stop or runtime force. Check the identity, operation and deadline
at context-aware peer start/stop admission before mutation. The client sends
its remaining budget; the server clamps it to its own maximum and measures
it on its monotonic clock. Honor disconnect before admission. After admission
reserve the captured child against replacement independently of the HTTP
request. Signal the exact owned process group before waiting for potentially
blocking adapter/session cleanup. Reuse existing bounded TERM/KILL and
process/wait verification, separating child/group exit from worker drainage;
no unbounded `startMu`, `m.mu` or adapter `Close` wait on the reap path.
Any post-response tail is single-owner, bounded by the existing reap grace
and scoped to the captured child, not whatever is now current. Record an exit
receipt only on verified process/group exit; lost reply or reap deadline
requires exact lookup, not a new unbound stop. Retire/fence adapter callbacks
before reusing the agentctl instance; a stuck cleanup must not allow starting
in that manager. Unsupported peer or transport loss leaves work blocked,
with no Docker, Kubernetes or other environment teardown fallback.

For a durable submission, the exact cancellation owner verifies the captured
submission, incarnation, harness generation and stream against peer journal
and SQL. After reap, reuse `CancelDeliverySubmission` / journal
`CancelSubmission` for a still-live captured submission: commit one
cancelled terminal and ordered event on the peer, idempotent on retry. Do
not overwrite a previously retained terminal with synthetic cancellation.
Replay/commit the terminal and cursor through existing ordered SQL delivery
reconciliation and confirm matching terminal proof before permitting native
resume. A suppressed domain callback is not a delivery acknowledgement:
preserve the SQL commit and confirm it before acknowledging or retiring the
peer sequence. Preserve interrupted-unknown and existing recovery blocks
when outcome, owner or history cannot be proven. Process exit is never
evidence of no prior effects or permission to replay the old prompt.
A lost journal reply or failed SQL write after reap leaves the intent and
fence intact; re-read exact receipts and retry idempotently without re-kill,
duplicate terminal or successor delivery. Non-journal sessions skip only
the journal step, never process proof.

Persist exact exit provenance with the terminal executor row (PID cleared,
attachment and resume token preserved) before unregistering the captured
execution. Keep enough retired ownership to reject late callbacks without
claiming a foreign token. Reconciliation closes only the captured turn,
parks or hands off queued messages according to the original source, and
applies that source's workflow policy. Clear the intent only after required
process, delivery and turn settlement is durable; failed/retried guarded
settlement reuses that evidence. Workflow context reset may clear the resume
identity only after confirmed stop and delivery settlement, not from the
presence of the provider sentinel. Plain `ErrCancelEscalated` retains its
existing reset refusal.

### Deadlines and resume

Keep the original cancel-RPC deadline and release the session guard for
transport. For a typed timeout, use one detached 30s
`cancellationOperationTTL` for first relock plus stop. Use a fresh bounded
settlement budget for second relock, journal and SQL recovery, and
source-specific state writes/action admission. An expired relock still CAS-
completes or releases the exact owned token as evidence permits, without
performing guarded state writes. Do not extend an expired phase implicitly.
Thread the accepted operation context through explicit, silent, Send now,
coordinator, and watchdog paths. In particular, workflow reset has an outer
waiter and guard at `cancelAgentSilentWithGuardActionKindExclusiveConflict`;
after authorized reset admission it must use the service-owned bounded
operation/result for the wait, final relock and token write, not reuse the
expired RPC context. Caller disconnect may stop waiting but does not stop
owned cleanup; replacement prompt work keeps its existing separate deadline.

`ensureSessionRunning` cold-resumes only after the terminal inventory and
delivery proof. Reuse the workspace attachment, not the old process. A
fresh execution and process load the same native conversation if supported;
stale events cannot touch that execution. Standalone, Docker (local/remote),
shared/dedicated Kubernetes, SSH, Sprites and plugin runtimes use the same
qualified agentctl process boundary without altering workspace resources or
siblings. A mixed-version peer that lacks exact cancellation is not allowed
to perform unbound cancellation as a fallback for this managed prompt path.

## Compatibility and persistence

No schema, public API, ACP message, runtime flag, or UI layout changes are
required. The exact stop route is internal to agentctl.
The design preserves cancellation-driven workflow policy, clarification barriers,
queued-message parking, sibling precedence, and the accepted execution's continuity.
An acknowledged cancellation keeps its execution. An unacknowledged
cancellation replaces it through the existing resume path; the resume token
and `executors_running` row are retained.
UI clients keep using the existing cancellation boolean and revision.
The same shared control settles on desktop and phone.

## Verification

Use deterministic barriers to overlap a real coalescer publication with queued prompt preparation.
Assert ordered persistence, provider dispatch, and successful cancellation through the service path.
Exercise cancellation and replacement during unlocked preparation, including model-switch fallback.
Hold the session guard past an injected short operation deadline and assert waiter settlement,
pending release, retry, and absence of delayed side effects after the guard becomes available.

The [fix package](../../../plans/queued-prompt-pause-deadlock/plan.md) defines exact tests and commands.
Existing [cancellation responsiveness](../../../plans/turn-cancellation-responsiveness/plan.md),
[resumed-turn cancellation](../../../plans/resumed-turn-cancellation/plan.md), and
[ceiling replay](../../../plans/ceiling-replay-cancellation-deadlock/plan.md) results remain historical evidence.

Use real ACP/WS and HTTP fixtures for authoritative timeout, acknowledgement,
reply loss, accepted-but-not-started cancellation and delayed prior-process
requests. Hold peer start admission and adapter cleanup independently and
verify exact exit or unknown within the phase budget. Reopen the real
repository with a retained peer at timeout-before-stop and reap-before-SQL;
inject peer journal and SQL settlement failure and prove one terminal,
no old replay and exactly one distinct successor. Use barriers for final
prompt/steer and raw/lifecycle/retained terminal callbacks across failed stop
and guard relock. Desktop and phone prove exit before follow-up.
The [unacknowledged cancel package](../../../plans/unacknowledged-cancel-stops-agent/plan.md)
defines the exact tests and commands.

## Decisions

The existing [backend-owned progress decision](../../../decisions/2026-08-03-backend-owned-cancellation-progress.md)
and [explicit cancellation decision](../../../decisions/2026-08-02-explicit-user-cancel-completion.md)
remain authoritative. This local repair preserves their contracts; its rationale fits this design.
The [unacknowledged cancellation decision](../../../decisions/2026-12-08-unacknowledged-cancel-stops-agent.md)
governs REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.
