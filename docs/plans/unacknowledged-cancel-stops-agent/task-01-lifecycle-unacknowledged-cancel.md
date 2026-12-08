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

# Task 01: Lifecycle signal and revival fence

## Summary

Make the lifecycle manager report an unacknowledged cancellation distinctly
and stop the abandoned turn's output from reviving its execution. After this
work order, an execution whose cancel was not acknowledged stays `Ready`, and
prompt readiness refuses it until a successor prompt is admitted or the
orchestrator replaces it.

## In scope

- `lifecycle.ErrCancelNotAcknowledged`, declared next to `ErrCancelEscalated`
  in `manager_interaction.go` and re-exported from
  `internal/agent/runtime/errors.go`.
- `AgentExecution.cancelUnacknowledged atomic.Bool` in `types.go`, documented
  next to `cancelEscalatedPromptGeneration`.
- `cancelAgentExecution`: when `errors.Is(cancelErr,
  agentctlclient.ErrTurnCancelNotAcknowledged)`, set the flag before any
  escalation signal, then return `errors.Join(ErrCancelNotAcknowledged,
  result)`. Apply this to the ordinary `escalateStuckCancel` branch, the
  dispatch-only `cancelDispatchOnlyPrompt` branch, and the branch with no Kandev
  prompt (`snapshot.finished == nil && !snapshot.dispatchOnly`). That branch
  currently returns nil; it returns `errors.Join(ErrCancelNotAcknowledged,
  ErrCancelEscalated)`.
- At entry, after `ClaimPromptActivity` validation where applicable,
  `cancelAgentExecution` returns `errors.Join(ErrCancelNotAcknowledged,
  ErrCancelEscalated)` without calling `client.Cancel` while the flag is set.
- `beginExecutionPromptLocked` (`execution_store.go`) clears the flag together
  with `cancelEscalatedPromptGeneration`.
- `recordActivity` (`manager_events.go`): while the flag is set, keep the
  activity timestamp update, but return before `UpdateStatus(Running)` and the
  `agent.running` publication. Release the prompt lifecycle lock on that path.
- `IsAgentReadyForPrompt` returns false while the flag is set.
- Replace the `CancelAgent` doc comment that promises the process is never
  terminated. Say that acknowledged cancellation keeps the process and that an
  unacknowledged one returns `ErrCancelNotAcknowledged` for the caller to stop.

## Out of scope

- Any orchestrator change or process stop (Task 02).
- The acknowledged-but-incomplete timeout in `waitForPromptFinishedAfterCancel`
  and the disconnected-stream escalation. Both keep their current errors and
  leave the flag unset.
- agentctl adapter behavior and cancel join timeouts.

## Regression tests

Write these first. Each must fail before the production change for the stated
reason.

| Test | File | Fails before because |
| --- | --- | --- |
| `TestManager_CancelAgent_NotAcknowledgedMarksExecution` | `manager_interaction_cancel_test.go` | The error lacks `ErrCancelNotAcknowledged` and the flag does not exist |
| `TestManager_CancelAgent_DispatchNotAcknowledgedMarksExecution` | `manager_interaction_dispatch_cancel_test.go` (fixture option `cancelNotAcknowledged`) | Same |
| `TestManager_CancelAgent_NotAcknowledgedWithoutKandevPrompt` | `manager_interaction_cancel_test.go` | Returns nil |
| `TestManager_CancelAgent_RepeatAfterNotAcknowledgedReturnsSentinel` | `manager_interaction_cancel_test.go` | Sends another cancel and succeeds |
| `TestManager_CancelAgent_AcknowledgedTimeoutKeepsExecutionUsable` | `manager_interaction_cancel_test.go` | Guard: must pass before and after |
| `TestWakeup_UnacknowledgedCancelOutputDoesNotFlipToRunning` | new `wakeup_unacknowledged_cancel_test.go` | `tool_update in_progress`, `message_chunk`, `tool_call`, and `permission_request` with generation 0 publish `agent.running` |
| `TestWakeup_SuccessorPromptClearsUnacknowledgedCancel` | same file | Flag does not exist |
| `TestIsAgentReadyForPrompt_RefusesUnacknowledgedCancel` | same file | Ready execution reports prompt-ready |

Assertions use `errors.Is` for both sentinels. The existing
`TestManager_CancelAgent_DispatchCancelNotAcknowledgedEscalatesImmediately`,
`TestManager_CancelAgent_EscalatesWhenAgentHangs`, and
`TestHandleStreamDisconnectPreservesExecutionAfterCancelEscalation` must stay
green without weakening.

## Acceptance

1. All three unacknowledged branches set the flag and return both sentinels.
   Acknowledged, acknowledged-timeout, and disconnected paths do not.
2. While the flag is set, generation-0 turn content leaves the execution `Ready`
   with no `agent.running`, and `IsAgentReadyForPrompt` is false. A successor
   `BeginPrompt` clears it.
3. A repeat cancel on a flagged execution returns both sentinels without an
   agentctl call.

## Verification

From `apps/backend`:

    go test -race ./internal/agent/runtime/lifecycle -run 'TestManager_CancelAgent|TestWakeup|TestIsAgentReadyForPrompt|TestHandleStreamDisconnectPreservesExecutionAfterCancelEscalation|TestCancelAgentEscalation|TestCancelEscalation' -count=1
    go test ./internal/agent/runtime -count=1

From the repository root:

    bash scripts/lint-go-changed <changed .go files>

## Likely files

- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/types.go`
- `apps/backend/internal/agent/runtime/lifecycle/execution_store.go`
- `apps/backend/internal/agent/runtime/errors.go`
- Tests listed above

## Results

Not started.
