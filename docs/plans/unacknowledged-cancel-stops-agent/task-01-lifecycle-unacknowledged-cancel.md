---
id: "01-lifecycle-unacknowledged-cancel"
title: "Lifecycle signal and revival fence"
status: planned
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.4
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.5
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.6
system_design:
  - ../../specs/tasks/system-design/workflow-cancelled-turn-completion.md
---

# Task 01: Lifecycle signal, ready suppression, and fences

## Summary

Make the lifecycle manager report an unacknowledged cancellation distinctly,
keep its escalation from publishing `agent.ready`, and fence the abandoned
execution for the rest of its life. After this work order, an execution whose
cancel was not acknowledged stays `Ready`, publishes no running or ready
events, and refuses every prompt and steer until the orchestrator replaces it.

## In scope

- `lifecycle.ErrCancelNotAcknowledged`, declared next to `ErrCancelEscalated`
  in `manager_interaction.go` and re-exported from
  `internal/agent/runtime/errors.go`.
- Keep the quarantine sticky for the abandoned execution's lifetime. Pass
  captured `(execution ID, prompt generation)` through cancellation; Task 02
  wires both callers to this exact seam. Keep cancellation retry's identity
  lookup distinct from `ActivePromptGeneration`.
- Reserve exact cancellation under `promptLifecycleMu` before provider I/O.
  Final prompt transport admission, retry and bounded steer cannot overtake
  the reservation. Do not hold the lifecycle mutex during cancel or
  callback-producing work. Revalidate exact ownership under the mutex after
  the RPC, and install quarantine before releasing the reservation or any
  waiter. Ownership loss never installs quarantine or joins the sentinel.
- For an owned `ErrTurnCancelNotAcknowledged`, join `ErrCancelNotAcknowledged`
  with the local cleanup result, even if nil or deadline exceeded. Suppress
  ready publication, background MCP and synthetic terminal projection in both
  escalation helpers. A repeated cancel reuses the captured outcome. An
  agentctl native asynchronous turn without a prompt RPC is unchanged; do not
  manufacture timeout evidence from a missing backend waiter or a nil RPC result.
- Fence `recordActivity` and all matching completion/error claims in
  `manager_events.go`: unnumbered, numbered, and submission-only. Preserve
  ordered journal bookkeeping without settling or replaying the abandoned turn.
- Fence prompt and steer in the manager and at final admission in
  `ExecutionStore.BeginPrompt`, ordinary dispatch/retry, and
  `SessionManager.dispatchSteerLocked`; refuse before a transport write.
  Route unsent durable submissions through existing cleanup. `IsAgentReadyForPrompt`
  and `ActivePromptGeneration` refuse the execution; none clear quarantine.
- Expose a read-only exact-execution quarantine check for already queued
  orchestrator events, consumed by Task 02.
- Replace the `CancelAgent` doc comment that promises the process is never
  terminated. Say that acknowledged cancellation keeps the process and that an
  unacknowledged one returns `ErrCancelNotAcknowledged` for the caller to stop.

## Out of scope

- Any orchestrator change or process stop (Task 02).
- The acknowledged-but-incomplete timeout in `waitForPromptFinishedAfterCancel`
  and the disconnected-stream escalation. Both keep their current errors,
  ready publication, and unset flag.
- agentctl adapter behavior and cancel join timeouts.

## Regression tests

Write these first. Each must fail before the production change for the stated
reason.

| Test | File | Fails before because |
| --- | --- | --- |
| `TestManager_CancelAgent_NotAcknowledgedMarksExecution` | `manager_interaction_cancel_test.go` | The error lacks `ErrCancelNotAcknowledged` and the flag does not exist |
| `TestManager_CancelAgent_NotAcknowledgedPublishesNoAgentReady` | `manager_interaction_cancel_test.go` | Escalation publishes `agent.ready` and requests MCP reconfiguration; assert neither, for the ordinary and dispatch-only branches |
| `TestManager_CancelAgent_DispatchNotAcknowledgedMarksExecution` | `manager_interaction_dispatch_cancel_test.go` (fixture option `cancelNotAcknowledged`) | Same as the first row |
| `TestManager_CancelAgent_DispatchNotAcknowledgedOwnershipLostIsUnmarked` | `manager_interaction_dispatch_cancel_test.go` | A successor that took ownership must get `ErrPromptActivityNotOwned`, no sentinel, and no flag |
| `TestManager_CancelAgent_DispatchNotAcknowledgedAfterAcceptedCompletion` | `manager_interaction_dispatch_cancel_test.go` | A completion already accepted returns nil today; it must return the sentinel with the flag set |
| `TestManager_CancelAgent_NativeAsyncWithoutPromptDoesNotEscalate` | `manager_interaction_cancel_test.go`; real adapter coverage for `Cancel` with no in-flight RPC | Compatibility: nil cancellation response does not trigger a kill |
| `TestManager_CancelAgent_RepeatAfterNotAcknowledgedReturnsSentinel` | `manager_interaction_cancel_test.go` | Sends another cancel and succeeds |
| `TestManager_CancelAgent_AcknowledgedTimeoutKeepsExecutionUsable` | `manager_interaction_cancel_test.go` | Guard: must pass before and after, and still publish `agent.ready` |
| `TestWakeup_UnacknowledgedCancelOutputDoesNotFlipToRunning` | new `wakeup_unacknowledged_cancel_test.go` | `tool_update in_progress`, `message_chunk`, `tool_call`, and `permission_request` with generation 0 publish `agent.running` |
| `TestWakeup_UnacknowledgedCancelUnnumberedCompleteIsIgnored` | same file | A generation-0 `complete` publishes `agent.running` and `agent.ready` |
| `TestUnacknowledgedCancelRefusesPromptAndSteer` | same file | Prompt-ready is true, `ActivePromptGeneration` is non-zero, and prompt and steer reach the session manager; a `BeginPrompt` attempt must not clear the flag |
| `TestUnacknowledgedCancelRejectsNumberedAndSubmissionCompletion` | `manager_events_dispatch_completion_test.go` | A matching terminal frame can still claim the abandoned execution |
| `TestUnacknowledgedCancelFencesInFlightPromptAndSteer` | `manager_interaction_dispatch_cancel_test.go` | With admission paused after prep and before wire dispatch, cancellation can quarantine the execution yet a prompt or steer still crosses the wire |
| `TestManager_CancelAgent_ExactTargetSurvivesLookupAndRPCOrdering` | `manager_interaction_cancel_test.go` | A rotated execution or successor generation is selected or marked by the stale request |

Assertions use `errors.Is` for both sentinels. The existing
`TestManager_CancelAgent_DispatchCancelNotAcknowledgedEscalatesImmediately`,
`TestManager_CancelAgent_EscalatesWhenAgentHangs`,
`TestManager_CancelAgent_EscalationDoesNotDeadlockOnReentrantReadySubscriber`,
`TestDispatchCompletion_WakeupAfterNumberedCompletion`, and
`TestHandleStreamDisconnectPreservesExecutionAfterCancelEscalation` must stay
green. Update an existing assertion only where it pins `agent.ready` on the
unacknowledged path, and record that change under Results.

## Acceptance

1. Stop is authorized only by the exact peer timeout, never a conflicting
   snapshot or a nil response with no in-flight RPC. Acknowledged, missing
   completion and disconnected cases keep their current behavior.
2. No state-changing publication or transport admission crosses quarantine.
   Cover terminal envelope forms and final dispatch/steer with channel barriers.
   Preserve ordered journal semantics and reject before wire send.
3. A repeat cancel on a flagged execution returns both sentinels without an
   agentctl call.

## Verification

From `apps/backend`:

    go test -race ./internal/agent/runtime/lifecycle -run 'TestManager_CancelAgent|TestWakeup|TestUnacknowledgedCancel|TestDispatchCompletion|TestHandleStreamDisconnectPreservesExecutionAfterCancelEscalation|TestCancelAgentEscalation|TestCancelEscalation' -count=1
    go test ./internal/agent/runtime -count=1
    go test -race ./internal/agentctl/server/adapter/transport/acp -run 'Test.*Cancel' -count=1

From the repository root:

    bash scripts/lint-go-changed <changed .go files>

## Likely files

- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/types.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction_dispatch_cancel.go`
- `apps/backend/internal/agent/runtime/lifecycle/execution_store.go`
- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/internal/agent/runtime/errors.go`
- Tests listed above

## Results

Not started.
