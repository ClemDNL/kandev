---
id: "02-orchestrator-stop"
title: "Stop the agent after an unacknowledged cancel"
status: pending
wave: 2
depends_on:
  - "01-lifecycle-unacknowledged-cancel"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-004
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-005
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-007
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.1
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.2
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.3
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.6
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.7
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.8
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.9
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.10
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.11
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.12
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.13
  - AC-UI-CANCEL-TURN-PROGRESS-001.9
  - AC-UI-CANCEL-TURN-PROGRESS-001.13
  - AC-UI-CANCEL-TURN-PROGRESS-001.14
  - AC-UI-CANCEL-TURN-PROGRESS-001.15
  - AC-PLATFORM-DURABLE-AGENT-DELIVERY-004.1
  - AC-PLATFORM-DURABLE-AGENT-DELIVERY-005.4
  - AC-PLATFORM-DURABLE-AGENT-DELIVERY-007.2
system_design:
  - ../../specs/tasks/system-design/unacknowledged-cancellation-stop.md
  - ../../specs/tasks/system-design/unacknowledged-cancellation-scope.md
  - ../../specs/tasks/system-design/unacknowledged-cancellation-fences.md
  - ../../specs/platform/system-design/proof-required-journal-release.md
---

# Task 02: Stop the agent after an unacknowledged cancel

## Summary

When lifecycle proves `ErrCancelNotAcknowledged` or a fenced broken write, the shared
cancellation operation stops the captured agent execution before the existing
reconciliation settles the session as `WAITING_FOR_INPUT`. This applies to
every cancellation source.

## In scope

- Wire both orchestrator cancellation seams, `backendapp/adapters.go` and the
  lifecycle interface to the same exact captured execution/generation. Do not
  fall back to a post-RPC session lookup. A rotation must not stop or settle a
  successor; check pending claims even if the old registration vanished.
- Implement exact-only `POST /api/v1/agent/stop-exact`: verified typed cancel
  receipt, instance, manager and process generation, peer-side clamped
  deadline before context-aware start/stop admission, and one captured owner.
  Kill the agent's launch-time leaf before potentially stalled adapter
  shutdown. Separate leaf exit evidence from worker drainage. Bound the reap tail and forbid replacement in that manager
  before old callbacks are fenced. Do not call generic `StopExecution` or
  `StopInstance`, including through a prompt-readiness fallback.
- Fence and reap the agent's launch-time cgroup v2 leaf, including ACP
  `terminal/create` commands placed in it. Stop-exact uses `cgroup.kill` (or
  freeze then kill until empty) and proves exit with `cgroup.events
  populated 0`. Launches without a leaf (no delegation, placement failure,
  adopted agent without one), macOS and Windows are unqualified and keep
  legacy cancel. Include concurrent creates; preserve unrelated user terminals.
  Run the bounded capture-only [cancelled-turn change checkpoint](../../specs/tasks/requirements/turn-changed-files.md)
  after reap and before successor admission; no second ACP cancel.
  Output-handle disposal is not tree exit; only the empty cgroup is.
- Use exact teardown claim tokens with `preserveActiveTurn=true`. Generic
  completed claims (including wrapped `NotFound`), missing registration and
  bare stopped inventory are not exit receipts. Mirror the exact peer reap
  proof in the keyed obligation entry while retaining the workspace and resume token.
  On timeout or relock error preserve/retire only the token this attempt owns.
- Before destructive session/task Stop can retire the peer, atomically
  persist exact supersession with the winning Stop's existing state/ownership
  record. Keep it outside the row teardown may delete. Resolve the losing
  operation as superseded, not cancel success; do not run its outstanding
  domain/queue effects. Passive cleanup defers while exact proof is pending.
- Enumerate pending intent independently of live inventory, including stopped
  mirrors and local sessions. Wire `PrepareStartupRecovery` and orchestrator
  startup housekeeping, reconnect and launch. No idle projection or turn
  abandonment while fenced. Manual retry can inspect the persisted owner
  without a live execution. Recover exact proof on the same peer without re-kill.
- Make the autonomous standalone idle sweep use exact idle admission
  (`ReclaimIdleInstance`/`CloseAdmissionIfIdle`) instead of unconditional
  `StopInstance`. Its admission lock verifies the non-notifying prepare pin;
  no close of HTTP, process ownership or journal while the receipt is pinned.
  An unarmed draft before any successful pin is distinct from an armed
  cancellation; definitive authenticated idle reclamation may abandon the
  draft without a stop or success transition.
- Protect pinned peers in the real shutdown path before `StopAllAgents`
  generic stop and runtime-owner/registry cleanup. With survival on, detach
  the exact pending peer and reopen through authenticated recovery. With
  survival off the controller dies with the backend (`Pdeathsig`, liveness
  pipe); recover through the persisted leaf and cgroup ID. Unrelated owners
  still shut down normally.
- Qualify standalone only after persisting its exact adoptable controller
  locator and secret reference. Check pinned obligations in launcher
  provisioning before reclaim or replacing a record; stale/unreadable proof
  fails closed. Tombstone before release of the reclaim pin. Atomically
  clear the SQL fence and persist a pin-finalization obligation. Peer unpin
  commits exact release proof in installation control state (or equivalent
  independent store) before permitting reap. Recover that proof at launcher
  startup without the old controller and clear only the matching obligation.
- Guard reset, archive/cascades and session, task/tree or workspace deletion
  before side effects; use actual environment and incarnation ownership.
  Serialize intent CAS with existing reset and cleanup claims; recheck
  queued workers before runtime/worktree removal, and archive/delete before
  retirement or secret cleanup. A conflict preserves the cleanup obligation.
- Bind durable logical submission ownership across steer handoff. A
  displaced predecessor's nil return is nonterminal; the latest revision's
  timeout and terminal reach the same submission even outside the ordinary
  dispatch wrapper. Distinguish proven-unwritten accepted work, causal
  `interrupted_unknown` plus reap, and genuine prior terminal. For a
  journal-enabled synthetic turn with no submission, confirm the exact old
  stream seal and reap without inventing a submission or submission effect.
- Cross-generation foreground-idle handoff keeps the predecessor's separate
  logical turn and durable submission. If exact reap interrupts it, retain
  its prior terminal or existing interrupted-delivery disposition; never
  settle it from the successor's cancel receipt.
- Enforce one cumulative release boundary in both backend and journal writer.
  Set the proof-required policy at exact-capable stream admission, including
  the legacy ACK route, without waiting for a cancel to reach the peer.
  A SQL-proven contiguous ordinary prefix can release capacity while the
  exact terminal has not arrived. Never cross an unresolved terminal/seal;
  delayed and higher live/replay requests are clamped atomically by the
  journal. Preserve terminal capacity and the higher desired watermark for
  later flush. Fence reconnect, outbox claim/notice/state effects and
  the `subscribeRuntimeRecoveryEvents` subscriber under the exact owner.
- Persist wire source separately from the explicit-effect obligation.
  An eligible explicit join of a silent cancellation must CAS the obligation
  and captured entry/policy before acceptance, without a second cancel.
  Live and recovery share deterministic turn closure, status and workflow
  effects; silent alone emits neither status nor workflow effect. Keep
  source-specific claims without replaying ephemeral replacement actions.
  Clear after durable settlement and exact peer retirement proof.
- Persist exact destination `on_enter` with the workflow move but fence its
  dispatch while intent is unresolved. After peer retirement atomically
  clear the fence and mark the destination obligation eligible. Wake the
  exact-entry path, including recovery when wakeup is lost; validate entry
  and dedupe by transition/operation key. Do not spend auto-start retries
  before eligibility or replay the move.
  Gate both orchestrator launch and repository ledger post-commit dispatch.
  Retry pending durable exact intents before the fully-idle shortcut and
  expose retryable projection even when the session is no longer working.
- In the actual cancellation move transaction include the cancellation
  move/effect receipt, `on_exit` plan-mode, audit, matching consumed signal,
  data patch and terminal completion. Rollback or mere deferral applies
  none. Skip ordinary pre/post-commit hooks; recover from the receipt, never
  replay the move or publish intermediate REVIEW for a terminal target.
- Give typed stop a detached bounded first relock plus stop budget, and a
  fresh bounded second relock/settlement context. Pass it through explicit,
  silent, Send now, `CancelTurn`, watchdog and the outer context-reset
  waiter/relock/write in `cancelAgentSilentWithGuardActionKindExclusiveConflict`
  and `resetAgentContextWithError`. Keep replacement-dispatch deadlines and
  preserve progress for the life of the owned operation.
- Include held backend client-lease and socket writer admission in these
  budgets for stop, outcome lookup and replay, not only peer HTTP waits.
- At guarded projection, after each wait or relock, recheck queued lifecycle
  notifications, raw stream `complete`/`error` and retained turn failures.
  On unconfirmed stop these cannot mutate state/recovery, close the turn, or
  dispatch queue/workflow work. Do not suppress ordered journal/SQL cursor
  handling with the domain projection. Only a confirmed stop and matching
  delivery disposition allow workflow context reset to clear the token;
  plain escalation stays fail-closed.

- Persist the leaf path and cgroup ID with the intent; adopt orphaned leaves and sweep them at startup per the scope design.
- Qualify a launch only when `execution.RuntimeName` is standalone and its
  binding is contained (leaf verified by the scope design's probe, no
  `LaunchWrapper`); other launches and older peers keep legacy cancel with no
  intent. Add `Delegate=yes` to `renderSystemdUnit` and the cgroup probe and
  per-generation leaf lifecycle in agentctl.
- Cover every source in the [scope design](../../specs/tasks/system-design/unacknowledged-cancellation-scope.md),
  including plugin `CancelAgentIfTarget` and the retry/provider-interruption
  continuation cancels; persist the source kind so recovery settles with the
  same eligibility.
- Own the revision bump on every projection tuple change, including retryable, and the intentional-stop disposition: `stop-exact` marks the process generation as an intentional stop before
  signalling: no process-exit error, `AgentFailed` or remediation follows.
- Refuse workspace rebind, user context reset, `RestartAgentProcess` and model restart, default to refuse-or-defer unless a typed `StopAuthority` minted in the user transport handlers is present (`Service.StopSession`/`StopTask` default to non-superseding), and refuse `executors_running` row deletion (see the scope design).
- Refuse deletion, archive and reset with a typed `cancellation_in_progress`
  conflict, including office workspace deletion, `DeleteTask`, `ArchiveTask`
  and `DeleteWorkspace`; session Stop supersedes and releases it.

- Factory reset (`runFactoryReset`) and backup restore refuse with `cancellation_in_progress` under the shared predicate (any intent or obligation), re-evaluated inside the job immediately after `maintenance.ForPool(...).Acquire` (and after `requireSQLiteMaintenance` for reset), before `PersistenceUnavailable`, `InvalidateDatabase` and `OrchestratorShutdown()`. Factory reset then explicitly deletes the marker key and control-state receipts and clears the intent store (the epoch and cause keys are kept), leaving no pinned peer; restore instead advances the epoch in the staged file and supersedes older rows at the next startup.
- Leaf-exit receipts: pin-aware `instance.Manager.Shutdown`, stop-exact and the token-bearing supersession and forfeit stops `cgroup.kill` (token-less generic stop on a pinned instance is refused or deferred), prove and write the typed receipt before removing the leaf; owner identity, orphan rules and the phase settlement table follow the scope design.
- Stop supersession is a state of the keyed obligation entry; token-bearing supersession and forfeit teardown of a pinned generation (including a superseded one) also `cgroup.kill` the leaf; unpinned contained generations keep the existing generic stop.
- Make agentctl refuse every process-mutating route (`DELETE /instances/:id`, `/api/v1/stop`, `/api/v1/agent/stop`, `/api/v1/start`, respawning configure, reclaim) on a pinned instance without the matching token (bound as in the scope design's authority token section); map `cancellation_in_progress` to `CONFLICT` at every WS and HTTP boundary (handler tests); give the lifecycle-internal primitives, idle suspension, survival `RecoverInstances`, `cleanupTrackedExecution`, restart cleanup, run-owner persistence and launch rollback the scope design's dispositions.
- Add the in-process exact-cancel admission latch (consulted under every intent CAS and protected-stream admission), close and drain it in the restore and reset jobs before the predicate, evaluated immediately after `maintenance.ForPool(s.pool).Acquire` in `runRestore` and after `requireSQLiteMaintenance` in `runFactoryReset`, before `restoreRetentionSources`; no health reversal is needed.
- Gate `POST /api/v1/ownership/shutdown` and give `ReclaimUnneededControlServer`, `stopIncompatibleControlServer`, `repairLiveStandaloneRecordsAfterOwnServerStopped`, `reconcileRetainedStandaloneOwner` and `disposeStoppedStandaloneOwner` the scope design's dispositions (bounded finalize-then-dispose before `CreateInstance`).
- Admit a replacement controller after verified owner death, running only sweep, kill and receipt before launch or adoption.
- Refuse the ACP session-mutating stream actions and permission responses (fences design) while an intent or quarantine exists; one table-driven test.
- Accept the leaf-vanished proof; record epoch advances with their cause in an append-only log and classify older rows by it; keep MCP and external queue admission during the prompt fence and gate only the drain, reject direct `message.add` with `cancellation_in_progress`, and make workflow auto-start wait; route unowned-shutdown, deadline, duplicate and survival-off reclaim stops of pinned instances through the leaf-receipt path; epoch-less projection inputs never change cancellation fields (fences design).
- Return the updater refusal as a synchronous preflight 409 with `error_code: downgrade_blocked_by_active_agents`, for a non-strict target close the admission latch atomically with the marker check under `K_marker` (a strict upgrade never closes it), never release it by timeout while the helper may swap, and have the helper read the marker unlocked just before the swap (it cannot take the ownership lock); give plugin-managed stops the typed conflict disposition and classify the managed-input interrupt as a silent cancellation source (fences design).
- Record dead-harness streams as drained or forfeited at startup recovery; exclude intent- and obligation-bound rows from offline retention; apply the restore and reset admission guard only with a non-empty drain set or the flag on; hold the updater latch per the fences design (released on `Apply` errors, never by timeout once the helper launched); fall back to legacy cancel with a WARN log and metric on a draft failure or closed latch (fences design).
- Call `EnsureMetaTable` on the staged restore handle before the epoch and cause writes (test: a snapshot without `kandev_meta`); forfeit unreachable pin-only obligations after the bounded finalization timeout.
- Take the exclusive `pg_advisory_xact_lock(K_marker)` (not `K_presence`) in every PostgreSQL marker- or epoch-relevant transaction and own lock-health detection (fences design); treat a missing cause key as a forfeit; answer a duplicate `session.subscribe` with the tuple-only marked notification (update `TestHandleSessionSubscribe_DuplicateDoesNotReplaySnapshot`).
- Run the bounded stop-exact for committed-timeout and `write_broken` intents before survival-on graceful detach; restore writes the restore cause for every skipped epoch and classification uses the newest advance (fences design); update the MCP `stop_task_kandev` description, `docs/public/automation-and-mcp.md` and `docs/public/coordination.md` for the `cancellation_in_progress` refusal and the `stop_task_session_kandev` join or conflict.
- Add the forfeit-release handshake and the forfeit token kind (scope design token section, fences design).
- Add an epoch column on intent, obligation and stream rows and compare the boot epoch at every intent CAS, stream admission, obligation or stream state transition and marker write (fail closed); restore writes the advance (max(live, staged) + 1) into the staged `.new` file before `verifySnapshot` (no sidecar left); startup supersedes older rows unconditionally; the restore and reset jobs run a non-detaching drain stop under a distinct typed drain authority as the last refusable step, only for executions with an admitted protected stream (none: base quiesce and detach), with a job-held admission guard refusing every launch, resume and dispatch; classify external `StopTaskSession`/MCP `stop_task_session_kandev` as cancellation sources and map `StopTaskForCoordinator` to `CONFLICT`.
- Refuse in-app backup restore and factory reset on any intent or obligation (not on running streams) and non-strict-upgrade in-app updates while the marker predicate holds; recompute the marker after restore.
- Take the typed `StopAuthority` as a parameter of `StopAgentWithReason`/`StopAgent` and `executor.StopExecution`; refuse the client-reachable `agent.stop` while an intent is unacknowledged, quarantined, pending-unknown or retryable.
- Mint the typed shutdown authority only in `StopAllAgents` and the shutdown coordinator, and the separate drain authority only in the restore and reset jobs (both in `TestExactAgentStopAuthorityDispositions`); reject or normalize reserved reason strings at WS/REST stop; the UI Restart Stop leg supersedes (handler test).
- Reconcile the background-work projection after exact stop as terminated or unknown, never live (scope design).
- Own the real marker predicate and its transactional set and clear (with WO-01 for the intent store).
- Pin the `ResetAgentContext` refusal to the user entry only; the workflow-reset continuation is exempt.

## Out of scope

- Lifecycle quarantine and admission fencing (Task 01).
- Changing whole-session/task Stop outcomes or workspace teardown policy.
- Contracts beyond the plan's persistence inventory, metrics, or UI copy.

## Regression tests

Use `cancel_unacknowledged_stop_test.go` and existing source-specific fixtures
for coordinator behavior. Use real agentctl process fixtures plus the
SQLite-backed lifecycle/resume repository for reap and persistence; mocks do
not prove either. Test typed outcome with and without `ErrCancelEscalated`.

| Test | Fails before because |
| --- | --- |
| `TestCancelAgent_UnacknowledgedStopsCapturedExecutionOnce` | Both seams must stop the captured identity before settlement, even with no escalation sentinel |
| `TestCancelAgent_UnacknowledgedRotationFailsClosed` | Rotate before cancel lookup and before cleanup; no successor stop or reconciliation. Repeat with old registration absent and incomplete claim |
| `TestCancelAgent_UnacknowledgedFailedStopDropsQueuedTerminalEvents` | Barrier cases for queued ready, raw complete/error and retained failure: no state, workflow, recovery or queue change after failed stop |
| `TestCancelAgent_UnacknowledgedClaimRetry` | A completed foreign claim derived from NotFound while old process is live cannot settle; also cover incomplete owner, token rotation, relock timeout and verified retry |
| `TestSendNow_UnacknowledgedCancellationBudget` | Expire original context before first relock and during successful stop, in separate cases; deliver replacement once from new process after settlement |
| `TestCancelTurn_UnacknowledgedCancellationBudget` | Same expired-context schedules via ForPrompt; captured turn settles and successor does not |
| `TestResetAgentContext_UnacknowledgedCancelStopsThenResets` | Expire original context in the outer reset waiter; confirmed stop clears the token under owned budget, and plain escalation or failed stop cannot reset |
| `TestExactAgentStopPreservesWorkspaceAndSibling` | Real ACP terminal command and descendant plus provider in the leaf, all reaped; race terminal creation against stop. Unrelated user terminal and sibling survive; no environment stop |
| `TestExactAgentStopRetainsReleasedTerminalDescendants` | ACP kill/release closes an output handle and leader exits, but a descendant remains; exact stop still owns the leaf and cannot report success until it is empty |
| `TestExactAgentStopRejectsStaleProcessIdentity` | A delayed request with old manager or process generation cannot stop a replacement in the same logical environment |
| `TestExactAgentStopDeadlineThroughHTTP` | Stall start admission and adapter close separately over real HTTP; expired admission never mutates; cleanup stall cannot precede process signal/reap or authorize replacement |
| `TestExactAgentStopConvergesAfterBackendRestart` | Bootstrap real repository/retained peer at timeout-before-stop, reap-before-SQL, and STOPPED-before-turn closure; also start with peer unavailable. No idle publication, closure, cleanup or launch without exact settlement |
| `TestBackupRestoreRefusesWithCancellation` | Restore refuses while an intent or obligation exists, including an intent admitted between request and job; marker recomputed after a restore |
| `TestUpdaterRefusesDowngradeWithMarker` | Channel return or non-strict-upgrade target refused with the typed `downgrade_blocked_by_active_agents` code while the marker is set; strict upgrade allowed |
| `TestPluginManagedStopsRefuseWithTypedConflict` | Plugin disable, uninstall, revocation, `SetManagedPaused` and `DeleteManaged` during an unfinished cancellation return `cancellation_in_progress` without setting a plugin error status; the managed-input interrupt joins as a silent cancel |
| `TestExactCancelDeadHarnessStreamRecordedAtStartup` | Survival-off crash with journal-recovered, journal-lost and never-resumed streams: each recorded drained or forfeited and a WO-00 binary boots without deleting sessions |
| `TestRetentionSkipsIntentBoundEvidence` | Offline maintenance retention never selects streams or evidence bound to an unfinished intent or obligation |
| `TestUpdaterLatchHoldsAcrossHelperSwap` | An admission and a TTL expiry exactly between the helper's marker read and its swap never reach a swapped binary with a live protected stream; the latch is released only when the helper is observed terminated without a swap |
| `TestUpdaterLatchReleasedOnApplyFailure` | The latch closes only for non-strict targets after the marker check, and is released on every `Apply` error return (including the downgrade 409) and when the helper is observed terminated without a swap (never by timeout once launched); and user Cancel under a closed latch falls back to legacy with a WARN |
| `TestSupersededEntryTerminalAfterStop` | Stop supersession then restore and factory reset succeed; supersession plus drain clears the marker and a WO-00 binary boots |
| `TestPinOnlyForfeitRetriesNonKillingUnpin` | Survival on, controller unreachable past the timeout then reachable: pin released, agent not killed, later Stop succeeds, controller reclaimable |
| `TestSupersededUnverifiedStaysCounted` | An unprovable supersession kill stays counted in restore, reset and marker, refuses relaunch until the leaf is empty and is retried by recovery and the next Stop |
| `TestDeleteWithPinOnlyObligationStopsAgent` | Deleting a session during acknowledged pin-only finalization finalizes then stops, or defers a stop owned by the obligation; the process exits |
| `TestUpdaterHelperKilledWithoutOutcome` | A helper killed without an outcome file releases the latch with a WARN after the bound; a written marker snapshot makes the helper's check database-free |
| `TestStopSupersessionLogsUnverifiedExit` | A Stop supersession without exit proof logs that process exit is unverified and changes no response shape |
| `TestExactAgentStopInternalPrimitivesDeferOnPinnedInstance` | Idle suspension, survival recovery orphan/duplicate stops, tracked-execution cleanup and launch rollback never stop or delete a pinned instance; agentctl refuses a `DELETE` without the token; a test walks the agentctl route table so every process-mutating route (the enumerated set only) on a pinned instance refuses or requires the token |
| `TestRestoredSnapshotObligationsReconcileAtStartup` | Restore a snapshot holding an intent and a set marker (restored rows' epoch below the boot epoch), with survival on and off; the next startup supersedes them as restored-unverifiable, unfenced and retryable |
| `TestFactoryResetAndRestoreDrainRunningAgents` | A factory reset with a running protected-stream agent and a restore with survival on stop it without detaching; with the flag off or on another runtime, the base quiesce and detach apply unchanged; and write drained records before dropping state; an undrainable stream refuses before any health mark |
| `TestEpochFencesAdmissionAndTransitionsAfterForfeit` | A backend whose PostgreSQL lock was lost races the override: the epoch advance makes its next intent CAS, stream admission, state transition or marker write fail closed |
| `TestRestoreDrainAuthorityAndAdmissionGuard` | The drain does not set `shuttingDown`, detach or skip the checkpoint, keeps stopped agents resumable on refusal, and a queued prompt or auto-start racing the drain is refused |
| `TestAcceptDowngradeEpochSupersedesOnReupgrade` | Newer binary, `accept-downgrade` from a WO-00 binary, re-upgrade: older rows superseded, no settlement effect replayed |
| `TestExactAgentStopSettlementRoutesWorkOnPinnedInstance` | Turn-changes checkpoint, delivery stream ACK, submission cancel/retire, turn-outcome ack, stop-exact and workspace routes still work on a pinned instance |
| `TestExactAgentStopReplacementControllerAfterOwnerSigkill` | A SIGKILLed runtime child with a setsid descendant in the leaf: verified owner death admits a replacement controller that sweeps, kills and writes the receipt before launch, via the RecoveryCoordinator path |
| `TestExactAgentStopResumeAfterLostUnpinReply` | Lost unpin reply, then a follow-up prompt: the old generation finalizes and is disposed, the prompt is delivered once, no journal loss |
| `TestExactAgentStopOwnershipShutdownGated` | Control-server ownership shutdown refused with a pin unless via the leaf-receipt path; repair skips obligation rows |
| `TestExactCancelAdmissionLatchRacesRestoreAndReset` | An intent admitted through a WS or internal source between request and job is refused or the job refuses; latch reopens after refusal |
| `TestCancellationInProgressConflictMapping` | WS and HTTP delete, archive, reset and restart handlers and the MCP `stop_task_kandev` and message handlers return `CONFLICT` with detail `cancellation_in_progress`, not `INTERNAL_ERROR` |
| `TestExactCancelMarkerConcurrentSetClearPostgres` | Two marker transactions in one backend do not block on its presence lock; concurrent stream admission and clean-stop clear on PostgreSQL never leave marker=0 with a live protected stream or intent |
| `TestMessagesDuringPromptFenceKeepQueueAdmission` | An MCP and an external message sent in the barrier-held window and in the retryable idle window are enqueued and drain only after the fence per the source's rule (idle-target sends are re-queued through the retryable recovery-guard path, never `INTERNAL_ERROR`); a direct `message.add` is rejected with `cancellation_in_progress`; auto-start waits |
| `TestExactAgentStopUnownedShutdownUsesLeafReceipt` | With a pin and survival on, the unowned-shutdown latch, deadline and duplicate stops kill the leaf, write the receipt and exit instead of deferring |
| `TestForfeitReleaseAfterReupgrade` | Survival on, `accept-downgrade`, re-upgrade: the forfeit-kind token releases the pin, the leaf is empty, the controller reclaimable and the session resumes |
| `TestExactAgentStopAuthorityTokenBinding` | A replayed token (including a forfeit-kind token for another operation) from another operation or generation, and a client-supplied token, are refused |
| `TestFactoryResetRefusesWithCancellation` | Refuses under the shared predicate, including an intent admitted between request and job; otherwise clears intent store, marker and receipts |
| `TestExactAgentStopAgentStopActionRefused` | WS `agent.stop` on an execution with an unfinished intent returns `cancellation_in_progress` and does not stop or supersede |
| `TestExactCancelMarkerClearsAfterDrain` | Stop all agents and drain with no session deletion: the SQL drained record clears the marker and a WO-00 binary boots |
| `TestExactAgentStopShutdownAuthority` | A `session.stop` with reserved reason `backend shutdown` cannot take the shutdown-detach path or leave the leaf alive after supersession; web Restart's Stop leg supersedes |
| `TestExactAgentStopReconcilesBackgroundWork` | A prior-turn background workload in the leaf is reported ended or unknown after exact stop, not live |
| `TestExactAgentStopSurvivalOffCheckpoints` | Survival off explicit in every case, a controller SIGKILL with systemd-pruned leaf (leaf-vanished proof), plus a simulated host reboot (changed boot ID is proof) and a sweep that must write the receipt before removing a bound leaf: graceful restart and backend crash at draft, armed, timeout-before-stop, reap-before-SQL and settled-before-retirement. The next launch finds the leaf-exit receipt or a matching empty leaf and settles per the phase table; no success for an unarmed draft |
| `TestExactAgentStopGracefulRestartWithSurvivalOff` | Real bootstrap/shutdown/reopen with survival off and a backend crash: the controller dies and the next launch settles with the leaf-exit receipt; unreadable or mismatched evidence cannot reclaim. With survival on the pinned peer survives while unrelated instances stop |
| `TestCancelAgent_UnacknowledgedDestinationLaunchAfterRetirement` | Destination has a ledger-owned action plus same-session auto-start; block retirement, lose reply and restart. Neither lane runs early; one effect each after proof; Stop supersession releases neither |
| `TestExactAgentStopRetirementFinalizationSurvivesReapSweep` | Commit peer tombstone, lose reply, run the idle sweep (live receipt kept) and, separately, the unowned sweep (leaf-exit receipt, controller exit), reopen. Recover proof, clear fence and release entry once, then release reclaim pin via durable finalization |
| `TestExactAgentStopUnpinReceiptSurvivesControllerExit` | Drop the committed unpin reply, let the real idle sweep remove the final instance and the unowned controller exit, then reopen with survival off. Finalize only the old exact pin, allow deletion and new provisioning, and refuse mismatched/missing receipt for an ambiguous live pin |
| `TestExactAgentStopPreservesCancelledTurnChanges` | Real checkout with distinct pre-stop and successor edits; capture before successor. Interrupted checkpoint yields typed unavailable, not late misattribution |
| `TestCancelAgent_UnacknowledgedRetryAfterEarlyIdle` | Fail post-idle settlement or retirement without backend restart; idle retry resumes exact checkpoint and admits one follow-up |
| `TestExactAgentStopFencesDeletionAfterEarlyIdle` | Real service/repository: session, task/tree and workspace refuses while post-reap/no execution or racing intent CAS; preserve delivery, secret and pin evidence, including after restart |
| `TestExactAgentStopFencesEnvironmentResetAndArchive` | Actual reset and archive/cascade paths and pre-queued worker at post-reap idle; exercise both winners of concurrent intent CAS. Resource/credential removal cannot proceed under the intent; deferred jobs retry after finalization |
| `TestCancelAgent_UnacknowledgedWorkflowMoveEffectsAtomic` | Inject rollback before move, then restart immediately after a terminal-destination commit. No plan-mode mutation on rollback; after commit plan mode, exact signal and task state correct with one move and no intermediate REVIEW |
| `TestExactAgentStopRecoversDurableDeliverySettlement` | Real adapter→dispatcher→journal→SQL: SDK returns locally before stop; settle matching unknown, keep unrelated unknown and terminal, and cancel accepted-but-unwritten. Drop peer reply and fail terminal SQL after cursor commit; reconnect/outbox cannot release or mutate claims early |
| `TestExactAgentStopSettlesSteerAndSyntheticJournalOwnership` | Real ACP→journal→SQL: predecessor returns nil on handoff before successor times out; same durable submission settles once after reap. Synthetic journal turn confirms its stream seal without writing a submission |
| `TestExactAgentStopCapsLiveCumulativeAck` | With live stream, commit cursor but fail or no-op SQL terminal write. Same terminal duplicate and higher ordinary frame cannot release it; read-back lifts cap and flushes once |
| `TestExactAgentStopProofStreamReleasesOrdinarySubmissionlessTerminal` | Real journal with tiny capacity: natural wakeup or process error (no cancel/pin) commits and reads exact seal proof, then releases/continues without a fake submission |
| `TestExactAgentStopNegotiatesProofReleaseRollback` | Old backend/new helper uses legacy on fresh ordinary admission; legacy reattach/release/teardown on protected stream refuses. Proof-aware retry returns applied watermark and never drops a desired suffix |
| `TestExactAgentStopReleasesProvenPrefixUnderPressure` | Tiny real journal has a blocked ordinary append ahead of the genuine terminal. Verified prefix progresses capacity and the terminal appends; delayed higher ACK cannot release it before SQL proof |
| `TestExactAgentStopAckBeforePeerAdmission` | Real HTTP/WS: queue cumulative HTTP ACK, commit draft/intent, hold exact WS admission, then release ACK. A SQL no-op leaves only the ordinary prefix releasable |
| `TestExactAgentStopPinsReceiptThroughPassiveReap` | Real standalone idle and passive sweeps with backend disconnected (the unowned sweep asserts the leaf-exit receipt and controller exit instead): after timeout and after reap but before SQL, the receipt and journal stay reachable. In draft-before-contact, let reclaim win and prove conditional abandonment without a cancel |
| `TestExactAgentStopPreservesCrossGenerationPredecessor` | Real foreground-idle handoff keeps old RPC open while new one replies, then reaps on timeout. No successor relabelling of predecessor submission or prior turn evidence |
| `TestExactAgentStopForeignStopWinsAndRemovesPeer` | Race with real authorized session/task Stop in separate cases; destroy the standalone endpoint and restart. Preserve the winning Stop state, retire the loser as superseded, and never emit cancellation completion or replacement |
| `TestCancelAgent_UnacknowledgedResumesSettlementCheckpoints` | Restart after turn closure, status creation and workflow move. Explicit workflow case yields one status/effect; silent yields neither; never target a successor step or replay a replacement prompt |
| `TestCancelAgent_UnacknowledgedRecoversExplicitJoin` | Admit explicit join of silent owner, crash after join and after turn closure; exactly one status and eligible workflow effect, no second cancel or successor mutation. Silent without join still emits neither effect |
| `TestExactAgentStopBackendTransportDeadline` | Stall backend lease writer and WS writer separately through status/settlement. Expired contexts cannot reach the wire or mutate a successor; already-sent request retains exact recovery |
| `TestExactAgentStopFailsClosedWithoutExitProof` | Unreachable/old peer, timeout or wrong identity does not publish stopped; no broader teardown fallback |
| `TestExactAgentStopMarksIntentionalExit` | No process-exit error, `AgentFailed` or remediation after a successful exact stop |
| `TestCancelAgent_UnacknowledgedUnqualifiedRuntimeKeepsLegacy` | Orchestrator + runtime seam: Docker/Kubernetes/SSH/Sprites/plugin runtimes and older peers allocate no intent or pin and keep legacy escalation |
| `TestCancelAgent_UnacknowledgedPluginSourceIsExplicit` | Plugin `CancelTurn` after restart keeps one status message and eligible workflow evaluation from the persisted eligibility |
| `TestCancelAgent_UnacknowledgedContinuationSourceIsSilent` | Retry/provider-interruption cancels, and a composer cancel re-owned as a confirmed continuation, settle silently after restart: no status message, no resurrected continuation entry |
| `TestExactCancelMarkerClearsAfterStreamRetirement` | Delete a session that has an unsealed protected stream and no intent, let retirement run: the marker clears |
| `TestExactAgentStopAuthorityDispositions` | Iterate the authority values and every stop caller listed in the scope design (compile-time `StopAuthority` at the choke point, plus the `agent.stop` refusal) (including `StopSessionSynchronously`, `StopTaskForCoordinator`, `CancelTaskExecutionSynchronously`, config chat restart and the external management `StopSession`, never a mint point): only user Stop supersedes, a client-chosen reason string cannot; each other reason defers or is refused; rebind, reset, restart and row deletion refuse |
| `TestCgroupProbe` | Probe matrix: missing mount, undelegated scope, read-only cgroupfs, unwritable `cgroup.procs` and a failing `UseCgroupFD` spawn each report unqualified |
| `TestRenderSystemdUnitDelegates` | The unit emits `Delegate=yes` and regenerates on update |
| `TestExactCancelUnqualifiedContainment` | macOS, Windows, Linux without cgroup delegation, an adopted agent without a leaf and a `LaunchWrapper` launch allocate no intent and keep legacy cancel |
| `TestExactAgentStopCgroupForkRace` | Linux cgroup fixture: a member double-forks `setsid` children in a loop while stop runs; the leaf is empty before receipt and no member survives |
| `TestSessionSubscribeCancellationSnapshot` | Gateway: duplicate subscribe, failure-marked reply and marked snapshot carry epoch and `subscription_generation` |
| `TestCancelAgent_UnacknowledgedProofStoreUnavailable` | Qualified runtime with an unwritable store fails admission before any intent and uses legacy cancel and escalation |
| `TestCancellationProjectionRetryableBumpsRevision` | Orchestrator: each retryable transition bumps the revision; the intentional-stop disposition is set by `stop-exact` |
| `TestExactAgentStopDeletionConflictAndStopEscape` | Task and office services: typed `cancellation_in_progress` for each deletion, archive and reset path; session Stop supersedes and the same call then succeeds; in the acknowledged pin-finalization-only state nothing is refused and the delete preserves the obligation |

Run the existing seam tests unchanged: `TestCancelTurn_*`,
`TestReclaimStuckSignalSessionIfDue_*`, `TestResetAgentContext_*` (including
`TestResetAgentContext_EscalatedCancelStopsProviderReset` and
`TestResetAgentContext_WrappedEscalatedCancelStopsProviderReset`, which keep
plain escalation fail-closed), and `TestHandleAgentStopped_Owned*`. Mocks that
return plain `ErrCancelEscalated` keep passing.

## Acceptance

1. End-to-end exact process exit, durable delivery and terminal inventory
   precede reconciliation. Real-peer restart and lost-settlement regressions
   prove no old prompt replay and one fresh successor.
2. HTTP admission/reap and all caller phases are bounded; exact proof and
   token ownership survive failure. No queued terminal lane can settle an
   unconfirmed stop or drain its queue.
3. Workspace, siblings and resume identity survive. Acknowledged and plain
   escalation do not invoke exact stop; reset clears identity only after proof.

## Verification

From `apps/backend`:

    go test -race ./internal/orchestrator -run 'TestCancelAgent_Unacknowledged|TestSendNow_Unacknowledged|TestCancelTurn|TestReclaimStuckSignalSessionIfDue|TestResetAgentContext|TestHandleAgentStopped_Owned|TestOwnedTeardown|TestCancellationProjection' -count=1
    go test -race ./internal/agent/runtime/lifecycle ./internal/agent/runtime/agentctl ./internal/agentctl/server/api ./internal/agentctl/server/process ./internal/agentctl/server/instance -run 'TestExactAgentStop|TestExactCancelUnqualifiedContainment|Test.*StopAgentProcess' -count=1
    go test -race ./internal/orchestrator -run 'TestExactAgentStop|TestMessagesDuringPromptFenceKeepQueueAdmission|TestStopSupersessionLogsUnverifiedExit|TestSupersededUnverifiedStaysCounted|TestDeleteWithPinOnlyObligationStopsAgent' -count=1
    go test -race -v ./internal/system/backups ./internal/system/database ./internal/backendapp -run 'TestSupersededEntryTerminalAfterStop|TestPinOnlyForfeitRetriesNonKillingUnpin' -count=1   # fail on 'no tests to run'
    go test -race -v ./internal/launcher ./internal/system/updates -run 'TestUpdaterHelperKilledWithoutOutcome' -count=1
    go test -race -v ./internal/system/updates -run 'TestUpdaterLatchReleasedOnApplyFailure|TestUpdaterRefusesDowngradeWithMarker' -count=1   # each package listing fails on 'no tests to run'
    go test -race -v ./internal/plugins -run 'TestPluginManagedStopsRefuseWithTypedConflict' -count=1
    go test -race -v ./internal/maintenance ./internal/task/repository/sqlite -run 'TestRetentionSkipsIntentBoundEvidence' -count=1
    go test -race -v ./internal/backendapp ./internal/agentctl/server/instance -run 'TestExactCancelDeadHarnessStreamRecordedAtStartup' -count=1
    go test -race ./internal/backendapp ./internal/system/backups ./internal/system/database ./internal/task/repository/sqlite ./internal/launcher -run 'TestRestoredSnapshotObligationsReconcileAtStartup|TestFactoryResetAndRestoreDrainRunningAgents|TestEpochFencesAdmissionAndTransitionsAfterForfeit|TestRestoreDrainAuthorityAndAdmissionGuard|TestAcceptDowngradeEpochSupersedesOnReupgrade|TestForfeitReleaseAfterReupgrade' -count=1
    KANDEV_TEST_POSTGRES_DSN=<dsn> go test -race ./internal/launcher ./internal/task/repository/sqlite -run 'TestEpochFencesAdmissionAndTransitionsAfterForfeit|TestAcceptDowngradeEpochSupersedesOnReupgrade' -count=1
    go test -race ./internal/backendapp ./internal/agentctl/journal ./internal/agentctl/server/acp ./internal/task/service ./internal/office/service ./internal/gateway/websocket ./internal/system/database ./internal/system/backups ./internal/system/updates -run 'TestExactAgentStop|TestExactCancel|TestTerminal|TestSessionSubscribeCancellationSnapshot|TestFactoryResetRefusesWithCancellation|TestBackupRestoreRefusesWithCancellation|TestUpdaterRefusesDowngradeWithMarker|TestCancellationInProgressConflictMapping' -count=1
    go test -race ./internal/agent/handlers ./internal/orchestrator/handlers ./internal/task/handlers ./internal/mcp/handlers ./internal/mcp/server -run 'TestExactAgentStop|TestCancellationInProgressConflictMapping|TestMessagesDuringPromptFenceKeepQueueAdmission' -count=1
    go test -c -race -o /tmp/process.test ./internal/agentctl/server/process   # real-cgroup tests skip unless KANDEV_REQUIRE_CGROUP_TESTS=1, where they fail without delegation
    sudo systemd-run --scope -p Delegate=yes --uid=$(id -u) --gid=$(id -g) env KANDEV_REQUIRE_CGROUP_TESTS=1 /tmp/process.test -test.v -test.run 'TestCgroupProbe|TestExactAgentStopCgroupForkRace' -test.count=1   # CI also fails on any SKIP line
    go test ./internal/launcher -run TestRenderSystemdUnitDelegates -count=1
    go run ./cmd/sqlguard ./internal
    go test -race ./internal/persistence/storeconformance -count=1
    KANDEV_TEST_POSTGRES_DSN=<dsn> go test -race ./internal/task/repository/sqlite ./internal/persistence/storeconformance -count=1

From the repository root:

    bash scripts/lint-go-changed <changed .go files>

## Likely files

- `apps/backend/internal/launcher/service_self_update.go`, `apps/backend/internal/system/updates/apply.go`, `apps/backend/internal/system/updates/service.go`
- `apps/backend/internal/plugins/` (service lifecycle, install, approval and managed conversation stop callers)
- `apps/backend/internal/mcp/handlers/handlers.go`, `apps/backend/internal/mcp/handlers/stop_task.go`, `apps/backend/internal/mcp/handlers/external_task_message.go`, `apps/backend/internal/mcp/server/external_task_message.go`, `apps/backend/internal/orchestrator/external_user_follow_up.go`
- `apps/backend/internal/orchestrator/cancel_unacknowledged_stop.go` (new)
- `apps/backend/internal/orchestrator/cancel_unacknowledged_stop_test.go` (new)
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/stuck_signal_watchdog.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/event_handlers_clarification_pause.go`
- `apps/backend/internal/orchestrator/cancel_turn.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/orchestrator/event_handlers_turn_failure.go`
- `apps/backend/internal/backendapp/adapters.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/persistence.go`
- `apps/backend/internal/agent/runtime/agentctl/client.go`
- `apps/backend/internal/agentctl/server/api/server.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/journal/journal_cancel.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/delivery_reconciliation.go`
- `apps/backend/internal/agent/runtime/lifecycle/native_resume_delivery.go`
- `apps/backend/internal/agent/runtime/lifecycle/startup_preparation.go`
- `apps/backend/internal/agent/runtime/lifecycle/retained_delivery_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/durable_delivery_ack.go`
- `apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go`
- `apps/backend/internal/agentctl/server/api/durable_delivery.go`
- `apps/backend/internal/agentctl/server/process/submission_delivery.go`
- `apps/backend/internal/agentctl/journal/journal.go`
- `apps/backend/internal/agentctl/server/process/delivery_batch.go`
- `apps/backend/internal/agentctl/server/instance/idle_reaper.go`
- `apps/backend/internal/agentctl/server/instance/manager.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/agent_delivery_settlement.go`
- `apps/backend/internal/orchestrator/runtime_recovery_events.go`
- `apps/backend/internal/orchestrator/workflow_store.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_settlement.go`
- `apps/backend/internal/orchestrator/executor/executor_interaction.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow_reset_quiescence_test.go`

- `apps/backend/internal/task/handlers/task_session_summary_projection.go`, `apps/backend/internal/backendapp/boot_state_task_detail.go`, `apps/backend/internal/launcher/maintenance_database.go`, `apps/backend/internal/agentctl/server/process/` (cgroup probe and leaf creation at launch), `apps/backend/internal/launcher/service.go` (`Delegate=yes`), `apps/backend/internal/agentctl/server/acp/terminal.go`, `apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go`
- `apps/backend/internal/backendapp/agentctl.go`, `apps/backend/internal/backendapp/helpers.go`
- `apps/backend/internal/gateway/websocket/client.go`, `apps/backend/internal/task/dto/cancellation_pending.go`
- `apps/backend/internal/task/service/service_tasks.go`, `apps/backend/internal/task/service/service_resources.go`, `apps/backend/internal/office/service/workspace_deletion.go`

- `apps/backend/internal/task/dto/dto.go`, `apps/backend/internal/agent/runtime/lifecycle/manager_workspace_rebind.go`
- `apps/backend/internal/task/models/resume_safety.go` (`RowMustBePreserved` gains an explicit obligation input) and the `executors_running` delete paths

## Results

Not started.
