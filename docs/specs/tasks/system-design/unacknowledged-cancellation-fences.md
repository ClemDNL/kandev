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

## Epoch keys

`kandev_meta` holds an exact-cancel epoch. A restore and an `accept-downgrade` each advance it (a WO-00 binary writes a generic advance), and every intent, obligation and protected-stream row records the epoch current at creation. At startup a WO-01/02 binary supersedes every row older than the current epoch without resuming its settlement effects, so a forfeited row is terminal on a later re-upgrade. Tests: restore, then restart with survival on and off; newer binary, then `accept-downgrade` from a WO-00 binary, then re-upgrade.

## Reap-proof mirror

The mirrored reap proof lives in the keyed obligation entry (keyed by operation and process), never in `executors_running`, which keeps only attachment and the resume token and is replaced by a successor upsert.

## PostgreSQL lock health

The advisory lock is session-level on one pinned connection. The backend detects its loss (connection error hook plus a periodic `pg_locks` self-check) and re-acquires before any further marker-relevant admission, or fails closed by refusing new intents and protected streams. The detection gap is fenced rather than trusted: the override advances the epoch in the same transaction that forfeits, and every intent CAS and protected-stream admission reads the epoch under the same transaction and fails closed if it differs from the value read at boot, so work admitted by a backend whose lock was lost cannot proceed unforfeited, and its rows are superseded at the next epoch check. The PostgreSQL override additionally requires an explicit `--no-running-backends` confirmation. A test races the override against an immediate connection loss.

## Restore, reset and in-app update

In-app backup restore (`system/backups` `Restore`) replaces the live store, including the marker and every keyed row, so it and factory reset use one predicate: any intent or pin-finalization obligation (the proof the replacement would destroy). Running streams do not refuse them, but neither job may leave a protected stream live: after the predicate passes and still under the latch, both jobs run a non-detaching stop of every agent with the shutdown authority (survival-on detach is overridden, since reset's `OrchestratorShutdown` stops no agent and restore's quiesce would detach), each writing the SQL drained record. If any stream cannot be proven drained the job refuses and reopens the latch before any health mark. Each refuses at request admission for fast feedback and re-evaluates inside the job after closing an in-process exact-cancel admission latch. The latch is consulted under the same lock or transaction as every intent CAS and protected-stream admission from every source (WS handlers, watchdog, workflow reset, plugin, coordinator, continuation, agentctl stream admission), and the job drains in-flight admissions before evaluating the predicate; `PersistenceUnavailable()` alone does not block them. The check runs immediately after `maintenance.ForPool(...).Acquire` in `runRestore` and `runFactoryReset`, before `writeStagedRestore`, `restoreRetentionSources`, `PersistenceUnavailable`, `InvalidateDatabase` and `OrchestratorShutdown` (`ensureSQLiteRestore` runs at admission and again after the health mark, so it is not the anchor), so no health mark needs reversing; a refusal only reopens the latch; a refusal returns `cancellation_in_progress`. Factory reset clears the intent store, marker and receipts only after that check passes, and restore ends in `restart_required` with no database handle, so it records a restore-epoch key in `kandev_meta` and the marker recompute and obligation reconciliation run at the next startup. At that startup, every intent, obligation and stream row older than the current epoch is classified restored-unverifiable and superseded without claiming success (the forfeit record is reused), except where the live peer positively reports the exact pin and operation or a matching control-state receipt exists (installation, controller or boot matching is not enough, since a surviving controller matches all three), so the session is unfenced and retryable and the marker is recomputed (WO-02 owns it, with a test that restores a snapshot holding an intent and a set marker and boots unfenced). The in-app updater (`system/updates`) consults the downgrade marker predicate (not the intent predicate): while the marker is set it refuses any target that is not a strict numeric upgrade (channel returns and nightly swaps included), reports its own outcome, "stop agents and drain" (not `cancellation_in_progress`), through the API and updates UI, and does not apply. Public docs say so.
