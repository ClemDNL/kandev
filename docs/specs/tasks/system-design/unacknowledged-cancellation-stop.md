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

See the [incident trace](../../../plans/unacknowledged-cancel-stops-agent/plan.md#evidence-and-root-cause):
local waiter release was mistaken for cancellation and abandoned output revived
the still-running process.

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
and unqualified runtimes keep legacy cancel with no intent (see the
[scope design](unacknowledged-cancellation-scope.md)). Stale identity or
missing response cannot reject an already-sent intent. Never downgrade that
intent to unbound cancel.

Use exact-only agentctl cancel and outcome actions, distinct from legacy
`agent.cancel`. Bind a cancellation to the immutable peer foreground revision,
not just backend prompt generation or submission. Assign a revision to every
ACP prompt attempt, including same-generation steer handoff and synthetic
wakeup RPCs. Retain the identity in the peer admission response and publish
an ordered foreground-binding record when a synthetic RPC crosses the
writer. Repeat that immutable wire observation with attributable synthetic
activity (including after live-only reconnect); do not rely on one frame
being received. Stamp before enqueue, never infer from a later current-owner
lookup or from an ambiguous notification. Activity can open a cancellable
synthetic turn only when carrying that binding. Persist it on the target
turn in both journal and live-only paths. A later binding is a distinct
observation, not a way to rewrite an existing turn's cancellation target.
Capture under the session guard; missing or stale binding refuses exact
cancellation. Keep positive native no-RPC evidence separate.

The peer reserves before its async dispatch response. The transaction at the
ACP writer boundary distinguishes reserved/preparing, write claimed, written,
and provider-terminal. Pin the owner at the SDK JSON-RPC `session/prompt`
frame writer (scope design, SDK producers); identify the single armed
pre-wire attempt and its RPC ID on that connection. A cancellation that wins
before the writer claims the frame revokes the reservation and suppresses
the write even if the SDK goroutine starts later. Hold that arm until the old
sender drains. Bound shared writer admission and full-frame completion at
the transport, including `session/prompt`, `session/cancel` and a blocked SDK
response holding the same writer. Use a peer-owned monotonic deadline; start
cancel grace only after the cancel frame commits. On irrevocable short write
or writer stall with an admitted captured RPC, revoke/close that exact pipe
without waiting for SDK workers, bar queued writes, and commit `write_broken`
in the operation receipt. It grants exact stop only, not proof of notification,
unsent work or provider acknowledgement. Preserve uncertain delivery. Do not
qualify transports that cannot revoke the writer. Backend timeout alone
never grants stop.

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
Send at most one session-scoped `session/cancel` after those writes. No later
handoff, write or wakeup may join the frozen set. A stale target never
selects a different ACP session or successor.

The peer operation owns the single grace period. Acknowledge only after
terminal provider evidence for **all** RPC IDs in the frozen cohort. A
successor response while a predecessor is live, SDK context return or closed
`rpcDone` is not acknowledgement. Commit timeout before abandoning the SDK
wait; both waiters observe the same result.

The same revision-scoped arbiter is the only `session/cancel` writer on an
exact-capable ACP connection, including the SDK's own context-abort cancels. Route legacy ACP cancel, delivery pressure,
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

Peer retirement first tombstones the sequence but **keeps the reclaim pin**.
Persist the terminal outcome before that step. If its reply is lost, the
pin preserves the authenticated receipt/high-water mark across idle, orphan
and passive sweeps; unowned, deadline and duplicate shutdown convert it into
the durable leaf-exit receipt. After observing proof, commit fence release and any destination
eligibility together with a durable pin-finalization obligation, independent
of the removed intent. Under peer admission, finalize by durably committing
an exact release receipt before making the pin reclaimable. That commit is
the release point: recovery and every reaper consult it before acting, even
if the peer stopped before updating memory or replying.

Keep the finalization receipt outside the reclaimable instance and controller
lifetime. Standalone uses an installation-owned private control-state
directory, not the worktree or instance data directory. Other runtimes
are unqualified. Use the same access boundary as control
credentials. Bind the release record and SQL obligation to installation,
controller, instance, manager/process and operation/sequence, independent
of credential rotation. Storage failure leaves the pin held. Backend reads
the exact committed receipt and clears only its SQL obligation. Garbage
collect after that commit and after the retired controller can no longer
consult the record. Missing or mismatched proof never releases a live pin.
This receipt authorizes finalization, not exit, delivery or turn settlement.

A definitive pre-wire failure records no-notification and uses this same
handshake without user cancellation success. An ambiguous send is not
pre-wire evidence. Authorized Stop supersession is separate.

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
or process reap (not the survival-off parent-death path; see the scope design). The controller's unowned-shutdown latch and the deadline, duplicate and
survival-off reclaim stops never defer on a pin: they run the leaf-receipt
path (`cgroup.kill`, `populated 0`, durable receipt, then exit), so the
receipt carries exit proof and a pin never keeps an unowned agent running.
Do not revoke pins by an elapsed idle or ownership lease alone. Explicit destructive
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
the first peer contact, persist one bounded draft intent in the keyed
obligation table (scope design): operation ID and sequence; captured
session/turn, execution, prompt and peer process identity; journal binding
when present; initiating wire source and a separate explicit-effect
obligation (with cancellation eligibility and workflow entry/policy identity);
and settlement checkpoint. Write and
clear it by exact conditional update on that table; inventory writers never
touch it. If the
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
and uses the receipt exchange above. A committed peer timeout or verified
`write_broken` outcome quarantines the abandoned execution. Return the
typed peer cause even if local cleanup succeeds or hits a deadline.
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
arm/dispatch admission, then checkpoint exact settlement within the shutdown
budget. With agent survival on, an outstanding pin/intent fences against
generic runtime stop when the typed shutdown authority is present (scope
design; the reason string keeps only its unqualified-runtime meaning): preserve inventory and
controller instance, never dispose of the controller, peer or journal, and
reuse authenticated detach/adoption. With survival on, persist the controller locator, identity
and secret reference before qualifying standalone capability. With survival off the controller dies with the backend (`Pdeathsig`,
liveness pipe); recovery follows the leaf-exit receipt rules in the
[scope design](unacknowledged-cancellation-scope.md#survival-off-recovery).
Launcher provisioning (`resolveSurvivingAgentctl`) scans durable intents and
pin-finalization obligations before reclaim or replacing the record. Resolve
finalization-only records from the independent release store first; unresolved
owners require the matching authenticated controller or leaf proof, and
unreadable or mismatched evidence fails closed. Unpinned work keeps ordinary
survival policy.
Runtimes that cannot retain proof (including the leaf-exit receipt store) are unqualified before pin/admission; an
exhausted shutdown budget cannot destroy proof.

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
any local error joined to the peer result. Use the existing exact teardown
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
in the keyed obligation entry (a superseded state), outside any inventory row
that generic teardown deletes. For a pinned generation (including a superseded one), only token-bearing
supersession and forfeit, in-process `Manager.Shutdown` and the reclaim,
deadline and duplicate stops `cgroup.kill` the leaf; a token-less generic stop
is refused or deferred by agentctl. It is enough to resolve the losing cancellation
after restart or peer removal without fabricating a reap receipt, delivery
settlement, or permission to replay. If Stop's cleanup fails, the Stop
owner retains its existing recovery obligation; do not restart the losing
cancellation or reset the session to input-ready.

Deletion (session, task/tree and workspace), archive/cascade and environment
reset do not supersede cancellation. Reserve the real affected environment
and incarnation scopes against exact intent creation before side effects.
An intent CAS refuses an existing destructive claim; admission refuses an
unacknowledged or retryable intent (Gate scope, fences design) even after
process reap and early idle.
Use the existing reset/cleanup ownership generations with this guard;
already queued workers must acquire and revalidate it before generic stop,
provider or worktree teardown. Defer that cleanup on conflict without
discarding the claim or evidence. Recheck the affected owners inside the
archive/delete and delivery-retirement transactions, before secret cleanup.

Send `POST /api/v1/agent/stop-exact` to the authenticated instance with the
operation ID, manager and process generation. This route cannot degrade to
legacy agent stop or runtime force. Check the identity, operation and deadline
at context-aware peer start/stop admission before mutation. The client sends
its remaining budget; the server clamps it to its own maximum and measures
it on its monotonic clock. Honor disconnect before admission. After admission
reserve the captured child against replacement independently of the HTTP
request. Fence ACP `terminal/create` for the captured binding under the same
admission boundary as stop, including creates in flight. Terminal commands are placed in the agent's launch-time cgroup leaf and
exit proof is that leaf empty ([scope design](unacknowledged-cancellation-scope.md)).
Kill, release and adapter cleanup may close handles but never count as exit.
Signal before blocking adapter close; bounded kill, not `ReleaseAll`.
Independent workspace/user terminals and siblings are
untouched. No unbounded lock/worker wait precedes reap. The bounded tail owns
only the captured leaf; incomplete reap reports unknown, no receipt.
Fence old callbacks before instance reuse; no environment-teardown fallback.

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
| Peer `write_broken` and exact process reap | Stop the fenced process and seal the stream; retain any uncertain submission with its exact owner and existing explicit recovery block. Do not retry the partial request. |
| Retained genuine terminal | Keep it and reconcile matching SQL evidence; never replace it with a synthetic result. |
| Journal-enabled synthetic RPC with no submission | Bind receipt to captured process, stream/incarnation/harness and RPC revision. After reap, confirm the peer's exact ordered stream terminal/seal watermark in SQL; no submission or submission effect is fabricated. |
| Other or unproven unknown | Keep uncertainty and recovery blocks; don't relabel it using generic `CancelSubmission` or replay it. |

Use [proof-required journal release](../../platform/system-design/proof-required-journal-release.md)
on negotiated streams. Its unconditional terminal/seal proof gate protects
queued ACKs before an intent reaches the peer, while verified ordinary
prefixes still free capacity. A synthetic exact stop uses the same
submissionless receipt as ordinary submissionless completion. During
cancellation fence generic reconnect reconciliation and
`reconcileAgentDeliverySettlements` including its outbox worker under the
same durable owner (not just terminal callbacks): no premature queue/Send now
claim acknowledgement, recovery-notice clearing or state/turn convergence.
The cancellation owner takes responsibility for the matching outbox
disposition only after exact proof. A failed journal/SQL write keeps the
intent; retry without re-kill, duplicate terminal or replay. Non-journal
sessions skip only the journal step, never process proof.

Persist exact exit provenance in the keyed obligation entry before
unregistering, retaining attachment and resume token. Guarded, checkpointed settlement
may resume from the already-closed captured turn, never from a successor.
Use stored source and captured entry/policy for the following effects:

1. Reconcile only the captured turn/session and persist turn closure
   progress. For an explicit owner or admitted explicit join, write status
   using `CreateMessageWithID` keyed by operation and turn, shared by live
   and recovered paths. A silent owner with no explicit join emits no status
   and does not evaluate explicit workflow completion.

   For a stopped process, reuse the capture-only terminal checkpoint
   (`captureTurnChangesBeforeStop` / `FinishTurnChanges`) on the surviving
   workspace before closing the captured turn or unblocking successors.
   Never enter `cancelTurnChangePromptBeforeStop` or send another ACP cancel.
   Record a typed unavailable checkpoint if the exact endpoint cannot be
   captured within budget; only summaries may run later. Retry must not
   attribute edits made after successor admission to the stopped turn.
2. Evaluate explicit workflow completion only when the captured entry and
   policy still own that operation. Use the existing guarded workflow
   transaction bound to operation/turn, exact entry and policy. On a committed
   move, atomically record the move receipt, deferred destination entry,
   source `on_exit` plan-mode update, transition audit, source signal
   consumption and data patch, and terminal task completion where applicable.
   Consume only the matching source signal. A refused, deferred-before-move
   or rolled-back transition must not apply exit effects. Bypass the ordinary
   pre/post-commit effects for this path; the receipt proves their commit
   without replay, intermediate REVIEW or any effect on a newer entry.
   Non-journal ACP uses the same durable boundary, not a fabricated stream.
   Suppress both `launchProcessOnEnter` and repository `dispatchStepEntry`
   until eligibility below. Record superseded source entry as a no-op.
3. Checkpoint source-specific queue settlement (an explicit owner, or a silent
   owner with an explicit join, re-runs `PauseAutoRunIfPending`; a silent owner
   skips it); keep recoverable claims
   exact and idempotent. Do not replay a lost in-memory Send now, peer or
   clarification callback. Context reset can clear the captured resume
   identity only after process and delivery proof; plain escalation retains
   existing reset refusal. Retire the acknowledged peer receipt using the
   durable exchange above; persistence keeps the fence until step 4.
4. On terminal retirement proof atomically clear the fence, record pin
   finalization, and enable the deferred entry. Wake both canonical lanes:
   the ledger-owned entry/marker dispatcher and session auto-start bound to
   the same durable entry. Recover eligible work missed at startup; each lane
   uses its existing identity and no retry budget before eligibility.
   Revalidate current entry and Stop supersession at dispatch. Never replay
   the move or release a superseded destination.

### Composer progress

Follow the [shared projection contract](../../ui/system-design/cancel-turn-progress.md).
An exact durable intent that fails after early `WAITING_FOR_INPUT` remains
retryable. Check it before `CancelAgent`'s fully-idle shortcut; retry that
operation/checkpoint, not another provider cancel or new turn. Project
`cancellation_retryable` when owned proof/settlement is blocked and no attempt
is pending, so the existing Cancel control stays enabled despite idle. The
prompt fence stays closed. Pending/settled/failed projection updates use the
same revision/epoch ownership. Excluded composers still hide the control.

### Deadlines and resume

Keep the original cancel-RPC deadline and release the session guard for
transport. For either exact stop authorization, use one detached 30s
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
stale events cannot touch that execution. The qualified standalone runtime
stops without altering workspace resources or siblings. ACP v2, native
no-RPC, older peers and other runtimes keep their existing contract.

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
