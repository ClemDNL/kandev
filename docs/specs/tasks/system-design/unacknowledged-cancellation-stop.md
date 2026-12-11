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
This extension is ACP v1 only. Negotiate exact-cancel support on the
authenticated, successfully initialized **adapter** binding, not manager-wide
or from the requested protocol. Invalidate it on adapter/process rotation.
On a verified v2-to-v1 fallback, renegotiate from the effective v1 adapter.
ACP v2 completes its foreground via later events, not its prompt-RPC return;
keep v2 and other non-v1 cancellation unchanged. A verified old v1 peer
rejects exact Stop before intent or notification; the prompt can complete
normally. Stale identity or missing response cannot reject an already-sent
intent. Never downgrade that intent to unbound cancel.

Use exact-only agentctl cancel and outcome actions, distinct from legacy
`agent.cancel`. Bind a cancellation to the immutable peer foreground revision,
not just backend prompt generation or submission. Assign a revision to every
ACP prompt attempt, including same-generation steer handoff and synthetic
wakeup RPCs. Retain the identity in the peer admission response and publish
an ordered foreground-binding record when a synthetic RPC crosses the
writer. The backend attaches the immutable process/session/revision from
that record to the backend turn it opened, in both journal and live-only
streams. Generation-zero content without the binding cannot grant exact
cancel authority. Capture the binding stored on the target turn under the
session guard, never a current adapter/process snapshot, even at initial
capture. Missing or stale binding refuses exact cancellation; native async
with positive no-RPC evidence remains on its existing path.

The peer reserves before its async dispatch response. The transaction at the
ACP writer boundary distinguishes reserved/preparing, write claimed, written,
and provider-terminal. Pin the owner at the SDK JSON-RPC `session/prompt`
frame writer (see `server/acp/connection.go`); identify the single armed
pre-wire attempt and its RPC ID on that connection. A cancellation that wins
before the writer claims the frame revokes the reservation and suppresses
the write even if the SDK goroutine starts later. Hold that arm until the old
sender drains so it cannot consume a successor's slot. A write in progress
must finish or report uncertainty using a bounded wait; partial or uncertain
write is not unsent evidence.

A reserved steer never displaces a written predecessor for cancellation.
Publish the foreground ownership transition only when the successor's frame
write commits or there is proof the predecessor already ended. At exact
admission, freeze the selected foreground and revoke its unwritten
reservations. Snapshot all written, still-live RPCs on the same connection
and native ACP session which the notification affects: same-generation
steers and earlier logical turns still open after provider-attested
foreground-idle handoff. This does not change ordinary foreground-idle
admission. RPCs already terminal or in another ACP session do not belong.
With no written or in-progress member and verified suppression, it is
proven unwritten. Suppressing only a steer cannot settle a predecessor.
Send one session-scoped `session/cancel` after those writes. No later
handoff, write or wakeup may join the frozen set. A stale target never
selects a different ACP session or successor.

The peer operation owns the single grace period. Acknowledge only after
terminal provider evidence for **all** RPC IDs in the frozen cohort. A
successor response while a predecessor is live, SDK context return or closed
`rpcDone` is not acknowledgement. Commit timeout before abandoning the SDK
wait; both waiters observe the same result.

The same revision-scoped arbiter is the only `session/cancel` writer on an
exact-capable ACP connection. Route legacy ACP cancel, delivery pressure,
offline budget and native retry through it, not just the new WS action.
Capture the relevant revision/cohort when scheduling asynchronous work and
revalidate at the actual write. A compatible source already owning the same
wire operation is observed/joined without sending again; once an exact cancel
owns it, no competing source can abandon the waiter and replace its outcome.
If ownership rotated or the source cannot validate it, refuse. Preserve the
other source's existing disposition when no exact operation joins; joining
never equates local abandonment with a provider response.

### Receipt exchange

Persist an operation ID and a monotonic cancellation sequence scoped to the
exact process. Allocate through the intent CAS and retain the issued sequence
after clearing an intent for the same process. Reuse both on every retry.
The peer linearizes lookup,
duplicate requests and admission under the same gate:

| Peer state | Disposition |
| --- | --- |
| Unseen | Lookup alone says unknown. Exact retry may claim a still-matching owner, report exact terminal evidence, or atomically reject and tombstone a definitively superseded revision as specified below. |
| In progress | Return pending or join the one operation; do not send another `session/cancel`. |
| Terminal | Return the same captured outcome/exit receipt, including after local waiter release. |
| Retired | Keep a per-manager/process retirement high-water mark to reject delayed duplicates; do not recreate or re-notify. |

If the authenticated peer has already advanced past the captured foreground
revision before any exact request was admitted, it can record
`superseded_not_admitted` for the same operation/sequence under the admission
gate. Verify a monotonic revision advance and that no live or retired receipt
already owns the sequence; any delayed original now reads the tombstone
instead of notifying the current turn. Keep this typed terminal receipt
until backend retirement; do not infer it from missing lookup or a bare
high-water mark. Persist the disposition and release only the cancellation
fence through the normal retirement handshake, with no stop, status message,
workflow completion or synthetic turn settlement. The old logical turn
follows its independently proven terminal or existing recovery path. Any
successor remains untouched. This recovery also covers backend crash after
intent but before first send and multiple completed synthetic successors on
the same process; unverified identity still fails closed.

Use one unresolved receipt per process. Persist its terminal outcome before
retiring it at the peer. Keep the durable intent in retirement-pending state
after process, delivery and domain settlement. Retire that exact operation at
the peer idempotently; if the reply is lost, the retirement high-water mark
is authoritative for that process. Clear an armed SQL intent only after
retirement confirmation or authorized Stop supersession. A first-attempt
pre-wire rejection proves the notification was not sent, not that no prepare
pin exists. Record a no-notification result and retirement-pending checkpoint.
Retire/tombstone the exact pin under peer admission before clearing SQL, so
even a delayed request cannot notify ACP. If the retirement reply is lost,
retry the same sequence on reopen. Do not record user cancellation success.
Other first-send loss retries the same exact claim; neither `not found` nor
an unsent retry proves a predecessor attempt was not sent.

### Peer survival and first contact

Persist the intent as a **draft** before first contact. The exact peer
prepare operation registers a non-notifying pin for that operation,
execution, adapter and process under the same peer admission lock as idle
reclamation. It must not notify ACP or authorize the full Stop. Only after
positive pin admission may an exact SQL CAS arm the draft; only the armed
owner may send cancel. Retry a lost prepare reply idempotently and query the
same pin; do not allocate another operation. The pin lasts through timeout,
reap, SQL writes and retirement and is not tied to the WS/request lifetime.

The passive standalone idle sweep (`reapSingleIdleInstance`) must use
`ReclaimIdleInstance`/`CloseAdmissionIfIdle`, revalidating the instance and
pin atomically before closing admission, HTTP, or journal. A pin refuses
idle, orphan and passive instance reclamation even after backend disconnect
or process reap. The controller's passive unowned-shutdown latch must
participate in the same admission decision for hosted pins: either it closes
new pin admission before latching, or existing pins defer shutdown. Do not
revoke pins by an elapsed idle or ownership lease alone. Explicit destructive
Stop still needs the durable supersession rule below. If reclamation won
before any pin, a draft
cannot ever have notified ACP: a definitive authenticated exact-instance
absence/refusal allows CAS-abandoning only that still-unarmed draft, without
claiming process exit or cancellation success. Awakened continuations must
fail the arm CAS and send nothing. A draft with a live pin is retired (or
armed) by exact retry, so a dropped prepare reply does not leak the pin.
Ambiguous loss or an armed intent must not use draft abandonment.

### Recoverable quarantine

Reserve cancellation on the lifecycle execution under `promptLifecycleMu`,
mutually exclusive with final ordinary dispatch and bounded steer admission.
Release the mutex around callback-producing work and the cancel RPC. Before
the first peer contact, persist one bounded draft intent as typed
`executors_running` metadata: operation ID and sequence; captured
session/turn, execution, prompt and peer process identity; journal binding
when present; initiating wire source and a separate explicit-effect
obligation (with cancellation eligibility and workflow entry/policy identity);
and settlement checkpoint. Write and
clear it by exact conditional update; normal inventory writers preserve it
and cannot overwrite a rotated owner. If the
write fails, do not send. Revalidate the execution object, generation and
reservation before committing quarantine after the RPC. Ownership loss
returns `ErrPromptActivityNotOwned`; never mark or stop the successor.

`claimExplicitCancellation` can join an eligible silent peer/clarification
owner without changing wire ownership. Under the session guard, revalidate
the exact captured turn and workflow entry and CAS the explicit obligation
before admitting the join. Keep join admission and settlement checkpoint
advancement mutually exclusive. If initial capture is in flight, admit the
join only once the capture and obligation can commit together; if settlement
has already finalized, do not attach it to the next turn. A persistence
failure cannot become an accepted join. Existing Send now conflicts stay
unchanged. Live and recovered join paths consume the same deterministic
cancellation status and workflow receipts; they never send cancellation twice.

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

Graceful backend shutdown participates before generic cleanup. Close new
arm/dispatch admission, then either finish and checkpoint exact settlement
within the shutdown budget or detach backend clients only. In `StopAllAgents`
and `StopAgentWithReason(StopReasonBackendShutdown)`, an outstanding pin/intent
fences against generic runtime stop even when ordinary agent survival is off.
Preserve the exact inventory and controller instance, even for a reaped
process awaiting settlement. Lifecycle, registry, runtime-owner and
`runCleanups` closing must not dispose of that controller, peer or journal;
reuse authenticated standalone detach/adoption for this owner. Unrelated
sessions retain their existing shutdown policy. Qualify capability only for
executor profiles that support this exact retain path (or an authenticated
durable proof handoff before teardown); otherwise refuse before preparing a
pin or allocating intent. An exhausted shutdown budget never authorizes
destruction of the only receipt source.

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

An authorized whole-session or task Stop may supersede this narrower
cancellation. Before any destructive teardown can close or remove agentctl,
arbitrate under the shared exact-execution stop guard. Passive cleanup defers.
The winning explicit Stop records its exact operation and captured process in
the durable Stop/state admission write before scheduling teardown. The
captured cancellation becomes superseded, not successful; no outstanding
turn-cancel status/workflow effects or replacement actions may run. Readers
and in-flight workers recheck that owner before state, receipt-retirement or
delivery-projection writes. Effects already committed before the Stop won are
not repeated or rolled back. Preserve the authorized Stop's existing
`CANCELLED`/task outcome and recovery semantics; retain its supersession record
outside any inventory row that generic teardown deletes (existing durable
session/Stop metadata). It is enough to resolve the losing cancellation
after restart or peer removal without fabricating a reap receipt, delivery
settlement, or permission to replay. If Stop's cleanup fails, the Stop
owner retains its existing recovery obligation; do not restart the losing
cancellation or reset the session to input-ready.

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

Separate logical submission ownership from wire RPC revisions. Before
committing a steer handoff, bind the latest admitted revision in the
existing peer journal submission, retaining the same stream, submission,
incarnation and harness generation. The original async `Dispatch` must not
mark a submission completed merely because its displaced predecessor returns
nil. Treat handoff as nonterminal; route the current revision's terminal or
timeout-local abandonment through submission settlement even for a steer that
does not call `DispatchDeliverySubmission`. Validate exact revision plus
frozen wire cohort against journal and SQL:

Wire membership is not journal membership. For a cross-generation handoff,
keep the predecessor's separate logical turn and submission immutable.
An earlier open RPC can delay wire acknowledgement, but never changes
which captured turn receives the cancel status or which submission the
cancellation owner settles. If process-only reap interrupts older work,
keep already-proven terminal records and route any earlier unresolved
submission through normal interrupted-delivery recovery by its own identity.
Do not stamp it cancelled by the successor or suppress its unrelated
recovery block. The ordinary resume gate continues to honor those blocks.

| Peer evidence | Delivery disposition |
| --- | --- |
| Whole foreground cohort proven unwritten | Invalidate the reservation and terminally cancel the captured accepted submission with a proven-unsent outcome. Suppressing an unwritten steer alone does not qualify. |
| Timeout-local abandonment and exact process reap | Tag the matching `interrupted_unknown` transition with the operation and current revision. An exact transaction may settle that causal row (or matching still-live row) as cancelled after reap, with idempotent terminal insertion. |
| Retained genuine terminal | Keep it and reconcile matching SQL evidence; never replace it with a synthetic result. |
| Journal-enabled synthetic RPC with no submission | Bind receipt to captured process, stream/incarnation/harness and RPC revision. After reap, confirm the peer's exact ordered stream terminal/seal watermark in SQL; no submission or submission effect is fabricated. |
| Other or unproven unknown | Keep uncertainty and recovery blocks; don't relabel it using generic `CancelSubmission` or replay it. |

Gate actual cumulative release for every exact-capable journal stream from
authenticated stream admission, **independently of whether a cancel or pin
is present**. Record this policy on the stream; reconnect and the legacy
ACK endpoint cannot bypass it. Ordered frame and cursor commits can continue:
allow a moving contiguous prefix of SQL-proven nonterminal frames, but not
the first unresolved terminal/seal, even if a duplicate or higher frame
is queued. At the peer, atomically validate and clamp the release against the
journal's current first unresolved terminal/stream seal in the same writer
transaction that advances the watermark. An HTTP ACK can be queued before
SQL intent and arrive before the first exact WS frame; enforce this rule then
as well. Release a terminal only with exact SQL outcome/sequence read-back
bound to the captured stream. Earlier terminals
use their own evidence-only SQL settlement, never the active cancellation's
receipt or domain effects. If the target terminal has not been appended,
confirmed prefixes can still free capacity.
Keep the existing terminal reserve available for the exact terminal/seal;
neither discard output nor bypass earlier ordered appends. Treat actual
storage failure as unresolved, not as release authority.

Use the same gate for `deliveryAckSender` (including already-queued,
duplicate, expiry or higher frames), retained replay and native-resume
release. Preserve the higher requested watermark across a clamp for
resend after proof. A committed cursor alone or nil/no-op
`SettleAgentDeliveryTerminal` is not terminal proof. Fence generic reconnect
reconciliation and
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
   progress. For an explicit owner or admitted explicit join, write status
   using `CreateMessageWithID` keyed by operation and turn, shared by live
   and recovered paths. A silent owner with no explicit join emits no status
   and does not evaluate explicit workflow completion.
2. Evaluate explicit workflow completion only when the captured entry and
   policy still own that operation. Use the existing guarded workflow
   transaction and durable effect pattern: bind a cancellation effect
   to operation/turn and exact entry, record its move or no-op atomically
   with the workflow mutation/outcome. Store that receipt in the existing
   metadata write boundary for non-journal ACP; don't forge a delivery
   stream identity or rely on the in-memory workflow ledger. Record the move
   together with a durable destination `on_enter` obligation bound to the
   transition ID and target entry, but do not call `launchProcessOnEnter` yet.
   Record a superseded source entry as no-op. On recovery verify that receipt,
   never re-evaluate against a newer workflow step.
3. Checkpoint source-specific queue settlement; keep recoverable claims
   exact and idempotent. Do not replay a lost in-memory Send now, peer or
   clarification callback. Context reset can clear the captured resume
   identity only after process and delivery proof; plain escalation retains
   existing reset refusal. Retire the acknowledged peer receipt using the
   durable exchange above; persistence keeps the fence until step 4.
4. After receipt retirement, clear the fence and make the recorded entry
   obligation eligible in the same durable transaction. Wake the normal
   exact-entry processor only after commit; its startup recovery also scans
   ready obligations if a wakeup was lost. Revalidate the still-current
   transition and use a stable entry operation key for dispatch. A superseded
   destination is discarded. This deferred eligibility does not spend the
   destination's normal prompt retry budget behind the cancel fence; neither
   a lost retire reply nor restart replays the workflow move.

### Composer progress

The session projection may become `WAITING_FOR_INPUT` before turn closure,
status, workflow, queue and peer retirement checkpoints finish. The shared
desktop/phone composer selects the existing disabled cancel control from
the authoritative `cancellation_pending` bit independently of `isWorking`
on surfaces that allow cancellation (`showCancelAgent !== false`). Do not
substitute the idle Send action while that pending state owns the slot.
Keep existing active queue behavior, labels, size and layout. The existing
optimistic bit bridges initiation. On reconnect, the authenticated socket's
initial session snapshot establishes the current backend epoch for this
projection; compare revisions only within that epoch. Ignore retired socket
events and REST/boot projections stamped with another epoch after the new
snapshot; clear prior local optimism on epoch change. Keep request/route
generation guards so a delayed old snapshot cannot establish a new epoch.
Startup initializes recovery progress from the exact intent before the first
authoritative snapshot, without resurrecting an unowned attempt. See the
[shared projection contract](../../ui/system-design/cancel-turn-progress.md)
for merge rules. Settlement or retryable failure clears pending. An excluded
composer never gains the control.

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
siblings. ACP v2/native no-RPC paths retain their existing contract, and
old v1 peers never allocate a cancellation intent without negotiation.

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
