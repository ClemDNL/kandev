---
id: "01-lifecycle-unacknowledged-cancel"
title: "Authoritative cancel outcome and quarantine"
status: pending
wave: 1
depends_on:
  - "00-downgrade-refusal"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.4
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.5
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.6
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.9
system_design:
  - ../../specs/tasks/system-design/unacknowledged-cancellation-stop.md
  - ../../specs/tasks/system-design/unacknowledged-cancellation-scope.md
  - ../../specs/tasks/system-design/unacknowledged-cancellation-fences.md
---

# Task 01: Authoritative cancel outcome and quarantine

## Summary

Bind managed ACP cancellation to the dispatched prompt and authenticated
process. Make the peer's outcome authoritative, then keep pending or
unacknowledged work fenced against new dispatch and stale projection.

## In scope

- Bind startup, initialize and verified adoption in journal and non-journal
  paths to the same authenticated instance, manager ID and process generation.
  Expose the exact cancel WS action and outcome lookup; never send a legacy
  nil payload as fallback. Bind the operation to an immutable peer RPC/foreground
  revision (including same-generation steer handoff and synthetic wakeups).
  Negotiate exact support on the effective authenticated ACP v1 adapter
  before intent. ACP v2 retains its existing cancellation; verified fallback
  to v1 rebinds capability. An old v1 peer, an uncontained binding and unqualified runtimes
  (all but standalone) keep legacy cancel and escalation unchanged with no
  intent. Containment is a per-binding attribute of the authenticated adapter.
- Carry the immutable ordered peer foreground-binding record into the
  backend turn when a synthetic RPC writes. Capture from the stored turn,
  never from a current-peer snapshot. Apply to journal and live-only
  streams; use explicit no-RPC evidence for the unchanged native path.
- Reserve before agentctl's async prompt acceptance and fence the actual ACP
  SDK frame writer, not adapter turn registration. Cancel before the writer
  claims the frame revokes the reservation and suppresses the write. Cancel
  during write waits only within its budget, and no notification precedes
  a successful full prompt write. An unwritten steer does not replace the
  still-live written predecessor; revoke the reservation and cancel the whole
  frozen wire cohort. Zero-generation wakeups with real RPCs join the same
  identity model; they are not native no-RPC work.
- Include still-open written RPCs from prior generations in the same native
  ACP session after a provider-attested foreground-idle handoff. Preserve
  normal handoff admission and separate backend turn/submission ownership.
- Consolidate `waitForPromptRPCAfterCancel` and `settleUserCancelledPrompt`
  around one committed per-operation result. Only provider terminal proof for
  every written cohort member acknowledges; commit timeout before ending the
  SDK context. Retain the result on the peer after the waiter exits; a lost
  response uses exact query/retry, not a second provider notification.
- Route all ACP `session/cancel` producers through one revision-scoped writer
  arbiter, including native retry, delivery pressure, offline budget and
  legacy client requests. Pin asynchronous ownership when scheduled and
  revalidate before write; join the same in-flight outcome without resending
  or letting a local SDK abort replace authoritative evidence.
  Budget shared writer acquisition and actual full-frame writes, including
  competing SDK responses. A poisoned writer revokes queued writes and
  commits one exact stop-only `write_broken` result for the captured RPC.
- Persist the exact cancel sequence on issue and terminal outcome before
  receipt retirement. Recovery retries the same operation across intent-before-
  write, pre-admission reply loss and receipt retirement; peer lookup absence
  is never unsent. Use the retained peer high-water mark to reject delayed
  duplicates after retirement. Persist no-notification on a definitive
  first-attempt pre-wire rejection. Tombstone while retaining the pin,
  commit fence release with durable finalization, then unpin. Task 02 wires
  full startup continuation and post-stop settlement.
- Resolve an unseen request for a definitively superseded revision by
  atomically recording `superseded_not_admitted` under peer admission.
  Tombstone the exact sequence so delayed originals cannot select the
  new foreground; do not treat absent receipt as unsent.
- Persist a draft before first contact, prepare the exact non-notifying
  peer pin, then arm by SQL CAS before sending cancel. Only an unarmed draft
  can be abandoned on definitive authenticated instance absence/refusal.
  Recovery of a lost prepare reply keeps the same operation/pin.
- Reserve the captured backend execution against final prompt/steer
  admission under `promptLifecycleMu`. Use exact CAS to persist pending
  intent in the keyed obligation table before sending anything. Keep the reservation
  across I/O without holding the mutex; revalidate before marking
  quarantine. Conflict neither marks nor stops a successor. Distinguish
  proven unsent/acknowledged, unacknowledged, and unresolved sent outcomes.
  An unresolved sent outcome stays blocked without claiming timeout.
- Make the client lease and websocket writer admission on this path
  deadline-aware in their existing lock order; check ownership and context at
  actual send. A held writer or lease must not cause a late wire write. Reuse
  the bounded transport for Task 02's proof/replay operations.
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

- On the unacknowledged and `write_broken` paths, skip
  `CancelDeliverySubmission` and the reusable `cancelEscalatedPromptGeneration`
  marker; the submission stays live or `interrupted_unknown` until exact reap.
- Define `lifecycle.ErrCancelNotAcknowledged` as in the [scope design](../../specs/tasks/system-design/unacknowledged-cancellation-scope.md#unacknowledged-outcome-sentinel).
- Bump the `kdlbs/acp-go-sdk` fork (`go.mod` replace): per-connection option suppressing SDK-originated `session/cancel` and `$/cancel_request`, pending-entry retention and a reader-level terminal observation hook. Pin RPC IDs in a wrapper writer at `peerInput`.
- In `cancelAgentExecution`, the `finished==nil && !dispatchOnly` branch (wakeup-driven turns with no backend `promptFinished`) must consult the captured synthetic binding and route a committed timeout or `write_broken` to quarantine plus `ErrCancelNotAcknowledged`, not return nil.
- Pass the effective flag value to agentctl with each instance and agent launch request (a surviving controller keeps stale startup config; a mismatch is unqualified) so flag-off launches create no leaf and spawn as today (tests: flag-off launch asserts no leaf; survival-on flag flip).
- Qualify streams only from admission-time inputs and require a proof-required stream for exact-cancel admission (fences design; test: legacy-admitted stream then v2-to-v1 fallback).
- Add the runtime flag `features.exactAgentStop` (`RestartRequired`, not live-mutable) (`KANDEV_FEATURES_EXACT_AGENT_STOP`; see the scope design; off in prod and dev when merged, on in e2e under the documented exception) consulted at capability negotiation and stream admission; off means legacy cancel and legacy streams for new bindings, and an existing stream re-admits as legacy after its harness ends. Test both states.
- Provide the test-only fake containment leaf (see the scope design's test seam); only the cgroup probe and fork-race tests need a real delegated cgroup.
- Advertise the exact-cancel capability only together with WO-02's `stop-exact` (one merge) and only for a contained process generation.
- agentctl refuses reclaim, shutdown and destructive calls for a pinned
  instance from a non-negotiated backend. The durable refusal marker is WO-00.
- Defer failure projection for a disconnect of the quarantined generation
  (see the [scope design](../../specs/tasks/system-design/unacknowledged-cancellation-scope.md)).

## Out of scope

- Any orchestrator change or process stop (Task 02).
- Missing completion after a genuine provider acknowledgement; pre-wire
  disconnected stream and existing cancel grace durations. Those contracts
  stay unchanged.

## Regression tests

Write causal regressions first. Keep unchanged behavior cases as guards.

| Test | File | Fails before because |
| --- | --- | --- |
| `TestExactCancelFlagOffNegotiatesLegacy` | `runtimeflags` + lifecycle tests | Flag off: new bindings and streams negotiate legacy and cancel stays legacy; flag on: exact; an existing stream re-admits as legacy after its harness ends |
| `TestExactCancelPermissionNotApprovedAfterCommittedTimeout` | agentctl ACP tests | A `session/request_permission` after a committed timeout, `write_broken` or pending-unknown is answered cancelled, not auto-approved; permission responses and session mutations are refused |
| `TestExactCancelSDKOptionScopedToPrompt` | fork and `server/acp` tests | A timed-out non-prompt request is cleaned up and still sends `$/cancel_request`; only prompt cohort members are suppressed |
| `TestManager_CancelAgent_NotAcknowledgedMarksExecution` | `manager_interaction_cancel_test.go` | The error lacks `ErrCancelNotAcknowledged` and the flag does not exist |
| `TestManager_CancelAgent_NotAcknowledgedPublishesNoAgentReady` | `manager_interaction_cancel_test.go` | Escalation publishes `agent.ready` and requests MCP reconfiguration; assert neither, for the ordinary and dispatch-only branches |
| `TestManager_CancelAgent_DispatchNotAcknowledgedMarksExecution` | `manager_interaction_dispatch_cancel_test.go` (fixture option `cancelNotAcknowledged`) | Same as the first row |
| `TestManager_CancelAgent_DispatchNotAcknowledgedOwnershipLostIsUnmarked` | `manager_interaction_dispatch_cancel_test.go` | A successor that took ownership must get `ErrPromptActivityNotOwned`, no sentinel, and no flag |
| `TestExactCancelCommittedTimeoutSurvivesSDKReturn` | `adapter_prompt_cancel_test.go`; real ACP connection | Provider never responds; local waiter exits first and cannot turn the committed timeout into acknowledgement |
| `TestUnacknowledgedCancelSyntheticWakeupQuarantines` | `manager_interaction_cancel_test.go` + real ACP | RED at base: an ignored cancel of a synthetic wakeup turn returns nil today; it must quarantine and return the sentinel |
| `TestExactCancelNoSDKOriginatedCancels` | real ACP connection | After a committed timeout and after the OpenCode diagnostic end, the wire carries zero SDK-originated `session/cancel` and `$/cancel_request` frames and the pending entry is retained until exact retirement |
| `TestExactCancelLostReplyRetainsOutcome` | `server/api` WS integration | Drop the timeout reply, reconnect after local prompt release; query/retry finds the same outcome and provider receives one cancel |
| `TestExactCancelRejectsReplacementBeforeAdapterSelection` | `server/api` WS integration (non-journal ACP) | Delayed request cannot notify a replacement even if it reuses the same instance and prompt number |
| `TestExactCancelAcceptedBeforeRPCRegistration` | `server/api` WS integration | Hold peer async launch after acceptance; cancellation proves unsent and releases the hold without provider dispatch |
| `TestExactCancelRegisteredBeforeWire` | real ACP/WS boundary | Hold after turn registration; parent RPC suppressed before write, and a claimed write orders cancel behind the full frame |
| `TestExactCancelBindsSameGenerationSteerAndWakeup` | real ACP/WS boundary | Opposite sides of handoff notify different captured RPC owners with the same backend number; a written generation-zero wakeup gets its own owner |
| `TestExactCancelRequiresSteerCohortTerminalEvidence` | real ACP barrier | Cancel after reservation transfer but before steer write: written predecessor ignores cancel and wins timeout, not unsent. With both written, successor response alone still cannot acknowledge |
| `TestExactCancelArbitratesBackgroundWriters` | real ACP/process fixture | Race native retry and pressure with exact cancel, and delay offline budget across handoff; one notify, no stale successor mutation or local-only acknowledgement |
| `TestExactCancelLegacyPeerNegotiatesBeforeIntent` | real legacy WS router + repository | A legacy peer, an uncontained binding on a capable agentctl or an unqualified runtime keeps the existing legacy cancel and escalation and allocates no intent; the existing prompt later completes and admits a new one |
| `TestExactCancelRecoversReceiptExchange` | real SQLite and non-journal ACP/WS | Crash after intent before send, lose reply before peer admission with delayed original, and crash/lose reply at both retirement boundaries; never misreport unsent or issue a second cancel |
| `TestExactCancelCrossGenerationForegroundIdleHandoff` | real ACP barrier | Old logical RPC remains open, new one returns after cancel: no acknowledgement until old RPC also ends; no change to ordinary handoff admission or logical ownership |
| `TestExactCancelTombstonesSupersededFirstSend` | real non-journal ACP/WS and restarted SQLite | Persist intent, withhold first send, finish original and synthetic successor; retry reports superseded, retires, and never notifies the successor including when the original arrives late |
| `TestExactCancelNegotiatesEffectiveACPAdapter` | real v2 and fallback WS fixtures | V2 keeps acceptance/event-driven normal cancel; authenticated initialization fallback uses v1 capability and never inherits a stale prior binding |
| `TestExactCancelSyntheticTurnBindsObservedRevision` | real ACP/WS (journal and live-only variants) | A is backend-visible, withhold later frames, finish A and put B on the wire before the first capture; Stop cannot notify or reap B and must not resolve identity from the current peer |
| `TestExactCancelSyntheticBindingSurvivesDroppedBoundary` | real non-journal ACP/WS | Drop the initial synthetic binding frame, reconnect and receive later A activity with its immutable binding. Stop A on that evidence; if B replaces A before admission the same request cannot notify B |
| `TestExactCancelCannotArmUnpinnedDraft` | exact peer + SQLite | Peer lookup/reclaim wins after draft but before prepare; disarm the draft and prove a late continuation cannot arm it or send a provider cancel |
| `TestExactCancelRetiresArmedUnsentPin` | real peer/SQLite transport restart | Arm, expire before WS write, drop retirement reply, run real idle sweep and reopen. Pin survives until durable release. Separately lose the unpin reply and prove idempotent finalization and no delayed provider cancel |
| `TestExactCancelFencesBrokenProviderWrite` | real ACP short-write and blocked-writer fixtures | A partial/error or indefinitely stalled write is boundedly revoked and grants only exact-process stop, never acknowledgement, unsent disposition, or a late cancel on the broken transport |
| `TestExactCancelFencesBrokenNotificationWrite` | real ACP/WS | With prompt on wire, stall an unrelated SDK response holding the writer, then separately short-write or block the cancel frame. Bounded revocation yields one stop-only result, no late/duplicate notification and no false acknowledgement |
| `TestExactCancelTransportAdmissionDeadline` | lifecycle + client WS | Hold teardown writer and socket writer separately: no late send, pending proof recoverable when send already occurred |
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
| `TestExactCancelPinnedInstanceRefusesNonNegotiatedBackend` | real peer | A non-negotiated backend cannot reclaim, shut down or delete a pinned instance |
| `TestExactCancelStreamDisconnectDuringQuarantine` | `manager_events_routing_test.go` + journal | Disconnect, including generation-zero synthetic turns and rebind/replacement callers, before and after reap: no Failed status, no `AgentFailed`, submission kept for exact settlement |
| `TestUnacknowledgedCancelKeepsSubmissionUntilReap` | `manager_interaction_dispatch_cancel_test.go` + journal | RED: after escalation the submission is live or `interrupted_unknown`, not cancelled, and the reusable marker is unset until exact reap |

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
    go test ./internal/runtimeflags ./internal/common/config ./internal/profiles -count=1
    pnpm --dir ../web exec vitest run lib/state/slices/features
    go test -race ./internal/agentctl/server/adapter/transport/acp -run 'Test.*Cancel' -count=1
    go test -race ./internal/agentctl/server/api ./internal/agent/runtime/agentctl ./internal/agent/runtime/lifecycle ./internal/task/repository/sqlite -run 'TestExactCancel|TestUnacknowledgedCancelPersistsIntent' -count=1
    go test -race ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/journal -run 'TestExactCancel|TestTerminal' -count=1
    go run ./cmd/sqlguard ./internal
    go test -race ./internal/persistence/storeconformance -count=1
    KANDEV_TEST_POSTGRES_DSN=<dsn> go test -race ./internal/task/repository/sqlite ./internal/persistence/storeconformance -count=1

From the repository root:

    bash scripts/lint-go-changed <changed .go files>

## Likely files

- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/types.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction_dispatch_cancel.go`
- `apps/backend/internal/agent/runtime/lifecycle/execution_store.go`
- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/go.mod` (ACP SDK fork replace) and the fork's `connection.go`/`client_gen.go`
- `profiles.yaml` (`features`), `apps/backend/internal/common/config/config.go`, `apps/backend/internal/runtimeflags/` and `apps/web/lib/state/slices/features/types.ts` (the runtime flag)
- `apps/backend/internal/agent/runtime/errors.go`
- `apps/backend/internal/agent/runtime/agentctl/agent.go`
- `apps/backend/internal/agent/runtime/agentctl/client_stream.go`
- `apps/backend/internal/agent/runtime/lifecycle/persistence.go`
- `apps/backend/internal/task/repository/sqlite/executor.go`
- `apps/backend/internal/agentctl/server/api/agent.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go`
- `apps/backend/internal/agentctl/server/acp/connection.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/native_retry_wait.go`
- `apps/backend/internal/agentctl/server/process/delivery_pressure.go`
- `apps/backend/internal/agentctl/server/process/offline_budget.go`
- Tests listed above

## Results

Not started.
