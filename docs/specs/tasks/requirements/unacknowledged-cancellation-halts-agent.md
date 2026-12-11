---
status: active
system: tasks
created: 2026-12-08
updated: 2026-12-11
owners:
  - kandev
---
# Unacknowledged Cancellation Halts the Agent Requirements

This file holds REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002 (criteria 002.1 to 002.13); the next free criterion number is 002.14.

## Overview

This requirement extends [cancelled turn completion](workflow-cancelled-turn-completion.md): when a turn cancellation is not acknowledged, the agent process itself must stop.

## Requirements

### REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002: Unacknowledged cancellation halts the agent

**Intent:** An unacknowledged cancellation must still end the agent's work.

For ACP v1, exact stop applies when a captured RPC exceeds the cancel grace
or a prompt or cancel write is fenced as broken, not on lost completion alone. ACP v2
and native no-RPC work keep existing cancellation. Criteria 002.1 to 002.8, 002.10 and
002.12 apply to qualified launches (standalone, contained, exact-stop flag on;
a draft-write failure, proof-store failure or closed admission latch falls back to legacy cancel with a warning)
and preserve the workspace and sibling executions; 002.11 and 002.13 are installation-wide (releases before the WO-00 gate stay unprotected).

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.1:** When a turn
  cancellation is unacknowledged or the peer fences a broken write, the
  system shall stop that agent execution's process before settlement, for
  every source reaching the shared cancellation operation.
- **AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.2:** When that stop
  succeeds, the system shall settle the session as `WAITING_FOR_INPUT`, close
  only the captured turn, retain the resume identity (reset clears it) and not
  mark it `CANCELLED` or `FAILED`. An explicit cancellation also records one
  status message, keeps queued messages parked and applies the cancellation
  workflow policy; a silent source (peer, clarification, continuation, Send
  now) records neither and dispatches its replacement after the stop.
- **AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.3:** After stop, the next
  prompt shall resume the same session through normal delivery admission.
- **AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.4:** After an unacknowledged
  cancellation, output or completion from the abandoned execution shall not
  return the session to `RUNNING` or the task to `IN_PROGRESS`, complete the
  turn or settle the session, and no prompt or steer shall be dispatched into
  it, before confirmed stop and after restart.
- **AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.5:** When a turn
  cancellation is acknowledged, the agent process keeps running and the
  cancellation settles as before.
- **AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.6:** When the agent stop
  fails or cannot be confirmed (including during another teardown of the same
  execution), the cancellation shall fail, its pending progress clear, the
  cancel control remain available, and a retry reattempt or reconfirm it.
- **AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.7:** Desktop and phone
  composers shall show the existing cancelling state until the stop and
  reconciliation finish, then the idle composer, with no new composer control or copy.
- **AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.8:** While an unacknowledged or retryable
  cancellation is unfinished, deleting, archiving, resetting context or
  environment, rebinding, restarting the agent process or switching its model,
  restoring a backup or factory resetting shall be refused as cancellation in
  progress; backend restart and strict upgrade are allowed and settle through
  recovery. An authenticated user session or task Stop over the stop actions
  (UI or token client) lifts it; agent.stop, MCP and external API stops do not.
- **AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.9:** Other launches and older
  peers keep the existing cancel and escalation without regression.
- **AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.10:** Exact stop also ends contained
  background work, reconciled as terminated or unknown.

- **AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.11:** While the downgrade
  guard holds (an intent, obligation or live or undrained protected stream),
  downgrade-type in-app updates shall be refused
  with a typed, localized "stop agents and drain" error; strict upgrades proceed, and an explicit
  operator override forfeits the unfinished state.
- **AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.12:** Session or task Stop
  may supersede an unfinished cancellation and shall record in the backend
  log that process exit is unverified when it could not be proven.
- **AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.13:** A binary containing the
  WO-00 gate but supporting a lower enforcement level shall refuse to start or run maintenance
  against a store holding it; restore and factory reset are refused while an
  intent or obligation is unfinished, with a bounded-forfeit or
  `accept-downgrade` escape.
Passthrough and pre-send disconnect keep their behavior.
See the [exact stop](../system-design/unacknowledged-cancellation-stop.md) and
[scope](../system-design/unacknowledged-cancellation-scope.md) designs.
