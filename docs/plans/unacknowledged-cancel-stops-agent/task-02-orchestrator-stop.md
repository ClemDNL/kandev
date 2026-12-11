---
id: "02-orchestrator-stop"
title: "Stop the agent after an unacknowledged cancel"
status: planned
wave: 2
depends_on:
  - "01-lifecycle-unacknowledged-cancel"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.1
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.2
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.6
system_design:
  - ../../specs/tasks/system-design/workflow-cancelled-turn-completion.md
---

# Task 02: Stop the agent after an unacknowledged cancel

## Summary

When lifecycle cancellation reports `ErrCancelNotAcknowledged`, the shared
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
  Signal/reap the agent's owned process group before potentially stalled
  adapter shutdown. Separate process/group exit evidence from worker
  drainage. Bound the reap tail and forbid replacement in that manager
  before old callbacks are fenced. Do not call generic `StopExecution` or
  `StopInstance`, including through a prompt-readiness fallback.
- Use exact teardown claim tokens with `preserveActiveTurn=true`. Generic
  completed claims (including wrapped `NotFound`), missing registration and
  bare stopped inventory are not exit receipts. Mirror the exact peer reap
  proof in the stopped row while retaining the workspace and resume token.
  On timeout or relock error preserve/retire only the token this attempt owns.
- Resume pending cancellation from persisted intent before live startup
  adoption/reconnect. Query the same authenticated peer; no new stop if
  reap was previously confirmed. For durable delivery, reconcile only the
  captured submission and ordered terminal/cursor via the existing peer
  journal and SQL paths. After verified reap, idempotently settle a still-live
  submission as cancelled; do not overwrite existing terminal or clear
  irreducible uncertainty. Do not replay. A failed journal or SQL write
  retains the exact proof and admission block for retry. Clear intent after
  process, delivery and captured-turn settlement. Preserve source-specific
  queue claims on recovery; never replay an ephemeral action.
- Give typed stop a detached bounded first relock plus stop budget, and a
  fresh bounded second relock/settlement context. Pass it through explicit,
  silent, Send now, `CancelTurn`, watchdog and the outer context-reset
  waiter/relock/write in `cancelAgentSilentWithGuardActionKindExclusiveConflict`
  and `resetAgentContextWithError`. Keep replacement-dispatch deadlines and
  preserve progress for the life of the owned operation.
- At guarded projection, after each wait or relock, recheck queued lifecycle
  notifications, raw stream `complete`/`error` and retained turn failures.
  On unconfirmed stop these cannot mutate state/recovery, close the turn, or
  dispatch queue/workflow work. Do not suppress ordered journal/SQL cursor
  handling with the domain projection. Only a confirmed stop and matching
  delivery disposition allow workflow context reset to clear the token;
  plain escalation stays fail-closed.

## Out of scope

- Lifecycle quarantine and admission fencing (Task 01).
- Generic session Stop, task Stop, and workspace teardown policy.
- New public API, schema, metrics, or UI copy.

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
| `TestExactAgentStopPreservesWorkspaceAndSibling` | Real isolated agentctl agent reaped; workspace process and sibling remain alive; no Docker/Kubernetes/provider environment stop invoked |
| `TestExactAgentStopRejectsStaleProcessIdentity` | A delayed request with old manager or process generation cannot stop a replacement in the same logical environment |
| `TestExactAgentStopDeadlineThroughHTTP` | Stall start admission and adapter close separately over real HTTP; expired admission never mutates; cleanup stall cannot precede process signal/reap or authorize replacement |
| `TestExactAgentStopConvergesAfterBackendRestart` | With live peer and real repository, restart at timeout-before-stop and reap-before-SQL. Refuse live adoption, reuse exact receipt, keep token, resume into fresh process |
| `TestExactAgentStopRecoversDurableDeliverySettlement` | Drop peer journal acknowledgement and separately fail SQL apply after reap; prove one terminal/cursor, no replay, one distinct replacement prompt, no kill on retry |
| `TestExactAgentStopFailsClosedWithoutExitProof` | Unreachable/old peer, timeout or wrong identity does not publish stopped; no broader teardown fallback |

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

    go test -race ./internal/orchestrator -run 'TestCancelAgent_Unacknowledged|TestSendNow_Unacknowledged|TestCancelTurn|TestReclaimStuckSignalSessionIfDue|TestResetAgentContext|TestHandleAgentStopped_Owned|TestOwnedTeardown' -count=1
    go test -race ./internal/agent/runtime/lifecycle ./internal/agent/runtime/agentctl ./internal/agentctl/server/api ./internal/agentctl/server/process -run 'TestExactAgentStop|Test.*StopAgentProcess' -count=1

From the repository root:

    bash scripts/lint-go-changed <changed .go files>

## Likely files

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
- `apps/backend/internal/orchestrator/executor/executor_interaction.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow_reset_quiescence_test.go`

## Results

Not started.
