---
status: active
system: ui
created: 2026-08-03
updated: 2026-12-11
owners:
  - kandev
---
# Backend-owned cancel-turn progress Requirements

## Overview

Cancelling an agent turn can outlive the chat component or browser page that started it. Users need the cancel control to keep showing the real operation state after task navigation, a page reload, or opening the session in another tab, rather than treating one browser component as the source of truth.

## Requirements

### REQ-UI-CANCEL-TURN-PROGRESS-001: Backend-owned cancel-turn progress

**Intent:** Cancelling an agent turn can outlive the chat component or browser page that started it. Users need the cancel control to keep showing the real operation state after task navigation, a page reload, or opening the session in another tab, rather than treating one browser component as the source of truth.

#### Acceptance criteria

- **AC-UI-CANCEL-TURN-PROGRESS-001.1:** Activating turn cancellation immediately disables that session's cancel control and shows its existing progress animation.
- **AC-UI-CANCEL-TURN-PROGRESS-001.2:** Once the backend accepts the request, the backend owns whether cancellation is pending. Every client renders the same session-scoped state from backend hydration and live updates.
- **AC-UI-CANCEL-TURN-PROGRESS-001.3:** Pending progress survives task and session navigation, a full page reload, replacement of the browser tab, and a second tab while the same backend cancellation operation remains active.
- **AC-UI-CANCEL-TURN-PROGRESS-001.4:** Cancellation progress is isolated by session; cancelling one session does not animate or disable another session's control.
- **AC-UI-CANCEL-TURN-PROGRESS-001.5:** Repeated activation may send a duplicate transport request during a race, but the backend runs at most one cancellation operation for that session and keeps progress pending until the owning operation settles.
- **AC-UI-CANCEL-TURN-PROGRESS-001.6:** Success, reconciliation of a missing or unresponsive execution, rejection, or timeout clears the backend progress state. A still-running session becomes retryable after a failed attempt.
- **AC-UI-CANCEL-TURN-PROGRESS-001.7:** Desktop and mobile chat composers expose the same behavior through their shared cancel control.
- **AC-UI-CANCEL-TURN-PROGRESS-001.8:** **GIVEN** an agent turn is running, **WHEN** the user activates the cancel control, **THEN** the control is immediately disabled, shows progress, and the backend runs one guarded cancellation.


- **AC-UI-CANCEL-TURN-PROGRESS-001.9:** A starting, generating, or background-working session shall expose cancellation in task and Quick Chat composers, regardless of steering capability, queued messages, or empty input. An idle session without pending or retryable cancellation, or clarification, shall not expose it.
- **AC-UI-CANCEL-TURN-PROGRESS-001.10:** A connected clarification shall retain its cancel control. A clarification whose agent disconnected shall suppress that control, including when the session still reports running.
- **AC-UI-CANCEL-TURN-PROGRESS-001.11:** When Quick Chat is open, its active structured conversation shall own the palette's Cancel turn action. An underlying task or inactive chat shall not receive that action. Closing Quick Chat shall restore the task action when eligible. A terminal, setup tab, or idle conversation shall not expose an underlying task cancellation action.
- **AC-UI-CANCEL-TURN-PROGRESS-001.12:** Cancellation visibility shall not change direct-send, steering, or queue behavior, except that an unfinished exact cancellation keeps the cancel control in the idle send slot, disabled while pending and enabled while retryable (AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.6, 002.7). A direct send during the prompt fence is refused as cancellation in progress. Desktop and phone users shall reach cancellation without entering a message. The phone control shall have a touch target of at least 44 pixels in both dimensions and remain inside the composer.
- **AC-UI-CANCEL-TURN-PROGRESS-001.13:** When a cancel request reaches a fully idle session, such as one whose turn ended as the user clicked, the request shall succeed (unless a retryable unacknowledged cancellation owns it) without creating a turn, adding a **Turn cancelled** message, pausing Auto-run, or evaluating workflow completion. Progress shall clear normally.
- **AC-UI-CANCEL-TURN-PROGRESS-001.14:** After reconnect to a restarted backend,
  the authoritative cancellation snapshot shall replace the previous backend's
  progress even with a lower revision. Retired backend updates shall not
  override recovery progress or completion in the already-open composer.
- **AC-UI-CANCEL-TURN-PROGRESS-001.15:** If exact cancellation is retryable
  after the session becomes input-ready, the existing control shall offer
  retry even though the session is not working.

## Design and implementation

- [Cancel control availability design](../system-design/cancel-turn-availability.md)
- [Availability fix package](../../../plans/cancel-turn-availability/plan.md)
- [Stuck turn and queue delivery repair](../../../plans/stuck-turn-queue-delivery/plan.md)

## Migrated source detail

## Why

Cancelling an agent turn can outlive the chat component or browser page that started it. Users
need the cancel control to keep showing the real operation state after task navigation, a page
reload, or opening the session in another tab, rather than treating one browser component as the
source of truth.

Decision: [ADR-2026-08-03-backend-owned-cancellation-progress](../../../decisions/2026-08-03-backend-owned-cancellation-progress.md)

## What

- Activating turn cancellation immediately disables that session's cancel control and shows its
  existing progress animation.
- Once the backend accepts the request, the backend owns whether cancellation is pending. Every
  client renders the same session-scoped state from backend hydration and live updates.
- Pending progress survives task and session navigation, a full page reload, replacement of the
  browser tab, and a second tab while the same backend cancellation operation remains active.
- Cancellation progress is isolated by session; cancelling one session does not animate or disable
  another session's control.
- Repeated activation may send a duplicate transport request during a race, but the backend runs at
  most one cancellation operation for that session and keeps progress pending until the owning
  operation settles.
- Success, reconciliation of a missing or unresponsive execution, rejection, or timeout clears the
  backend progress state. A still-running session becomes retryable after a failed attempt.
- Desktop and mobile chat composers expose the same behavior through their shared cancel control.

## Data model

Cancellation progress is a backend runtime projection keyed by task-session ID:

- `cancellation_pending: boolean` is `true` while the orchestrator has an accepted cancellation
  operation for the session and `false` otherwise.
- `cancellation_revision: uint64` is a per-session generation scoped to a backend epoch. It increments on
  the first accepted reference (`0 → 1`), the final release (`1 → 0`) and every change of the retryable
  state; overlapping references do not create extra generations. The backend reads the boolean and revision atomically.
- `cancellation_retryable: boolean` is `true` while an owned exact cancellation is unfinished but retryable; `cancellation_epoch` is minted once per backend start and scopes revisions.
- The field is orthogonal to `TaskSession.state`; cancellation does not introduce a `CANCELLING`
  lifecycle state and the session remains `RUNNING` until the existing lifecycle reconciliation
  changes it.
- The projection is not itself durable. Reconstruct owned recovery from an
  exact persisted cancellation intent; expose no stale flag for an unowned
  attempt. Local optimism bridges initiation, not authoritative completion.

## API surface

- The existing `agent.cancel` WebSocket request remains
  `{ "session_id": string }`. Its success/error response continues to describe the completed
  cancellation attempt; request authorization and error codes do not change.
- Boot, REST, session-subscription snapshots and `session.cancellation_changed`
  carry `cancellation_pending`, `cancellation_retryable`,
  `cancellation_revision` and `cancellation_epoch`, always serializing `false` and `0` explicitly (no omitempty).
  Revisions order updates only within one backend epoch. The current
  authenticated session subscription establishes epoch changes for connected
  clients; delayed snapshots or events from a retired epoch cannot overwrite it.
  Keep progress session-scoped, not in task-switcher traffic. Summary DTOs keep the legacy pair; clients use it only to seed display-only kanban and drawer status.

## State machine

| State | Trigger | Result |
|---|---|---|
| Idle | An authorized `agent.cancel` request is accepted | Backend publishes pending and starts or joins the guarded cancellation operation. |
| Pending | The initiating page disconnects or reloads | No transition; the backend operation continues. |
| Pending | A duplicate request arrives | The existing operation remains the sole lifecycle cancellation; progress stays pending. |
| Pending | Cancellation succeeds or the backend reconciles a missing/unresponsive execution | Backend publishes idle after lifecycle, session, message, and turn reconciliation settle. |
| Pending | Cancellation fails or times out | Backend publishes idle, or retryable while an unacknowledged cancellation is unresolved, and the existing request error behavior remains visible to the initiating client. |

## Permissions

Invoking cancellation continues to use the existing session authorization check. Boot state, REST
session reads, session subscriptions, and live cancellation notifications retain their existing
workspace/session visibility rules.

## Failure modes

- If the WebSocket is unavailable before the backend accepts the request, the optimistic browser
  flag clears on request failure and no backend pending state is created.
- If the initiating page disconnects after acceptance, cancellation continues independently of the
  request connection. A replacement page hydrates the backend state.
- If a live cancellation notification is missed, the next boot payload, REST session read, or
  session-subscription snapshot repairs the client.
- If cancellation fails or reaches its lifecycle timeout, the backend clears pending in all exit
  paths. A session still reported as running exposes the cancel control for retry.
- If publishing a live transition fails, cancellation itself still proceeds; an authoritative
  snapshot repairs the display on the next read or subscription.

## Persistence guarantees

The state survives React remounts, SPA navigation, full page reloads, browser-tab replacement, and
other clients for as long as the same backend process owns the active cancellation operation. The
accepted operation also ignores cancellation of the initiating WebSocket request.

Backend restart establishes a new projection epoch. Exact cancellation
progress may resume from durable intent through the owning task recovery
contract; otherwise no stale pending flag is exposed and ordinary session
recovery determines whether Cancel can be retried.

## Scenarios

- **GIVEN** an agent turn is running, **WHEN** the user activates the cancel control, **THEN** the
  control is immediately disabled, shows progress, and the backend runs one guarded cancellation.
- **GIVEN** the backend reports cancellation pending for task A, **WHEN** the user opens task B and
  returns to task A, **THEN** task A's cancel control still shows progress and remains disabled.
- **GIVEN** the backend reports cancellation pending, **WHEN** the user reloads or replaces the
  page, **THEN** the first hydrated task-session state shows the disabled animated control without
  waiting for a new transition.
- **GIVEN** one tab has an accepted cancellation pending, **WHEN** a second authorized tab opens the
  same session, **THEN** the second tab shows the same pending control state.
- **GIVEN** one session has a pending cancellation, **WHEN** the user views another running session,
  **THEN** the other session's cancel control remains independent and enabled.
- **GIVEN** a cancellation is pending, **WHEN** another cancel request arrives for that session,
  **THEN** the backend does not invoke a second lifecycle cancellation and does not clear progress
  until the owning operation settles.
- **GIVEN** cancellation rejects or times out while the session remains running, **WHEN** pending is
  cleared, **THEN** the control becomes retryable.
- **GIVEN** the compact mobile chat composer is active, **WHEN** cancellation is accepted and the
  page reloads, **THEN** its shared cancel control hydrates the same backend-owned progress state.
- **GIVEN** a browser has a higher revision from before restart, **WHEN** it
  reconnects, **THEN** it renders recovered pending or cleared state from the
  authoritative new snapshot and rejects delayed old updates.

## Out of scope

- Replaying legacy in-flight cancellation across backend restart; unacknowledged cancellation recovers from its durable intent.
- Adding `CANCELLING` to the durable session lifecycle. Prompt admission changes only while an unacknowledged cancellation is unresolved.
- Changing the lifecycle cancellation timeout, escalation policy, or terminal task/session result.
- Adding task-list badges, new cancel copy, notifications, navigation, layout, or touch gestures.
