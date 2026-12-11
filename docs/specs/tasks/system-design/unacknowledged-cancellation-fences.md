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

Summary DTO rows and any input without `cancellation_epoch` and `cancellation_retryable` never change cancellation fields in the web merge; only full-tuple inputs (boot, REST detail, session-subscription snapshots) do. `task_session_summary_projection.go` and `boot_state_task_detail.go` are in the WO-02 and WO-03 file lists.

## Stall recovery on qualified launches

AC-AGENTS-AGENT-STALL-RECOVERY-001.14 concerns missing confirmation. On a qualified launch a reap-proven exact stop is confirmation, so the cancel-then-kill stall specs keep their original uncertain assertions on the `forceUnqualified` shard and gain separate qualified-path tests (desktop and mobile) asserting `WAITING_FOR_INPUT` with no uncertain recovery.

## Leaf-vanished proof

A typed leaf-vanished proof is accepted by survival-off recovery and the replacement sweep when the boot ID and delegated-root identity match and the persisted leaf path is absent or now names a different cgroup ID. A populated cgroup cannot be removed (`EBUSY`) and cgroup IDs are not reused within a boot, so this is sound after an unclean controller death where systemd pruned the empty leaf. `TestExactAgentStopSurvivalOffCheckpoints` covers a controller SIGKILL plus leaf pruning.

## Messages during the prompt fence

While the prompt fence is closed (including the retryable `WAITING_FOR_INPUT` window), queue admission is unchanged: MCP `message_task_kandev` (queued delivery) and the external follow-up still enqueue, as they do for a running session. Only the queue drain and dispatch wait for the fence to clear. After an explicit cancel the queued messages stay parked (AC-002.2, `PauseAutoRunIfPending`); after a silent source the replacement or queue dispatches under the source's rule. True direct-dispatch entries (`message.add` from another client) are rejected with the typed `cancellation_in_progress` conflict, and workflow auto-start waits. A regression enqueues an MCP and an external message and sends a direct message during the barrier-held window.

## Projection inputs

Summary DTO rows and any input without `cancellation_epoch` and `cancellation_retryable` never change cancellation fields in the web merge; only full-tuple inputs (boot, REST detail, session-subscription snapshots) do. `task_session_summary_projection.go` and `boot_state_task_detail.go` are in the WO-02 and WO-03 file lists.

## Leaf-vanished proof

A typed leaf-vanished proof is accepted by survival-off recovery and the replacement sweep when the boot ID and delegated-root identity match and the persisted leaf path is absent or now names a different cgroup ID. A populated cgroup cannot be removed (`EBUSY`) and cgroup IDs are not reused within a boot, so this is sound after an unclean controller death where systemd pruned the empty leaf. `TestExactAgentStopSurvivalOffCheckpoints` covers a controller SIGKILL plus leaf pruning.

## Messages during the prompt fence

While the prompt fence is closed (including the retryable `WAITING_FOR_INPUT` window), every direct dispatch path (`message.add` from another client, MCP `message_task_kandev`, the external API message send) is rejected with the typed `cancellation_in_progress` conflict, matching today's rejection of sends to a running session (`checkSessionPromptable`), and workflow auto-start waits. Nothing is parked, so the explicit-cancel `PauseAutoRunIfPending` rule that keeps queued messages parked is untouched. A regression sends a peer and an API message during the barrier-held window.

## Epoch keys

`kandev_meta` holds one store epoch, `exact_cancel_store_epoch` (distinct from the projection `cancellation_epoch`). WO-00 owns the key and a generic advance. A restore and an `accept-downgrade` each advance it, and every intent, obligation and protected-stream row records the epoch current at creation. At startup a WO-01/02 binary supersedes every row older than the current epoch, unconditionally and without resuming settlement effects (status message, workflow move, `WAITING_FOR_INPUT` write); a matching receipt or live peer may only retire a pin-finalization obligation. A forfeited row is therefore terminal on a later re-upgrade, but its pin is not abandoned: for rows forfeited by `accept-downgrade` or PostgreSQL lock loss (not restore, where the predicate guarantees no pin), the startup runs a forfeit-release handshake. It authenticates to the recorded controller and `cgroup.kill`s the bound leaf, writes the leaf receipt, and unpins under a token of a forfeit kind minted from the forfeit record and bound to (installation, controller, instance, manager and process generation, operation/sequence); a dead controller is covered by leaf receipts and the owner-death sweep. A session then resumes normally (WO-02 regression: survival on, `accept-downgrade`, re-upgrade, pin released, leaf empty, controller reclaimable, session resumes). Each advance is recorded in an append-only epoch-to-cause log kept as `kandev_meta` rows (one `exact_cancel_epoch_cause.<epoch>` key per advance, so no table or migration is needed, which `ensureMetaTable` guarantees even in a pre-WO-02 snapshot) in the same transaction (restore writes it into the staged file too; a test restores a pre-WO-02 snapshot), and startup classifies a row older than the epoch by that log: an `accept-downgrade` or lock-loss cause runs the forfeit-release handshake, a restore cause is restored-unverifiable. An authenticated "no such pin or operation" reply from the recorded controller counts as a completed release. Restore writes the advance into the staged `.new` file before `verifySnapshot` (journal mode DELETE or `wal_checkpoint(TRUNCATE)` plus close, asserting no `.new-wal` or `.new-journal` sidecar remains, so the integrity check and hash cover the final bytes) and before `replaceDatabase`, with value max(live epoch, staged epoch) + 1, since the live file is overwritten; a test reads the epoch from the installed database file and asserts the restored rows' epoch is below it. Tests: restore, then restart with survival on and off; newer binary, then `accept-downgrade` from a WO-00 binary, then re-upgrade.

## Reap-proof mirror

The mirrored reap proof lives in the keyed obligation entry (keyed by operation and process), never in `executors_running`, which keeps only attachment and the resume token and is replaced by a successor upsert.

## PostgreSQL lock health

The advisory lock is session-level on one pinned connection. The backend detects its loss (connection error hook plus a periodic `pg_locks` self-check) and re-acquires before any further marker-relevant admission, or fails closed by refusing new intents and protected streams. The detection gap is fenced rather than trusted: the override advances the epoch in the same transaction that forfeits, and every intent CAS, protected-stream admission, obligation or stream state transition and marker write reads the epoch under the same transaction and fails closed if it differs from the value read at boot, so a backend whose lock was lost can neither admit nor settle nor re-set the marker on forfeited rows, and its rows are superseded at the next startup. The PostgreSQL override additionally requires an explicit `--no-running-backends` confirmation. A test races the override against an immediate connection loss.

## Restore, reset and in-app update

In-app backup restore (`system/backups` `Restore`) replaces the live store, including the marker and every keyed row, so it and factory reset use one predicate: any intent or pin-finalization obligation (the proof the replacement would destroy). Running streams do not refuse them, but neither job may leave a protected stream live: both jobs, still under the latch and as the last refusable step (after restore's staged write, verify and retention-source steps), run a non-detaching drain stop under a distinct typed drain authority (see below) of only the executions with an admitted protected stream (qualified standalone, flag on), skipping the drain entirely when none exists so every other runtime and flag-off launch keeps the base quiesce and detach, each writing the SQL drained record, since reset's `OrchestratorShutdown` stops no agent and restore's quiesce would detach survival-on agents. The drain authority does not set `shuttingDown`, keeps the turn-change checkpoint, does not detach and grants no pin or intent supersession. A job-held admission guard refuses every agent launch, resume and dispatch admission on all runtimes, and closed-latch protected admission refuses rather than falling back to legacy, from latch close until the job ends or reopens, so nothing relaunches before the destructive step. If any stream cannot be proven drained the job refuses with `cancellation_in_progress`, no health mark is set, the stopped agents stay stopped and resumable, and the latch reopens. Each refuses at request admission for fast feedback and re-evaluates inside the job after closing an in-process exact-cancel admission latch. The latch is consulted under the same lock or transaction as every intent CAS and protected-stream admission from every source (WS handlers, watchdog, workflow reset, plugin, coordinator, continuation, agentctl stream admission), and the job drains in-flight admissions before evaluating the predicate; `PersistenceUnavailable()` alone does not block them. The check runs immediately after `maintenance.ForPool(...).Acquire` in `runRestore` and `runFactoryReset`, before `writeStagedRestore`, `restoreRetentionSources`, `PersistenceUnavailable`, `InvalidateDatabase` and `OrchestratorShutdown` (`ensureSQLiteRestore` runs at admission and again after the health mark, so it is not the anchor), so no health mark needs reversing; a refusal only reopens the latch; a refusal returns `cancellation_in_progress`. Factory reset clears the intent store, marker and receipts only after that check passes, and restore ends in `restart_required` with no database handle, so it advances the store epoch in the staged file (Epoch keys) and the marker recompute and obligation reconciliation run at the next startup. At that startup, every intent, obligation and stream row older than the current epoch is classified restored-unverifiable and superseded without claiming success (the forfeit record is reused), so the session is unfenced and retryable and the marker is recomputed (WO-02 owns it, with a test that restores a snapshot holding an intent and a set marker and boots unfenced). The in-app updater (`system/updates`) consults the downgrade marker predicate (not the intent predicate): while the marker is set it refuses any target that is not a strict numeric upgrade (channel returns and nightly swaps included), reports its own outcome, "stop agents and drain" (not `cancellation_in_progress`), through the API and updates UI, and does not apply. Public docs say so.
