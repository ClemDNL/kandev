---
status: current
system: tasks
requirements:
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002
updated: 2026-12-11
---

# Exact agent stop after unacknowledged cancellation

This design implements the process-stop exception to the shared [cancelled-turn dispatch and stream coordination](workflow-cancelled-turn-completion.md). The task-system requirement and existing desktop/phone cancellation control remain the authority for user-visible settlement.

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

Use exact-only agentctl cancel and outcome actions, distinct from legacy
`agent.cancel`. Bind a cancellation to the immutable peer foreground revision,
not just backend prompt generation or submission. Assign a revision to every
ACP prompt attempt, including same-generation steer handoff and synthetic
wakeup RPCs. Retain the identity in the peer admission response and project
untracked synthetic ownership through the exact process snapshot. Generation
zero is not evidence that no RPC exists. A native async operation with no
prompt RPC retains the existing no-RPC behavior.

The peer reserves before its async dispatch response. The transaction at the
ACP writer boundary distinguishes reserved/preparing, write claimed, written,
and provider-terminal. Pin the owner at the SDK JSON-RPC `session/prompt`
frame writer (see `server/acp/connection.go`); identify the single armed
pre-wire attempt and its RPC ID on that connection. A cancellation that wins
before the writer claims the frame revokes the reservation and suppresses
the write even if the SDK goroutine starts later. Hold that arm until the old
sender drains so it cannot consume a successor's slot. A write in progress
must finish or report uncertainty using a bounded wait; partial or uncertain
write is not unsent evidence. Send `session/cancel` only after a full prompt
write, in the same writer order, while the same foreground revision owns the
connection. Cancellation and handoff share this admission boundary; cancel
before handoff can pin the predecessor, and after handoff can pin only the
new revision. A stale revision fails before adapter selection and cannot
notify either a replacement or an unlaunched RPC.

One peer operation owns the grace period. Only actual terminal provider
response evidence for the captured RPC ID can acknowledge; a local SDK
context return or closed `rpcDone` cannot. Commit timeout to the peer result
before abandoning the SDK wait. Both waiters observe the same result.

### Receipt exchange

Persist an operation ID and a monotonic cancellation sequence scoped to the
exact process. Allocate through the intent CAS and retain the issued sequence
after clearing an intent for the same process. Reuse both on every retry.
The peer linearizes lookup,
duplicate requests and admission under the same gate:

| Peer state | Disposition |
| --- | --- |
| Unseen | Lookup alone says unknown. Exact retry may claim the still-matching owner or return positively retained terminal evidence for that revision; a mismatched or unverifiable owner refuses without notification. |
| In progress | Return pending or join the one operation; do not send another `session/cancel`. |
| Terminal | Return the same captured outcome/exit receipt, including after local waiter release. |
| Retired | Keep a per-manager/process retirement high-water mark to reject delayed duplicates; do not recreate or re-notify. |

Use one unresolved receipt per process. Persist its terminal outcome before
retiring it at the peer. Keep the durable intent in retirement-pending state
after process, delivery and domain settlement. Retire that exact operation at
the peer idempotently; if the reply is lost, the retirement high-water mark
is authoritative for that process. Clear the SQL intent only after
retirement confirmation, or proven first-attempt pre-wire rejection with no
peer admission possible. A crash before first write and a reply lost before
peer admission both recover by retrying the same exact claim, never by
interpreting `not found` as unsent. If the manager disappears, keep unresolved
intent unless its outcome and retirement are already proven. Pre-wire
disconnect keeps its existing behavior, but a not-sent retry does not prove
that a predecessor attempt was not sent.

### Recoverable quarantine

Reserve cancellation on the lifecycle execution under `promptLifecycleMu`,
mutually exclusive with final ordinary dispatch and bounded steer admission.
Release the mutex around callback-producing work and the cancel RPC. Before
the first exact request can be sent, persist one bounded pending intent as
typed `executors_running` metadata: operation ID and sequence; captured
session/turn, execution, prompt and peer process identity; journal binding
when present; admitted cancellation source, explicit completion eligibility
and workflow entry/policy identity; and settlement checkpoint. Write and
clear it by exact conditional update; normal inventory writers preserve it
and cannot overwrite a rotated owner. If the
write fails, do not send. Revalidate the execution object, generation and
reservation before committing quarantine after the RPC. Ownership loss
returns `ErrPromptActivityNotOwned`; never mark or stop the successor.

An acknowledged or proven unsent outcome takes its normal settlement path
and uses the receipt exchange above. On a committed peer timeout,
quarantine is sticky for the abandoned execution; return
`ErrCancelNotAcknowledged` even when local cleanup returns nil or a deadline.
On an unresolved sent outcome retain the pending intent and both admission
fences, but do not claim a timeout or run the stop without the peer result.
While pending, hold state-changing terminal projection until the outcome is
known, without blocking prompt waiter notification or ordered persistence.
After acknowledged cancellation allow the legitimate ordered projection;
after quarantine never reapply it.

Discover exact intents independently of inventory status and executor type,
before live inventory selection in `PrepareStartupRecovery` and before
orchestrator startup housekeeping. A stopped row with unfinished settlement
is still work; a running row with an unconfirmed stop must not be adopted,
published idle, abandoned, generically cleaned up or replaced. Apply this
fence in `reconcileActiveSessionOnStartup`, stale-execution housekeeping,
reconnect and launch admission. Manual cancel/status lookup can resolve
the persisted captured owner without a live `AgentExecution`.
Reopen after timeout-before-stop by continuing exact stop; reopen after
reap-before-SQL by reading the same peer's reap receipt, not re-killing.
An unreachable or replaced peer with inconclusive evidence leaves the turn
open and recovery retryable. Use existing recovery ownership. Do not replay
ephemeral replacement dispatch from an interrupted request; retain its
queue ownership until the existing claim reconciliation or a new explicit
action can determine the correct disposition.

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

For durable delivery validate the exact submission, incarnation, harness
generation, stream, and ACP owner revision against the journal and SQL:

| Peer evidence | Delivery disposition |
| --- | --- |
| Accepted but proven unwritten | Invalidate the peer reservation and terminally cancel the captured accepted submission with a proven-unsent outcome, including an accepted journal row; never allow dispatch after clearing the intent. |
| Timeout-local abandonment and exact process reap | Carry the committed operation/revision through `SubmissionDelivery.handleDispatchError`. Tag only the matching transition to `interrupted_unknown` as caused by this cancellation. An exact transaction may settle that causal row (or matching still-live row) as cancelled after reap; terminal insertion is idempotent. |
| Retained genuine terminal | Keep it and reconcile matching SQL evidence; never replace it with a synthetic result. |
| Other or unproven unknown | Keep uncertainty and recovery blocks; don't relabel it using generic `CancelSubmission` or replay it. |

Use an exact cancellation-owned replay path. Ordered frame and cursor commits
can continue, but cap the peer release acknowledgement below the fenced
terminal sequence until SQL read-back proves the same terminal outcome and
exact sequence. A committed cursor or nil/no-op result from
`SettleAgentDeliveryTerminal` does not prove terminal application.
`retained_delivery_recovery.go` must not acknowledge before that proof on
this path. Fence generic reconnect reconciliation and
`reconcileAgentDeliverySettlements` including its outbox worker under the
same durable owner (not just terminal callbacks): no premature queue/Send now
claim acknowledgement, recovery-notice clearing or state/turn convergence.
The cancellation owner takes responsibility for the matching outbox
disposition only after exact proof. A failed journal/SQL write keeps the
intent; retry without re-kill, duplicate terminal or replay. Non-journal
sessions skip only the journal step, never process proof.

Persist exact exit provenance with terminal inventory before unregistering,
retaining attachment and resume token. Guarded, checkpointed settlement
may resume from the already-closed captured turn, never from a successor.
Use stored source and captured entry/policy for the following effects:

1. Reconcile only the captured turn/session and persist turn closure
   progress. For explicit cancel, write the status through
   `CreateMessageWithID` with a deterministic ID derived from operation and
   turn. Silent sources never emit it or evaluate explicit workflow completion.
2. Evaluate explicit workflow completion only when the captured entry and
   policy still own that operation. Use the existing guarded workflow
   transaction and durable effect pattern: bind a cancellation effect
   to operation/turn and exact entry, record its move or no-op atomically
   with the workflow mutation/outcome. Store that receipt in the existing
   metadata write boundary for non-journal ACP; don't forge a delivery
   stream identity or rely on the in-memory workflow ledger. Destination
   follow-up uses the existing step-entry binding, not a second move.
   Record a superseded entry as no-op. On recovery verify that receipt,
   never re-evaluate against a newer workflow step.
3. Checkpoint source-specific queue settlement; keep recoverable claims
   exact and idempotent. Do not replay a lost in-memory Send now, peer or
   clarification callback. Context reset can clear the captured resume
   identity only after process and delivery proof; plain escalation retains
   existing reset refusal. Retire the acknowledged peer receipt using the
   durable exchange above; only then clear the completed intent.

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

Backend transport admission is part of each phase deadline. Convert the
agentctl client lease (`agentctlLifecycleMu` read side) and websocket writer
acquisition on this path to deadline-aware admission while preserving the
existing lease order; don't wait under the session guard. Recheck context
and ownership at the wire boundary, bound the actual transport write, and
distinguish pre-wire expiry from uncertain send. No lock waiter whose phase
expired may write later. If the request already entered the peer gate,
recover its exact result under the persisted intent.

`ensureSessionRunning` cold-resumes only after the terminal inventory and
delivery proof. Reuse the workspace attachment, not the old process. A
fresh execution and process load the same native conversation if supported;
stale events cannot touch that execution. Standalone, Docker (local/remote),
shared/dedicated Kubernetes, SSH, Sprites and plugin runtimes use the same
qualified agentctl process boundary without altering workspace resources or
siblings. A mixed-version peer that lacks exact cancellation is not allowed
to perform unbound cancellation as a fallback for this managed prompt path.

## Verification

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
