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
- Add the exact-only agentctl stop route and client using the existing
  `StopAgentProcess` process-group reap. Under the process manager start/stop
  lock, verify instance, process-manager ID and process generation. Capture
  these identities from authenticated startup/adoption, not from a new
  "current process" lookup on retry. Older peers, stale requests and missed
  deadlines fail closed. Never route through generic `StopExecution` or
  `StopInstance`, including on readiness recovery after unsuccessful stop.
- Use exact teardown claim tokens with `preserveActiveTurn=true`. An incomplete
  owner fails closed and true absence needs exact terminal proof. Run agentctl
  stop outside the session guard. On confirmed exit, repair the exact runtime
  inventory row to stopped (no live PID), retaining the workspace attachment
  and resume token; propagate persistence errors before unregistration.
  Retire only old agent streams, activity and execution-owned leases. Reuse
  the environment through cold resume but create a new execution and agent
  process identity. Complete/roll back only the claim token even on relock
  failure; never let a late callback settle a successor.
- Give the typed outcome a detached bounded first relock plus stop budget.
  After stop, pass a fresh bounded settlement budget to the second relock,
  explicit and silent cancellation, Send now actions, `CancelTurn`, watchdog,
  and workflow context reset. Preserve source-specific dispatch deadlines and
  the existing projection until operation settlement.
- Recheck already queued `agent.running`, ready, failure and completion at the
  guarded state mutation after each wait. On failed stop the captured turn
  remains open, session remains running, queue is not drained, and no workflow
  completion is evaluated. Context reset accepts only a confirmed stop
  disposition and clears the token through its no-live-execution path; plain
  escalation stays fail-closed.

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
| `TestCancelAgent_UnacknowledgedFailedStopDropsQueuedTerminalEvents` | Release queued ready/completion after failed stop; turn stays open and queue/workflow stay parked |
| `TestCancelAgent_UnacknowledgedClaimRetry` | Cover incomplete foreign claim, failed stop, token rollback after claim replacement, relock timeout, and retry after confirmed exit |
| `TestSendNow_UnacknowledgedCancellationBudget` | Expire original context before first relock and during successful stop, in separate cases; deliver replacement once from new process after settlement |
| `TestCancelTurn_UnacknowledgedCancellationBudget` | Same expired-context schedules via ForPrompt; captured turn settles and successor does not |
| `TestResetAgentContext_UnacknowledgedCancelStopsThenResets` | Confirmed stop clears stored conversation identity; a plain escalation or failed stop cannot reset |
| `TestExactAgentStopPreservesWorkspaceAndSibling` | Real isolated agentctl agent reaped; workspace process and sibling remain alive; no Docker/Kubernetes/provider environment stop invoked |
| `TestExactAgentStopRejectsStaleProcessIdentity` | A delayed request with old manager or process generation cannot stop a replacement in the same logical environment |
| `TestExactAgentStopResumesTerminalInventory` | Real repository confirms old row terminal, PID cleared, token preserved, no live reattachment on reopen, and native restore starts a fresh process with the same conversation |
| `TestExactAgentStopFailsClosedWithoutExitProof` | Unreachable/old peer, timeout or wrong identity does not publish stopped; no broader teardown fallback |

Run the existing seam tests unchanged: `TestCancelTurn_*`,
`TestReclaimStuckSignalSessionIfDue_*`, `TestResetAgentContext_*` (including
`TestResetAgentContext_EscalatedCancelStopsProviderReset` and
`TestResetAgentContext_WrappedEscalatedCancelStopsProviderReset`, which keep
plain escalation fail-closed), and `TestHandleAgentStopped_Owned*`. Mocks that
return plain `ErrCancelEscalated` keep passing.

## Acceptance

1. Exact process exit and terminal inventory precede settlement; workspace,
   siblings, and the same provider conversation survive. Stale identity or
   missing proof cannot settle or trigger a replacement.
2. First relock, stop, second relock and source-specific settlement honor
   bounded phase contexts. Failed stop is retryable, cannot drain the queue,
   and never deletes a foreign teardown claim.
3. Acknowledged and plain-escalated cancellation make no exact stop call;
   context reset proceeds only after confirmed stop.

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
- `apps/backend/internal/backendapp/adapters.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/persistence.go`
- `apps/backend/internal/agent/runtime/agentctl/client.go`
- `apps/backend/internal/agentctl/server/api/server.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/orchestrator/executor/executor_interaction.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow_reset_quiescence_test.go`

## Results

Not started.
