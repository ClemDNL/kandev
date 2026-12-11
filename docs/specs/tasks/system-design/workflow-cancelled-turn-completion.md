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

### Lifecycle signal

- Pass the captured execution ID and prompt generation through both lifecycle
  cancellation seams, plus activity epoch where the caller already requires
  it. The ordinary seam must not look up a different execution by session
  after releasing the session guard. An empty capture cannot authorize a stop.
- Use a short-lived cancellation reservation on the exact execution. Reserve
  under `promptLifecycleMu` before calling agentctl, mutually exclusive with
  final ordinary dispatch and bounded steer admission. Release the mutex
  during cancel I/O so completion can drain. Revalidate the execution object,
  generation and reservation under the same mutex after the RPC. Stale or
  conflicting ownership returns `ErrPromptActivityNotOwned` without modifying
  the successor. Apply this to dispatch-only, waiter and no-local-waiter forms.
- On the peer's `ErrTurnCancelNotAcknowledged` for an in-flight prompt RPC,
  install a sticky execution quarantine at that ownership boundary, before
  releasing the reservation or unblocking the local waiter. Return
  `ErrCancelNotAcknowledged` joined with the local cleanup result even when
  cleanup returns nil or its context expires. A retry of that exact execution
  reports the same outcome without sending a second provider cancel. Capture
  can still identify a quarantined generation for cancellation retry; this
  is distinct from `ActivePromptGeneration` for dispatch.
- Unacknowledged escalation releases only the captured local waiter. Neither
  escalation helper publishes `AgentReady`, requests background MCP
  reconfiguration, or projects a synthetic terminal outcome. Acknowledged,
  missing-completion and disconnected-stream paths stay unchanged. A nil
  result with no in-flight ACP RPC is not timeout evidence; native async work
  without a prompt RPC retains its existing cancellation contract. A locally
  untracked ACP RPC is covered only when the adapter reports a timeout.
- Fence activity and all terminal claims under the quarantine boundary:
  generation zero, explicitly numbered, and submission-only recovered
  completion and failure. Orchestrator consumers of already queued running,
  ready and terminal events check the exact execution's quarantine and stop
  ownership under the session guard, after waits and before applying state,
  closing a turn or draining its queue. A failed stop never makes a queued
  ready event authoritative. Keep ordered durable stream bookkeeping; process
  exit does not prove that earlier tool effects did not occur or authorize replay.
- Refuse quarantined execution in readiness, active-generation visibility,
  direct prompt and steer, final `BeginPrompt`/dispatch and dispatch retry.
  An entry check cannot fence attachments, MCP or journal prep in flight.
  A rejected pre-wire prompt uses the existing unsent submission disposition.
  Serialize final transport admission with the reservation without holding
  `promptLifecycleMu` across callback-producing work. The marker never clears
  on the abandoned execution object.

### Orchestrator stop

Both shared cancellation seams use the same typed outcome and exact stop
helper. `cancelAgentWhileUnlocked` serves explicit, silent, Send now, peer,
and context reset cancellation. `cancelAgentWhileUnlockedForPrompt` serves
coordinator `CancelTurn` and the step-completion watchdog. A confirmed stop
proceeds whether the escalation included `ErrCancelEscalated`, `ctx.Err()`,
or neither. A failed or unconfirmed stop returns an error before any
source-specific settlement or action.

The cancel RPC retains its existing deadline. When it returns the typed
outcome, use a fresh detached `cancellationOperationTTL` budget (30s) for the
first relock and exact stop. On successful stop use a fresh bounded settlement
budget for the second relock, captured-turn reconciliation and source-specific
action admission. Thread that context through explicit, silent, Send now,
coordinator, watchdog and reset owners; do not use the expired cancel-RPC
context for DB writes or joined actions. Replacement dispatch retains its
own existing deadline. Do not silently renew an expired phase.

The helper performs these steps:

1. Bind cancellation and stop to the exact execution and prompt generation
   captured under the guard. Pass that identity through the lifecycle cancel
   seam; never re-resolve by session after the RPC. A mismatch fails closed
   without stopping or reconciling a successor. Check any outstanding teardown
   claim for the captured execution before treating missing registration as
   proof of process exit.
2. Under the guard, claim exact teardown with
   `claimExecutionTeardownWithTokenAndTurnPolicy(sessionID, executionID,
   executionTeardownIntentForce, true)` and keep the returned token. Do not use
   `claimForcedExecutionCleanup`; it waits for the cancellation that is calling
   it. A completed existing claim counts as stopped. An incomplete claim held by
   another owner fails closed: return `errExecutionTeardownInProgress` without
   reconciling, so the cancellation fails, its progress clears, and the
   lifecycle flag stays set. A retry proceeds once that owner completes the
   claim, or claims the stop itself after the owner releases it. Settlement
   never relies on an unconfirmed stop.
3. Use a lifecycle agent-process stop, not `Executor.StopExecution`.
   Reuse agentctl's `StopAgentProcess` and owned process-group reap behind
   `POST /api/v1/agent/stop-exact`, separate from the legacy unbound POST so an
   older peer cannot silently ignore the fence. Bind it to the authenticated
   instance, `ProcessManagerID`, and the process generation captured at
   start/initialization or verified adoption. Validate both process identities
   under the process manager lock that serializes start and stop. Return
   success only for confirmed reap or a previously confirmed stop of that
   identity. Unsupported peer, mismatch, unknown and timeout fail closed
   without generic runtime teardown.
   Observe the RPC phase deadline at lock admission and before mutation; bound
   any peer-side reap tail by the existing process-reap grace. A client timeout
   is an unknown outcome, not license to start or stop another process.
4. On confirmation, retire old event/stream ownership and persist the captured
   `executors_running` row as terminal with PID cleared and its resume token
   and attachment intact. Use existing conditional stopped-row repair
   semantics and propagate failure before unregistering the captured execution.
   Retry may finish bookkeeping after confirmed reap. Accept absence only when
   the exact peer, completed claim or exact terminal record proves exit;
   observer-side absence and generic not-found errors do not.
5. Reacquire the guard with the settlement context. Revalidate the captured
   turn and execution before state writes:
   - Stopped: complete the claim with its token, mark the execution terminal,
     settle its background work without waiting for the lifecycle lock, and
     retire its activity. These steps match the owned-teardown branch of
     `handleAgentStopped`, which ignores the resulting `agent.stopped` and
     preserves the active turn for cancellation reconciliation.
   - Not stopped: delete only this claim with
     `executionTeardownClaims.CompareAndDelete(terminalExecutionKey(sessionID,
     executionID), claim)`, as `reapPromptUnreadyExecution` does, and return the
     stop error. `releaseExecutionTeardownClaim` is not used because it deletes
     whatever claim is stored. The cancellation fails without reconciliation,
     and the lifecycle flag stays set.
   - Relock failure: still CAS-complete the claim if stop and runtime
     retirement were confirmed, so a late `agent.stopped` stays owned;
     otherwise token-delete only the caller's claim. Return the relock error.
     Retry consults exact proof, not mere absence, and never reconciles a successor.

Existing reconciliation then writes `WAITING_FOR_INPUT`, closes the captured
turn, records the status message, parks queued messages, and evaluates the
cancellation workflow policy. One WARN log records the session ID, execution ID,
and stop result.

Workflow context reset uses the operation's confirmed stop disposition, not
just the provider sentinel, to allow the normal no-live-execution reset path
to clear the saved resume identity. Plain `ErrCancelEscalated`, unconfirmed
stop and superseded ownership remain fail-closed.

| Step | Session guard | Rule |
| --- | --- | --- |
| Lifecycle cancel | Released | Unchanged; the agentctl client lease ends when it returns |
| Teardown claim | Held | Atomic with the live-execution check |
| Process stop | Released | Exact agentctl process stop; no container, pod or sandbox teardown |
| Relock | First after RPC and second after stop use their phase budgets | Claim completion/deletion also happens on relock failure |
| Claim completion and bookkeeping | Held | Uses the exact claim token |
| Session reconciliation | Held | Unchanged |

The cancellation projection stays pending through the stop, so desktop and
phone composers show the existing cancelling state.

### Next prompt

`ensureSessionRunning` cold-resumes from the stopped row and its stored token.
Reuse its runtime attachment as a workspace, not a live process. Allocate a
fresh backend execution identity and initialize a fresh agent (even when it
uses the same agentctl instance); a native-restore agent loads the same ACP
conversation. Reject stale stream callbacks by old execution and process
identity. Send now uses the same path for its replacement prompt.
Standalone, local/remote Docker, shared/dedicated Kubernetes, SSH, Sprites
and plugin runtimes use the same authenticated route when they provide that
managed process boundary. Unsupported peers fail closed without stopping
workspace tools, siblings or environment resources.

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

Use real agentctl and repository integration to prove exact agent-process
termination with workspace tools and siblings intact, a terminal inventory
row that cannot be reattached as live, and native resume into a new process.
Test a delayed stop for a prior process generation. Lifecycle tests use
barriers around final prompt/steer admission and matching terminal claims;
orchestration tests keep the turn open and queue parked on stop failure,
including queued ready, stale ownership and deadline failures. Desktop and
phone verify exact process exit before sending a follow-up.
The [unacknowledged cancel package](../../../plans/unacknowledged-cancel-stops-agent/plan.md)
defines the exact tests and commands.

## Decisions

The existing [backend-owned progress decision](../../../decisions/2026-08-03-backend-owned-cancellation-progress.md)
and [explicit cancellation decision](../../../decisions/2026-08-02-explicit-user-cancel-completion.md)
remain authoritative. This local repair preserves their contracts; its rationale fits this design.
The [unacknowledged cancellation decision](../../../decisions/2026-12-08-unacknowledged-cancel-stops-agent.md)
governs REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.
