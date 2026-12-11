---
status: current
system: tasks
requirements:
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002
updated: 2026-12-11
---

# Exact agent stop: fences, callers and restore

This design completes the [exact agent stop design](unacknowledged-cancellation-stop.md) and its [scope design](unacknowledged-cancellation-scope.md). It owns the writer and permission fences, the ACP SDK option scope, the stop-API caller classification, the reap-proof mirror, the PostgreSQL lock health and the restore, reset and update rules.

## ACP session mutations and permissions

While an intent or quarantine exists, the backend refuses the ACP stream session-mutating actions (`agent.session.new`, `load`, `fork`, `resume`, `reset`, `set_mode`, `set_model`, `set_config_option`, `authenticate`) and the permission responses (`agent.permissions.respond`, `resolve`, `cancel`) with `cancellation_in_progress`, since they write on the same ACP writer and can change the native session whose resume identity must be retained or let the abandoned turn run new tools. At exact admission the peer stops auto-approving and answers `session/request_permission` for the frozen binding as cancelled, so a tool the abandoned turn starts after a committed timeout, `write_broken` or pending-unknown outcome is not approved (the incident approved one 15 seconds after the cancel). One table-driven test covers the actions, and a WO-01 regression covers a permission request after a committed timeout.

## ACP SDK option scope

The SDK option suppresses the SDK-originated `session/cancel` and `$/cancel_request` and retains pending entries only for `session/prompt` cohort members. `session/load`, `set_mode`, `set_model`, `authenticate`, `new` and every other request keep the base cleanup and `$/cancel_request`, so no pending map leaks; a WO-01 test asserts that a timed-out non-prompt request is cleaned up.

## Stop-API callers

The external management `StopTaskSession` and MCP `stop_task_session_kandev` are turn cancels (they require `expected_turn_id` and call `CancelAuthorizedTurn`), so they are cancellation sources: they validate the expected turn against the captured turn and join it or return a typed `cancellation_in_progress`. MCP `stop_task_kandev` (`StopTaskForCoordinator`) is non-superseding and refuses with `CONFLICT`/`cancellation_in_progress`, covered by the conflict mapping test. Only `orchestrator.stop` and `session.stop` (UI session or task Stop) supersede; WS `agent.stop` is refused.

## Stream qualification at admission

The durable stream is admitted before ACP initialize, so its policy depends only on inputs known then: standalone runtime, agentctl capability, a contained process generation and the flag. Every such stream is proof-required, including ACP v2 and legacy-adapter launches (their ACK/release behavior changes and they hold the downgrade marker; their cancel stays unchanged). Exact-cancel admission requires the execution's current stream to be proof-required, otherwise cancel stays legacy with no intent. A later v2-to-v1 fallback never changes the stream policy. A WO-01 test covers a legacy-admitted stream followed by a v2-to-v1 fallback.

## Projection inputs

Summary DTO rows and any input without `cancellation_epoch` and `cancellation_retryable` never change cancellation fields in the web merge; only full-tuple inputs (boot, REST detail, session-subscription snapshots and the live `session.cancellation_changed`) do. `task_session_summary_projection.go` and `boot_state_task_detail.go` are in the WO-02 and WO-03 file lists.

## Stall recovery on qualified launches

AC-AGENTS-AGENT-STALL-RECOVERY-001.14 concerns missing confirmation. On a qualified launch a reap-proven exact stop is confirmation, so the cancel-then-kill stall specs keep their original uncertain assertions on the `forceUnqualified` shard and gain separate qualified-path tests (desktop and mobile) asserting `WAITING_FOR_INPUT` with no uncertain recovery.

## Duplicate subscribe

A duplicate `session.subscribe` answers with a marked notification carrying only the cancellation tuple, `snapshot` and `subscription_generation` (no git, model or command replay), which amends the bounded task status delivery rule that a duplicate only acknowledges; `TestHandleSessionSubscribe_DuplicateDoesNotReplaySnapshot` is updated to assert no full replay plus the marked tuple.

## Graceful shutdown with survival on

Graceful shutdown with survival on first runs the bounded stop-exact (leaf kill plus receipt) for intents whose outcome already authorizes it (committed timeout or `write_broken`) before detaching; only draft and pending-unknown intents detach with their pins. `TestExactAgentStopGracefulRestartWithSurvivalOff` gains this case in a survival-on variant.

## Flag metadata

`features.exactAgentStop` is registered `RestartRequired: true, Mutable: true` (the standard admin override and rollout path apply), so the per-launch carrier only sees a value change after a restart.

## Flag carrier

The flag value travels with each instance or agent launch request (not only the controller startup config), because a surviving controller keeps its spawn-time config; a mismatch is capability-incompatible and the launch is unqualified. `TestExactCancelFlagOffNegotiatesLegacy` includes a survival-on flag flip.

## Leaf-vanished proof

A typed leaf-vanished proof is accepted by survival-off recovery and the replacement sweep when the boot ID and delegated-root identity match and the persisted leaf path is absent or now names a different cgroup ID. A populated cgroup cannot be removed (`EBUSY`) and cgroup IDs are not reused within a boot, so this is sound after an unclean controller death where systemd pruned the empty leaf. `TestExactAgentStopSurvivalOffCheckpoints` covers a controller SIGKILL plus leaf pruning.

## Messages during the prompt fence

While the prompt fence is closed (including the retryable `WAITING_FOR_INPUT` window), queue admission is unchanged: MCP `message_task_kandev` (queued delivery) and the external follow-up still enqueue, as they do for a running session. Only the queue drain and dispatch wait for the fence to clear. After an explicit cancel the queued messages stay parked (AC-002.2, `PauseAutoRunIfPending`); after a silent source the replacement or queue dispatches under the source's rule. While the fence is closed an MCP or external send to an idle target (including the retryable `WAITING_FOR_INPUT` window, which today direct-dispatches) goes to the queue: the fence is checked before the state switch and its refusal is classified as a retryable recovery-guard error so the existing re-queue applies, never `INTERNAL_ERROR`. Queued entries admitted in the retryable window are paused by the final settlement's `PauseAutoRunIfPending` re-evaluation (stop design step 3, explicit owners only). True direct-dispatch entries (`message.add` from another client) are rejected with the typed `cancellation_in_progress` conflict, and workflow auto-start waits. A regression enqueues an MCP and an external message in both the barrier-held window and the retryable idle window and sends a direct message during each.

## Epoch keys

`kandev_meta` holds one store epoch, `exact_cancel_store_epoch` (distinct from the projection `cancellation_epoch`). WO-00 owns the key and the advance and writes `exact_cancel_epoch_cause.<epoch>=accept_downgrade` in the same transaction as the advance and the marker clear; a missing cause key is treated as a forfeit (never restored-unverifiable). A restore and an `accept-downgrade` each advance it, and every intent, obligation and protected-stream row records the epoch current at creation. At startup a WO-01/02 binary supersedes every row older than the current epoch, unconditionally and without resuming settlement effects (status message, workflow move, `WAITING_FOR_INPUT` write); a matching receipt or live peer may only retire a pin-finalization obligation. A forfeited row is therefore terminal on a later re-upgrade, but its pin is not abandoned: for rows forfeited by `accept-downgrade` (not restore, where the predicate refuses while a pin may exist), the startup runs a forfeit-release handshake. It authenticates to the recorded controller and `cgroup.kill`s the bound leaf, writes the leaf receipt, and unpins under a token of a forfeit kind minted from the forfeit record and bound to (installation, controller, instance, manager and process generation, operation/sequence); a dead controller is covered by leaf receipts and the owner-death sweep. A session then resumes normally (WO-02 regression: survival on, `accept-downgrade`, re-upgrade, pin released, leaf empty, controller reclaimable, session resumes). Restore writes `exact_cancel_epoch_cause.k=restore` for every k in (staged epoch, max(live, staged) + 1] into the staged file, so the installed file has no gap, and startup classifies a row by the newest advance after the row's epoch, a restore cause winning (a test restores a snapshot below the live epoch after a prior restore and after a prior `accept-downgrade`, asserting restored-unverifiable and no forfeit handshake). Each advance is recorded in an append-only epoch-to-cause log kept as `kandev_meta` rows (one `exact_cancel_epoch_cause.<epoch>` key per advance, so no table or migration is needed, which `ensureMetaTable` guarantees even in a pre-WO-02 snapshot) in the same transaction (restore writes it into the staged file too; a test restores a pre-WO-02 snapshot), and startup classifies a row older than the epoch by that log: an `accept-downgrade` cause runs the forfeit-release handshake, a restore cause is restored-unverifiable. An authenticated "no such pin or operation" reply from the recorded controller counts as a completed release. Restore calls `EnsureMetaTable` on the staged handle (a snapshot without `kandev_meta` is covered by a test), then writes the advance into the staged `.new` file before `verifySnapshot` (journal mode DELETE or `wal_checkpoint(TRUNCATE)` plus close, asserting no `.new-wal` or `.new-journal` sidecar remains, so the integrity check and hash cover the final bytes) and before `replaceDatabase`, with value max(live epoch, staged epoch) + 1, since the live file is overwritten; a test reads the epoch from the installed database file and asserts the restored rows' epoch is below it. Tests: restore, then restart with survival on and off; newer binary, then `accept-downgrade` from a WO-00 binary, then re-upgrade.

## Draft-write failure

An intent draft-write failure happens before any peer contact, so the cancel falls back to legacy cancel exactly like an unavailable proof store; nothing has been sent.

## Gate scope

The destructive, restart, rebind, direct-send and agent.stop refusals apply while an intent is unacknowledged, quarantined, pending-unknown or retryable (committed timeout, `write_broken`, failed settlement). An acknowledged cancel holds only the reclaim pin: its pin-finalization obligation continues in the background and survives session deletion through the keyed table, so it never turns into a user-visible refusal; the restore, reset and update predicates still count it because they would destroy its proof. Repository delete paths preserve rows bound to a pin-finalization obligation instead of refusing, and the user Stop escape applies only in the Gate-scope states. A shared `cancellation_in_progress` code-to-i18n mapping in every supported locale (plan inventory, WO-03 component tests) shows localized copy on every web surface instead of raw backend text.

## Superseded entries

A token-bearing supersession kill writes the leaf receipt and then runs the same receipt-based pin finalization. The superseded entry is then terminal: it is excluded from the Gate scope, the downgrade marker and the restore and reset predicates, and the marker is recomputed in that transaction. WO-02 regressions: Stop supersession then restore and factory reset succeed; supersession plus drain clears the marker and a WO-00 binary boots.

## Superseded without exit proof

A supersession whose kill or receipt cannot be proven becomes `superseded-unverified`: it counts in the restore, reset and marker predicates, refuses a relaunch into the same workspace until the leaf is proven empty, and is retried by startup recovery and by the next Stop; the escape is `accept-downgrade` or a later successful Stop. A WO-02 test covers an unprovable supersession kill.

## Deletion with a pinned generation

Deletion and archive teardown of an execution with a pin-only obligation first run the same finalize-then-stop step as Stop (bounded wait for the receipt-based unpin, then the normal stop); if the pin cannot be finalized, a deferred stop owned by the obligation runs when finalization completes, so the agent never outlives its deleted task. The deletion test asserts the process exits.

## Updater helper contract

The backend writes a marker snapshot file into the intent directory (so the helper needs no database access), the helper writes an outcome file on every exit path, and if the unit is gone with no outcome after a bound the latch is released with a WARN. `service_self_update.go` and `updates/apply.go` carry this, and a test kills the helper without an outcome.

## Stuck obligation escape

Restore and factory reset count pin-only obligations, so a stalled acknowledged finalization could refuse them after the session is gone. A pin-only obligation whose controller is unreachable is forfeited after a bounded finalization timeout (10 minutes from the obligation's creation, checked at startup and by a live sweep), where forfeit only stops it refusing user operations: it keeps counting in the restore, reset and marker predicates, and the backend keeps retrying a non-killing receipt-based unpin whenever the recorded controller becomes reachable; restore and reset run that unpin for reachable controllers and otherwise refuse (escape: `accept-downgrade` plus a survival-off restart or controller stop), and carry the forfeited row through (never dropped while its pin may exist) (the leaf-killing forfeit kind is never used for pin-only obligations, since the agent is healthy); a survival-on regression covers unreachable past the timeout, then reachable: pin released, no agent killed, a later Stop succeeds, controller reclaimable, and the operator escape is `kandev maintenance accept-downgrade` followed by a restart; the public docs say so.

## Draft failure and latch release

An intent draft-write failure, an unavailable proof store or a closed admission latch makes a user Cancel fall back to legacy cancel (nothing was sent to the peer), with a WARN log and a metric so the fallback is observable; this is a carve-out in the REQ-002 qualification. The updater latch follows the Updater admission rules below, with a test. The restore and reset admission guard applies only when the protected drain set is non-empty or the flag is on, so flag-off launches and prompts are unchanged during staging.

## Dead-harness drain

At startup recovery, a protected stream whose harness is proven dead (leaf receipt, leaf-vanished proof, a changed boot ID or no instance after survival-off exit) is recorded drained after its journal recovers, or recorded forfeited (evidence-only) when the journal is lost, blocked or never resumed, so a crash cannot hold the downgrade marker indefinitely. A survival-off crash test boots a WO-00 binary afterwards without deleting sessions; journal-recovered, journal-lost and never-resumed cases are covered.

## Retention exclusion

Offline maintenance retention excludes streams and delivery evidence bound to an unfinished intent or obligation from candidate selection (repository test).

## Requirement mapping

AC-002.1 to .6: stop design; AC-002.7: UI design; AC-002.8: Gate scope and scope design; AC-002.9: scope design; AC-002.10: scope design (background work); AC-002.11 and AC-002.13: Updater admission, the scope design downgrade guard, WO-00 and the restore and reset section; AC-002.12: scope design (Stop outcome). AC-002.2 and AC-002.8 bundle explicit versus silent settlement and the refused-operation list, each tested per source and operation.

## Accept-downgrade with survival on

The newer-binary `accept-downgrade` first runs the forfeit-release (leaf kill and unpin) for reachable pinned controllers before clearing the marker; where a controller is unreachable, the operator documentation requires a survival-off restart or a controller stop before downgrading.

## Updater admission

The updater refusal is a synchronous `applyPreflight` 409 carrying `error_code: downgrade_blocked_by_active_agents` (never a job failure, which would surface as the generic helper error). For a non-strict target the marker check and the latch close are one critical section under `K_marker` (in the backend; on SQLite an in-process mutex held across the marker transaction and the latch close), so no admission lands between them; a strict upgrade never closes the latch. The latch is released on every `Apply` error return (preflight refusal, intent write, run). After the helper has been launched, the latch is never released by timeout: it is held until the backend exits, or until the helper is observed terminated without a swap (its unit inactive or its apply intent cleared) and the helper's recorded outcome is failure or abort; the TTL then only expires the apply guard, not the latch. The swap is fenced by the helper's own marker read, which the latch makes sufficient. A test places an admission and a TTL expiry exactly between the helper's check and its swap. Closed-latch admission always means one thing: the protected policy is declined and the launch or resume continues as a legacy stream (unqualified for that launch), and that session keeps legacy cancel for its whole harness lifetime (a stated plan risk); only the restore and reset job guard refuses launches. The helper cannot take the ownership lock, which the running backend holds until restart, so it reads the marker unlocked just before swapping binaries and aborts if set; the latch already prevents a later admission. `TestUpdaterRefusesDowngradeWithMarker` covers an admission between preflight and handoff.

## Plugin-managed stops

Plugin disable, uninstall, approval revocation, `SetManagedPaused`, `DeleteManaged` and the managed-input stop reach `StopTaskForCoordinator` or `StopExecution` and are non-superseding: while a cancellation is unfinished they return the typed `cancellation_in_progress` conflict, which the plugin service surfaces without setting a plugin error status or leaving a half-applied uninstall (the operation is retryable). The managed-input interrupt is a cancellation source (silent, expected-turn validated), not a stop. The dispositions and conflict-mapping tests include them.

## Updater refusal copy

The in-app updater refusal is a typed error code (`downgrade_blocked_by_active_agents`) carried as `error_code` by `system/updates/handler.go` (the 409 body gains it) and mapped to localized copy in every supported locale in `use-self-update.ts` through `ApiError.errorCode`, never the raw backend message. The copy is in the plan inventory.

## Cancellation consumers

Control surfaces use the full tuple: composer Cancel and idle retry, the Quick Chat palette Cancel (offered while pending-or-working and while retryable) and the stall-notice Cancel turn action (same rule), queue controls and queue automation pills (disabled while pending, enabled while retryable), and `use-continue-turn-error`. The kanban and drawer progress status ("cancelling") is display-only and may be seeded from the legacy summary pair (`use-workflow-step-progress.ts`, `task-management-drawer.tsx`) so summary-hydrated sessions keep it; it is replaced by the full tuple once a snapshot arrives. WO-03 lists each consumer with a component test for pending, retryable and summary-only hydration.

## Projection inputs fallback

The backend keeps emitting the legacy summary pair (`cancellation_pending`, `cancellation_revision`) and the web ignores it for cancellation controls and state, using it only to seed the display-only kanban and drawer status. The REST fallback hydrates through the full task detail handler in `task_http_handlers.go`, never a summary list.

## Token kinds

The agentctl token kinds are a closed set. Supersession is minted only in the `orchestrator.stop` and `session.stop` handlers; forfeit is minted only by startup forfeit classification and unlocks the leaf kill and unpin of its own operation. Retained-owner dispose needs no token (it follows a receipt-based unpin). `TestExactAgentStopAuthorityTokenBinding` covers every kind and refuses a kind used outside its mint point.

## Flag-off on live streams

When the flag is turned off, a protected stream without an intent or pin re-admits as legacy only at a new stream boundary (next harness generation or incarnation) after the old stream is proven settled, never on a reconnect of the same stream, which keeps proof-required; a stream with an intent or pin keeps its policy until it drains. The operator procedure for an immediate rollback of running agents (stop agents, drain, then downgrade or override) is in the public docs. `TestExactCancelFlagOffNegotiatesLegacy` has a survival-on flag-off case asserting this.

## Reap-proof mirror

The mirrored reap proof lives in the keyed obligation entry (keyed by operation and process), never in `executors_running`, which keeps only attachment and the resume token and is replaced by a successor upsert.

## PostgreSQL lock health

On PostgreSQL every marker- or epoch-relevant transaction (marker set and clear, intent CAS, stream admission, state transitions) first takes an exclusive `pg_advisory_xact_lock(K_marker)` before it evaluates the predicate or reads the epoch, and the override's forfeit transaction takes it too, since READ COMMITTED alone would let a clear commit marker=0 over a concurrent uncommitted admission. WO-02 owns lock-health detection and a concurrent set/clear test on PostgreSQL.

`K_presence`, the shared session-level advisory lock held on one dedicated non-pool connection per backend (never from the shared pool, so `database.maxConns=1` cannot starve marker transactions) (the override takes it with a fail-fast exclusive `pg_try_advisory_lock`), is a different key from `K_marker`, so a backend's marker transactions never block on its own presence lock (a test proves two marker transactions in one backend proceed). The backend detects its loss (connection error hook plus a periodic `pg_locks` self-check) and re-acquires before any further marker-relevant admission, or fails closed by refusing new intents and protected streams. The detection gap is fenced rather than trusted: the override advances the epoch in the same transaction that forfeits, and every intent CAS, protected-stream admission, obligation or stream state transition and marker write reads the epoch under the same transaction and fails closed if it differs from the value read at boot, so a backend whose lock was lost can neither admit nor settle nor re-set the marker on forfeited rows, and its rows are superseded at the next startup. The PostgreSQL override additionally requires an explicit `--no-running-backends` confirmation. A test races the override against an immediate connection loss.

## Restore, reset and in-app update

In-app backup restore (`system/backups` `Restore`) replaces the live store, including the marker and every keyed row, so it and factory reset use one predicate: any intent or pin-finalization obligation (the proof the replacement would destroy). Running streams do not refuse them, but neither job may leave a protected stream live: both jobs, still under the latch and as the last refusable step (after restore's staged write, verify and retention-source steps; the retention import is additive and idempotent, so a refusal leaves only harmless imported sources), run a non-detaching drain stop under a distinct typed drain authority (see below) of only the executions with an admitted protected stream (qualified standalone, flag on), skipping the drain entirely when none exists so every other runtime and flag-off launch keeps the base quiesce and detach, each writing the SQL drained record, since reset's `OrchestratorShutdown` stops no agent and restore's quiesce would detach survival-on agents. The drain authority does not set `shuttingDown`, keeps the turn-change checkpoint, does not detach and grants no pin or intent supersession. A closed latch refuses protected-stream admission but an intent CAS under it falls back to legacy cancel (REQ-002 carve-out). A job-held admission guard refuses every agent launch, resume and dispatch admission on all runtimes, and closed-latch protected-stream admission is declined (the launch continues as legacy, an intent CAS falls back to legacy cancel), from latch close until the job ends or reopens, so nothing relaunches before the destructive step. If any stream cannot be proven drained the job refuses with `cancellation_in_progress`, no health mark is set, the stopped agents stay stopped and resumable, and the latch reopens. Each refuses at request admission for fast feedback and re-evaluates inside the job after closing an in-process exact-cancel admission latch. The latch is consulted under the same lock or transaction as every intent CAS and protected-stream admission from every source (WS handlers, watchdog, workflow reset, plugin, coordinator, continuation, agentctl stream admission), and the job drains in-flight admissions before evaluating the predicate; `PersistenceUnavailable()` alone does not block them. The check runs immediately after `maintenance.ForPool(...).Acquire` in `runRestore` and after `requireSQLiteMaintenance` (which follows Acquire) in `runFactoryReset`, before `writeStagedRestore`, `restoreRetentionSources`, `PersistenceUnavailable`, `InvalidateDatabase` and `OrchestratorShutdown` (`ensureSQLiteRestore` runs at admission and again after the health mark, so it is not the anchor), so no health mark needs reversing; a refusal only reopens the latch; a refusal returns `cancellation_in_progress`. Factory reset explicitly deletes the marker key and control-state receipts and clears the intent store only after that check passes (kandev_meta survives its drop loop; the epoch and cause keys are kept so the epoch stays monotonic), and restore ends in `restart_required` with no database handle, so it advances the store epoch in the staged file (Epoch keys) and the marker recompute and obligation reconciliation run at the next startup. At that startup, every intent, obligation and stream row older than the current epoch is classified restored-unverifiable and superseded without claiming success (the forfeit record is reused), so the session is unfenced and retryable and the marker is recomputed (WO-02 owns it, with a test that restores a snapshot holding an intent and a set marker and boots unfenced). The in-app updater (`system/updates`) consults the downgrade marker predicate (not the intent predicate): while the marker is set it refuses any target that is not a strict numeric upgrade (channel returns and nightly swaps included), reports its own outcome, "stop agents and drain" (not `cancellation_in_progress`), through the API and updates UI, and does not apply. Public docs say so.
