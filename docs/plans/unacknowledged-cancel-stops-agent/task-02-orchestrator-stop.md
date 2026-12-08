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

- `executor.IsCancelNotAcknowledgedError` in
  `orchestrator/executor/executor_interaction.go`, next to
  `IsCancelEscalatedError`.
- New file `apps/backend/internal/orchestrator/cancel_unacknowledged_stop.go`
  with the stop helper and the stop reason constant
  (`unacknowledged turn cancellation`). Follow the steps in the
  [design section](../../specs/tasks/system-design/workflow-cancelled-turn-completion.md#unacknowledged-cancellation-stop):
  1. Resolve the captured execution ID from the operation identity, falling back
     to `GetExecutionIDForSession`. Leave a different live execution running.
  2. Claim under the guard with
     `claimExecutionTeardownWithTokenAndTurnPolicy(..., executionTeardownIntentForce, true)`.
     A completed existing claim counts as stopped. An incomplete claim held by
     another owner fails closed with `errExecutionTeardownInProgress`: no stop
     call, no reconciliation, flag kept, retryable.
  3. Release the guard, stop LSP leases, and call `executor.StopExecution(...,
     force=true)` with a detached context bounded by `cancellationOperationTTL`.
  4. Relock. On success or not-found, `completeExecutionTeardownClaim`,
     `markExecutionFailed`, `settleBackgroundWorkWithoutWaiting`, and
     `retireExecutionActivityAndPublish`. On failure, `releaseExecutionTeardownClaim`
     and return the error.
  5. Log one WARN line with the session ID, execution ID, and result.
- Call the helper from `cancelAgentWhileUnlocked` (`task_operations.go`) and
  `cancelAgentWhileUnlockedForPrompt` (`stuck_signal_watchdog.go`) after
  `relockGuard` and `setCancellationProviderOutcome`, and before the existing
  error switch or `normalizeCancelAgentError`. A helper error returns from the
  seam. Otherwise the existing `ErrCancelEscalated` reconciliation continues.
- Keep the operation's cancellation projection pending through the stop. Do not
  add new state.

## Out of scope

- Lifecycle changes (Task 01).
- Session Stop, task Stop, `reapPromptUnreadyExecution`, and the
  `handleAgentStopped` owned-teardown branch, which are reused unchanged.
- New WebSocket events, persisted fields, metrics, or UI copy.

## Regression tests

Write these first in the new file `cancel_unacknowledged_stop_test.go`. Use the
existing `mockAgentManager` (`cancelAgentErr`, `stopAgentWithReasonArgs`,
`stopAgentWithReasonErr`) and SQLite-backed session and turn fixtures. Set
`cancelAgentErr` to `errors.Join(lifecycle.ErrCancelNotAcknowledged,
lifecycle.ErrCancelEscalated)`.

| Test | Fails before because |
| --- | --- |
| `TestCancelAgent_UnacknowledgedStopsCapturedExecutionOnce` | No `StopAgentWithReason` call |
| `TestCancelAgent_UnacknowledgedSettlesWaitingForInputWithResumeIdentity` | Guard: the session ends `WAITING_FOR_INPUT`, not `CANCELLED` or `FAILED`; the captured turn closes; one cancellation status message; the `executors_running` row and resume token stay |
| `TestCancelAgent_UnacknowledgedStoppedEventIsOwned` | A delivered `agent.stopped` for the execution must not change state or complete a turn |
| `TestCancelAgent_UnacknowledgedLeavesSuccessorRunning` | Guard: a different live execution is not stopped |
| `TestCancelAgent_UnacknowledgedStopFailureFailsCancellation` | Cancellation succeeds today; must return the error, clear pending progress, release the claim, and skip reconciliation |
| `TestCancelAgent_UnacknowledgedConcurrentOwnerFailsClosed` | An incomplete teardown claim held by another owner must fail the cancellation without reconciling; after the owner completes the claim, a retry settles `WAITING_FOR_INPUT` without a second stop call |
| `TestCancelAgent_EscalatedAcknowledgedKeepsExecution` | Guard: plain `ErrCancelEscalated` makes no stop call |
| `TestSendNow_UnacknowledgedCancelStopsBeforeReplacement` | The silent seam has no stop |
| `TestCancelTurn_UnacknowledgedStopsExecution` | The `ForPrompt` seam has no stop |

Run the existing seam tests unchanged: `TestCancelTurn_*`,
`TestReclaimStuckSignalSessionIfDue_*`, `TestResetAgentContext_*`, and
`TestHandleAgentStopped_Owned*`. Mocks that return plain `ErrCancelEscalated`
keep passing.

## Acceptance

1. Every cancellation source that receives `ErrCancelNotAcknowledged` stops
   exactly the captured execution once with `force=true`, then settles the
   session `WAITING_FOR_INPUT` with its resume identity retained.
2. A stop failure, or an incomplete teardown claim held by another owner,
   fails the cancellation without reconciliation and leaves any foreign claim
   untouched. A retry stops the process or observes the completed claim.
3. Acknowledged and plain-escalated cancellation make no stop call.

## Verification

From `apps/backend`:

    go test -race ./internal/orchestrator -run 'TestCancelAgent_Unacknowledged|TestCancelAgent_EscalatedAcknowledged|TestSendNow_Unacknowledged|TestCancelTurn|TestReclaimStuckSignalSessionIfDue|TestResetAgentContext|TestHandleAgentStopped_Owned|TestOwnedTeardown' -count=1

From the repository root:

    bash scripts/lint-go-changed <changed .go files>

## Likely files

- `apps/backend/internal/orchestrator/cancel_unacknowledged_stop.go` (new)
- `apps/backend/internal/orchestrator/cancel_unacknowledged_stop_test.go` (new)
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/stuck_signal_watchdog.go`
- `apps/backend/internal/orchestrator/executor/executor_interaction.go`

## Results

Not started.
