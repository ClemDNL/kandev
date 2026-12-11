---
id: "01-lifecycle-unacknowledged-cancel"
title: "Authoritative cancel outcome and quarantine"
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

# Task 01: Authoritative cancel outcome and quarantine

## Summary

Bind managed ACP cancellation to the dispatched prompt and authenticated
process. Make the peer's outcome authoritative, then keep pending or
unacknowledged work fenced against new dispatch and stale projection.

## In scope

- Bind startup, initialize and verified adoption in journal and non-journal
  paths to the same authenticated instance, manager ID and process generation.
  Add an exact cancel WS action and outcome lookup; never send a legacy nil
  payload as a fallback. Use one bounded outstanding operation per peer
  process, stable ID on retries, retired only after backend settlement ack.
- Register the peer's accepted prompt reservation before the async admission
  acknowledgement. Under peer admission, stale identity refuses before
  adapter selection, accepted-before-RPC cancellation prevents launch, and an
  in-flight RPC pins the adapter and turn. Serialize with peer dispatch and
  steer/handoff, not just the backend mutex. Preserve genuine native async
  no-RPC cancellation, separate from accepted-but-not-yet-started prompts.
- Consolidate `waitForPromptRPCAfterCancel` and `settleUserCancelledPrompt`
  around one committed per-operation result. Only a genuine provider
  terminal response wins acknowledgement; commit timeout before ending the
  SDK context. Retain the result on the peer after the waiter exits; a lost
  response uses exact query/retry, not a second provider notification.
- Reserve the captured backend execution against final prompt/steer
  admission under `promptLifecycleMu`. Use exact CAS to persist pending
  intent in runtime metadata before sending anything. Keep the reservation
  across I/O without holding the mutex; revalidate before marking
  quarantine. Conflict neither marks nor stops a successor. Distinguish
  proven unsent/acknowledged, unacknowledged, and unresolved sent outcomes.
  An unresolved sent outcome stays blocked without claiming timeout.
- Suppress synthetic ready/terminal projection and MCP reconfiguration on
  unacknowledged escalation. Fence activity and numbered, unnumbered and
  submission-only terminal claims. For a pending outcome retain the deferred
  legitimate transition until it resolves; do not prevent local waiter
  notification or ordered journal commits. Expose a read-only exact
  quarantine and pending check for Task 02's orchestration consumers.
- Refuse final `BeginPrompt`, initial/ordinary dispatch/retry and bounded
  `dispatchSteerLocked` with unresolved/quarantined ownership. Keep exact
  cancellation retry lookup distinct from `ActivePromptGeneration`.
  Reuse unsent handling for a definite pre-wire rejection. Update the
  cancellation contract comment to distinguish protocol cancellation and
  the caller's confirmed process stop.

## Out of scope

- Any orchestrator change or process stop (Task 02).
- Missing completion after a genuine provider acknowledgement; pre-wire
  disconnected stream and existing cancel grace durations. Those contracts
  stay unchanged.

## Regression tests

Write causal regressions first. Keep unchanged behavior cases as guards.

| Test | File | Fails before because |
| --- | --- | --- |
| `TestManager_CancelAgent_NotAcknowledgedMarksExecution` | `manager_interaction_cancel_test.go` | The error lacks `ErrCancelNotAcknowledged` and the flag does not exist |
| `TestManager_CancelAgent_NotAcknowledgedPublishesNoAgentReady` | `manager_interaction_cancel_test.go` | Escalation publishes `agent.ready` and requests MCP reconfiguration; assert neither, for the ordinary and dispatch-only branches |
| `TestManager_CancelAgent_DispatchNotAcknowledgedMarksExecution` | `manager_interaction_dispatch_cancel_test.go` (fixture option `cancelNotAcknowledged`) | Same as the first row |
| `TestManager_CancelAgent_DispatchNotAcknowledgedOwnershipLostIsUnmarked` | `manager_interaction_dispatch_cancel_test.go` | A successor that took ownership must get `ErrPromptActivityNotOwned`, no sentinel, and no flag |
| `TestExactCancelCommittedTimeoutSurvivesSDKReturn` | `adapter_prompt_cancel_test.go`; real ACP connection | Provider never responds; local waiter exits first and cannot turn the committed timeout into acknowledgement |
| `TestExactCancelLostReplyRetainsOutcome` | `server/api` WS integration | Drop the timeout reply, reconnect after local prompt release; query/retry finds the same outcome and provider receives one cancel |
| `TestExactCancelRejectsReplacementBeforeAdapterSelection` | `server/api` WS integration (non-journal ACP) | Delayed request cannot notify a replacement even if it reuses the same instance and prompt number |
| `TestExactCancelAcceptedBeforeRPCRegistration` | `server/api` WS integration | Hold peer async launch after acceptance; cancellation proves unsent and releases the hold without provider dispatch |
| `TestExactCancelNativeAsyncWithoutPromptDoesNotEscalate` | real ACP adapter | Compatibility: a genuine no-RPC async notification does not trigger a kill |
| `TestManager_CancelAgent_RepeatAfterNotAcknowledgedReturnsSentinel` | `manager_interaction_cancel_test.go` | Sends another cancel and succeeds |
| `TestManager_CancelAgent_AcknowledgedTimeoutKeepsExecutionUsable` | `manager_interaction_cancel_test.go` | Guard: must pass before and after, and still publish `agent.ready` |
| `TestWakeup_UnacknowledgedCancelOutputDoesNotFlipToRunning` | new `wakeup_unacknowledged_cancel_test.go` | `tool_update in_progress`, `message_chunk`, `tool_call`, and `permission_request` with generation 0 publish `agent.running` |
| `TestWakeup_UnacknowledgedCancelUnnumberedCompleteIsIgnored` | same file | A generation-0 `complete` publishes `agent.running` and `agent.ready` |
| `TestUnacknowledgedCancelRefusesPromptAndSteer` | same file | Prompt-ready is true, `ActivePromptGeneration` is non-zero, and prompt and steer reach the session manager; a `BeginPrompt` attempt must not clear the flag |
| `TestUnacknowledgedCancelRejectsNumberedAndSubmissionCompletion` | `manager_events_dispatch_completion_test.go` | A matching terminal frame can still claim the abandoned execution |
| `TestUnacknowledgedCancelFencesInFlightPromptAndSteer` | `manager_interaction_dispatch_cancel_test.go` | With admission paused after prep and before wire dispatch, cancellation can quarantine the execution yet a prompt or steer still crosses the wire |
| `TestManager_CancelAgent_ExactTargetSurvivesLookupAndRPCOrdering` | `manager_interaction_cancel_test.go` | A rotated execution or successor generation is selected or marked by the stale request |
| `TestUnacknowledgedCancelPersistsIntentBeforeWire` | lifecycle + real SQLite | A failed intent write sends no cancel, and routine inventory updates cannot erase a sent intent |

Assertions use `errors.Is` for both sentinels. The existing
`TestManager_CancelAgent_DispatchCancelNotAcknowledgedEscalatesImmediately`,
`TestManager_CancelAgent_EscalatesWhenAgentHangs`,
`TestManager_CancelAgent_EscalationDoesNotDeadlockOnReentrantReadySubscriber`,
`TestDispatchCompletion_WakeupAfterNumberedCompletion`, and
`TestHandleStreamDisconnectPreservesExecutionAfterCancelEscalation` must stay
green. Update an existing assertion only where it pins `agent.ready` on the
unacknowledged path, and record that change under Results.

## Acceptance

1. Real ACP and WS tests distinguish provider acknowledgement, local SDK
   cancellation, accepted-but-unsent, timeout, and response loss. Delayed or
   duplicate requests never notify a replacement or notify the owner twice.
2. Exact durable intent precedes wire send. An unresolved intent and a
   quarantined execution refuse prompt admission and state-changing
   projection without corrupting ordered journal progress.
3. A repeated cancel observes the same immutable timeout and permits only
   exact-stop recovery. Pre-wire disconnect and native no-RPC behavior are
   unchanged.

## Verification

From `apps/backend`:

    go test -race ./internal/agent/runtime/lifecycle -run 'TestManager_CancelAgent|TestWakeup|TestUnacknowledgedCancel|TestDispatchCompletion|TestHandleStreamDisconnectPreservesExecutionAfterCancelEscalation|TestCancelAgentEscalation|TestCancelEscalation' -count=1
    go test ./internal/agent/runtime -count=1
    go test -race ./internal/agentctl/server/adapter/transport/acp -run 'Test.*Cancel' -count=1
    go test -race ./internal/agentctl/server/api ./internal/agent/runtime/agentctl ./internal/agent/runtime/lifecycle ./internal/task/repository/sqlite -run 'TestExactCancel|TestUnacknowledgedCancelPersistsIntent' -count=1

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
- `apps/backend/internal/agent/runtime/agentctl/agent.go`
- `apps/backend/internal/agent/runtime/agentctl/client_stream.go`
- `apps/backend/internal/agent/runtime/lifecycle/persistence.go`
- `apps/backend/internal/task/repository/sqlite/executor.go`
- `apps/backend/internal/agentctl/server/api/agent.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go`
- Tests listed above

## Results

Not started.
