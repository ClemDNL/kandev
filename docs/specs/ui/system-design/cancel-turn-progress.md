---
status: current
system: ui
requirements:
  - REQ-UI-CANCEL-TURN-PROGRESS-001
---

# Backend-owned Cancel-turn Progress System Design

## Purpose and boundaries

This design keeps the cancel control tied to the cancellation operation that the backend accepts,
instead of to the browser component that requested it. The UI system owns the shared control's
rendering and hydration behavior. The orchestrator and agent runtime retain ownership of execution
cancellation, session lifecycle, and prompt termination.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-UI-CANCEL-TURN-PROGRESS-001` | [Runtime projection and client contract](#runtime-projection-and-client-contract), [Control flow](#control-flow), [Responsive behavior](#responsive-behavior), [Verification design](#verification-design) |

## Runtime projection and client contract

The orchestrator exposes `cancellation_pending`, a per-session
`cancellation_revision`, and a `cancellation_epoch` minted once per backend
start. Boot, REST, subscription snapshot and `session.cancellation_changed`
carry this tuple for cancellation. Order revisions only within an epoch.
Initial boot may seed the projection before a socket connects; only the
authenticated initial session snapshot on the current socket, or the
generation-tagged REST fallback, may replace that epoch afterward. Accept that snapshot even at a lower revision.
Fence socket inputs by client connection and subscription generation.
For the current subscription, buffer the latest live tuple until the
authoritative snapshot establishes its epoch, then merge buffered
same-epoch state by revision. A clear can arrive before the initial pending
snapshot; do not drop it or let it establish the epoch. Discard old-epoch
inputs and stale REST/hydration requests.

The snapshot is the existing session data notification extended with a
`snapshot` flag, the connection-scoped `subscription_generation`, and the
tuple. Each `session.subscribe` for a session already subscribed on that
connection also replies with that snapshot (a marked notification carrying only the
tuple, `snapshot` and `subscription_generation`, with no git, model or command
replay), so a duplicate subscribe cannot leave the first without one. If the snapshot read fails or arrives empty,
the server sends a failure-marked response and the client retries with a
bounded backoff, then hydrates through REST tagged with the current
connection generation. Buffered live tuples keep the composer disabled but
never settle it until an epoch is established or the REST fallback settles it.

The shared composer uses the optimistic bit only before the authoritative
operation is observed, then follows the backend even if the request reply
is late. Clear optimism when reconnect establishes a new backend epoch.
The projection is not a session lifecycle state. At startup derive pending
from owned recovery of an exact durable cancellation intent before publishing
its first snapshot; do not restore an unowned legacy operation.

## Control flow

1. A user activates the existing `agent.cancel` action for a running session.
2. The backend guards the per-session cancellation operation, publishes pending, and starts or joins
   lifecycle cancellation.
3. The current client and any later task-session hydration render the disabled loading control from
   the projection.
4. After lifecycle and session reconciliation settle, the backend publishes a false value with the
   next revision; the shared control returns to its ordinary state.

The mock agent recognizes `/e2e:cancel-hold` in every mock-agent run. Its prompt waits at one
predictable cancellation boundary and produces no assistant output, allowing browser regressions to
observe the backend-owned pending operation without intercepting a browser request. The E2E profile
sets a three-second `PromptCancelJoinTimeout` baseline through private `AgentctlStartupConfig`, the
process adapter, and ACP. The two cancel-progress regressions scope a 12-second override through
their backend fixture; a zero value leaves ACP's normal three-second join bound in effect.

## Responsive behavior

Desktop task navigation remounts the same shared cancel control after returning to a task. On mobile,
the compact composer hydrates the same session projection after a full reload. Both surfaces preserve
their existing composition, controls, and touch behavior; no viewport-specific cancellation state or
new user-facing copy exists.

While authoritative pending, keep the same disabled control visible even
after `WAITING_FOR_INPUT`, not idle Send. On retryable failure of an owned
exact intent, the same control stays enabled via `cancellation_retryable`
irrespective of `isWorking`; Send admission remains fenced. Explicitly
excluded composers stay hidden. The new bit is part of the revisioned
projection tuple on all cancellation surfaces.

## Failure and recovery

If a cancel request is rejected before backend acceptance, the local request flag clears and no
pending projection is published. A missed live event is repaired by the next boot, REST, or
subscription snapshot. On success, reconciliation, rejection, or a bounded cancellation timeout,
the backend releases pending so a still-running session is retryable.

The E2E profile scopes the fixture timing and cancellation-join configuration to test runs. Production
and non-E2E managed launch paths retain their existing cancellation timing and ACP default join bound.

## Verification design

Mock-agent tests prove the hold does not emit assistant output. Configuration and process tests prove
the managed E2E timeout reaches ACP and that zero keeps the default. Desktop Chromium repeats prove
the disabled loading control remains visible through task navigation; mobile Chromium repeats prove
the same behavior through reload hydration. Both flows wait for the authoritative pending value and
eventual settlement rather than using a browser delay.
Same-tab reconnect tests establish a high old revision, reconnect to a new
backend epoch with recovered pending, delay old-socket and old-REST inputs,
and verify the lower new-epoch settled revision clears the control.

## Related decisions

- [ADR-2026-08-03: Keep Cancellation Progress Backend Owned](../../../decisions/2026-08-03-backend-owned-cancellation-progress.md), partly superseded by [ADR-2026-12-08](../../../decisions/2026-12-08-unacknowledged-cancel-stops-agent.md)
