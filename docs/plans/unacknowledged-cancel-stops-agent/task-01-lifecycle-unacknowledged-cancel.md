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
- `AgentExecution.cancelUnacknowledged atomic.Bool` in `types.go`, documented
  next to `cancelEscalatedPromptGeneration`. It is sticky for the execution's
  lifetime: `beginExecutionPromptLocked` does not clear it.
- `cancelAgentExecution`, when `errors.Is(cancelErr,
  agentctlclient.ErrTurnCancelNotAcknowledged)`:
  - Ordinary branch: set the flag after the snapshot ownership check passes and
    before `escalateStuckCancel` signals the waiter.
  - Dispatch-only branch: pass the unacknowledged outcome into
    `cancelDispatchOnlyPrompt`. `escalateCapturedDispatchWithoutPromptLock` sets
    the flag after its ownership checks under `promptLifecycleMu` and before
    `prepareCapturedDispatchReady` or the completion signal. `escalateStuckCancel`
    sets it before signalling.
  - Branch with no Kandev prompt (`snapshot.finished == nil &&
    !snapshot.dispatchOnly`): set the flag and return
    `errors.Join(ErrCancelNotAcknowledged, ErrCancelEscalated)` instead of nil.
  - When the flag was set, return `errors.Join(ErrCancelNotAcknowledged,
    result)`, whether `result` is `ErrCancelEscalated`, `ctx.Err()`, or nil.
  - `snapshot.ownershipConflict` and an `ErrPromptActivityNotOwned` result never
    set the flag and are returned unjoined.
- Ready suppression. With the flag set, `escalateStuckCancel` and
  `escalateCapturedDispatchWithoutPromptLock` still record `Ready` and persist
  the executor row. They do not publish `events.AgentReady` and do not call
  `requestBackgroundSessionMCPReconfiguration`. Add the narrowest option to the
  existing ready path, for example a non-publishing variant of
  `markReadyEventForExecution`, so other ready callers are unchanged.
- Entry check. While the flag is set, `cancelAgentExecution` returns
  `errors.Join(ErrCancelNotAcknowledged, ErrCancelEscalated)` without calling
  `client.Cancel`. For `CancelAgentForPrompt`, the check runs after
  `ClaimPromptActivity` validation.
- Revival fence in `manager_events.go`:
  - `recordActivity`: keep the activity timestamp update, but return before
    `UpdateStatus(Running)` and the `agent.running` publication. Release the
    prompt lifecycle lock on that path.
  - `unnumberedGenerationAllowsCompletion` returns false when the flag is set,
    so `claimUnnumberedCompletionState` cannot publish running or ready.
- Admission fence: `IsAgentReadyForPrompt` returns false;
  `ExecutionStore.ActivePromptGeneration` returns 0;
  `PromptAgentWithAdmissionCallbackAndSubmissionID` (which every `PromptAgent*`
  variant reaches) and `SteerAgentWithDispatchCallback` return an error wrapping
  `ErrCancelNotAcknowledged` before acquiring activity or calling the session
  manager.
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
| `TestManager_CancelAgent_NotAcknowledgedWithoutKandevPrompt` | `manager_interaction_cancel_test.go` | Returns nil |
| `TestManager_CancelAgent_RepeatAfterNotAcknowledgedReturnsSentinel` | `manager_interaction_cancel_test.go` | Sends another cancel and succeeds |
| `TestManager_CancelAgent_AcknowledgedTimeoutKeepsExecutionUsable` | `manager_interaction_cancel_test.go` | Guard: must pass before and after, and still publish `agent.ready` |
| `TestWakeup_UnacknowledgedCancelOutputDoesNotFlipToRunning` | new `wakeup_unacknowledged_cancel_test.go` | `tool_update in_progress`, `message_chunk`, `tool_call`, and `permission_request` with generation 0 publish `agent.running` |
| `TestWakeup_UnacknowledgedCancelUnnumberedCompleteIsIgnored` | same file | A generation-0 `complete` publishes `agent.running` and `agent.ready` |
| `TestUnacknowledgedCancelRefusesPromptAndSteer` | same file | Prompt-ready is true, `ActivePromptGeneration` is non-zero, and prompt and steer reach the session manager; a `BeginPrompt` attempt must not clear the flag |

Assertions use `errors.Is` for both sentinels. The existing
`TestManager_CancelAgent_DispatchCancelNotAcknowledgedEscalatesImmediately`,
`TestManager_CancelAgent_EscalatesWhenAgentHangs`,
`TestManager_CancelAgent_EscalationDoesNotDeadlockOnReentrantReadySubscriber`,
`TestDispatchCompletion_WakeupAfterNumberedCompletion`, and
`TestHandleStreamDisconnectPreservesExecutionAfterCancelEscalation` must stay
green. Update an existing assertion only where it pins `agent.ready` on the
unacknowledged path, and record that change under Results.

## Acceptance

1. All three unacknowledged branches set the flag and return the sentinel
   joined with the escalation result, without publishing `agent.ready`.
   Ownership conflicts, acknowledged, acknowledged-timeout, and disconnected
   paths do not.
2. While the flag is set, generation-0 content and `complete` events leave the
   execution `Ready` with no running or ready publication. Prompt readiness,
   active generation, prompt, and steer all refuse the execution, and the flag
   never clears.
3. A repeat cancel on a flagged execution returns both sentinels without an
   agentctl call.

## Verification

From `apps/backend`:

    go test -race ./internal/agent/runtime/lifecycle -run 'TestManager_CancelAgent|TestWakeup|TestUnacknowledgedCancel|TestDispatchCompletion|TestHandleStreamDisconnectPreservesExecutionAfterCancelEscalation|TestCancelAgentEscalation|TestCancelEscalation' -count=1
    go test ./internal/agent/runtime -count=1

From the repository root:

    bash scripts/lint-go-changed <changed .go files>

## Likely files

- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/types.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction_dispatch_cancel.go`
- `apps/backend/internal/agent/runtime/lifecycle/execution_store.go`
- `apps/backend/internal/agent/runtime/errors.go`
- Tests listed above

## Results

Not started.
