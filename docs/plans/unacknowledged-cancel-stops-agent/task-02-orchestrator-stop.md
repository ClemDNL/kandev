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
     `claimExecutionTeardownWithTokenAndTurnPolicy(..., executionTeardownIntentForce, true)`
     and keep the token. A completed existing claim counts as stopped. An
     incomplete claim held by another owner fails closed with
     `errExecutionTeardownInProgress`: no stop call, no reconciliation, flag
     kept, retryable.
  3. Release the guard, stop LSP leases, and call `executor.StopExecution(...,
     force=true)` with a detached context bounded by `cancellationOperationTTL`.
  4. Treat success or `agentruntime.IsNotFound(err)` as stopped. Do not test
     `executor.ErrExecutionNotFound`; `StopExecution` wraps every failure with
     it.
  5. Relock with a fresh `context.WithoutCancel` context bounded by
     `cancellationOperationTTL`, as `stopCancelledResumeStartup` does.
     - Stopped: `completeExecutionTeardownClaim` with the token,
       `markExecutionFailed`, `settleBackgroundWorkWithoutWaiting`, and
       `retireExecutionActivityAndPublish`.
     - Not stopped: `executionTeardownClaims.CompareAndDelete(terminalExecutionKey(sessionID,
       executionID), claim)`, as `reapPromptUnreadyExecution` does, then return
       the stop error. Do not use `releaseExecutionTeardownClaim`; it deletes a
       foreign claim.
     - Relock failure: CAS-complete the claim if stopped, otherwise
       token-delete it, then return the relock error.
  6. Log one WARN line with the session ID, execution ID, and result.
- Call the helper from `cancelAgentWhileUnlocked` (`task_operations.go`) and
  `cancelAgentWhileUnlockedForPrompt` (`stuck_signal_watchdog.go`) after
  `relockGuard` and `setCancellationProviderOutcome`, and before the existing
  error switch or `normalizeCancelAgentError`. A helper error returns from the
  seam. A confirmed stop returns nil from the seam and proceeds to
  reconciliation, whatever else the joined lifecycle error contains
  (`ErrCancelEscalated`, `ctx.Err()`, or nothing). It never reaches the
  generic `cancel agent` error branch.
- Workflow context reset: in `quiesceActiveResetTurn`
  (`event_handlers_workflow.go`), treat a provider outcome that contains
  `ErrCancelNotAcknowledged` as quiescent, because a confirmed stop is its only
  way to settle. Keep plain `ErrCancelEscalated` fail-closed. The reset then
  takes the existing no-live-execution path in `resetAgentContextWithError`.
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
| `TestCancelAgent_UnacknowledgedStopFailureFailsCancellation` | Cancellation succeeds today; must return the error, clear pending progress, delete only its own claim, and skip reconciliation; the session stays `RUNNING` with its turn open |
| `TestCancelAgent_UnacknowledgedStopFailureKeepsForeignClaim` | A foreign claim stored after this helper's claim must survive the rollback |
| `TestCancelAgent_UnacknowledgedConcurrentOwnerFailsClosed` | An incomplete teardown claim held by another owner must fail the cancellation without reconciling; after the owner completes the claim, a retry settles `WAITING_FOR_INPUT` without a second stop call |
| `TestCancelAgent_UnacknowledgedWrappedStopFailureIsNotAbsence` | A stop error wrapped with `executor.ErrExecutionNotFound` but not `runtimeapi.ErrNotFound` must fail the cancellation |
| `TestCancelAgent_UnacknowledgedRelockUsesDetachedContext` | With an operation context that expires during the stop, the stop must still settle the claim and the session |
| `TestCancelAgent_UnacknowledgedWithoutEscalatedSentinelReconciles` | `errors.Join(ErrCancelNotAcknowledged, context.DeadlineExceeded)` and a bare `ErrCancelNotAcknowledged` must stop and reconcile, not return `cancel agent` errors |
| `TestCancelAgent_EscalatedAcknowledgedKeepsExecution` | Guard: plain `ErrCancelEscalated` makes no stop call |
| `TestSendNow_UnacknowledgedCancelStopsBeforeReplacement` | The silent seam has no stop |
| `TestCancelTurn_UnacknowledgedStopsExecution` | The `ForPrompt` seam has no stop |
| `TestResetAgentContext_UnacknowledgedCancelStopsThenResets` | Reset fails with `workflowResetFailureCode` after a confirmed stop; it must reach the no-live-execution reset path |

Run the existing seam tests unchanged: `TestCancelTurn_*`,
`TestReclaimStuckSignalSessionIfDue_*`, `TestResetAgentContext_*` (including
`TestResetAgentContext_EscalatedCancelStopsProviderReset` and
`TestResetAgentContext_WrappedEscalatedCancelStopsProviderReset`, which keep
plain escalation fail-closed), and `TestHandleAgentStopped_Owned*`. Mocks that
return plain `ErrCancelEscalated` keep passing.

## Acceptance

1. Every cancellation source that receives `ErrCancelNotAcknowledged` stops
   exactly the captured execution once with `force=true`, then settles the
   session `WAITING_FOR_INPUT` with its resume identity retained.
2. A stop failure, an unconfirmed stop, or an incomplete teardown claim held by
   another owner fails the cancellation without reconciliation and never
   deletes a foreign claim. A retry stops the process or observes the
   completed claim.
3. Acknowledged and plain-escalated cancellation make no stop call. Workflow
   context reset completes after a confirmed stop and stays fail-closed on plain
   escalation.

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
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow_reset_quiescence_test.go`

## Results

Not started.
