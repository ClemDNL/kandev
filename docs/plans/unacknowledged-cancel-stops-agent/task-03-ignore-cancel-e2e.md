---
id: "03-ignore-cancel-e2e"
title: "Ignore-cancel mock, E2E, and public docs"
status: pending
wave: 3
depends_on:
  - "01-lifecycle-unacknowledged-cancel"
  - "02-orchestrator-stop"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002
  - REQ-UI-CANCEL-TURN-PROGRESS-001
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.1
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.2
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.3
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.4
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.7
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.11
  - AC-UI-CANCEL-TURN-PROGRESS-001.9
  - AC-UI-CANCEL-TURN-PROGRESS-001.12
  - AC-UI-CANCEL-TURN-PROGRESS-001.14
  - AC-UI-CANCEL-TURN-PROGRESS-001.15
system_design:
  - ../../specs/tasks/system-design/unacknowledged-cancellation-stop.md
  - ../../specs/tasks/system-design/unacknowledged-cancellation-scope.md
  - ../../specs/tasks/system-design/unacknowledged-cancellation-fences.md
  - ../../specs/ui/system-design/cancel-turn-progress.md
---

# Task 03: Ignore-cancel mock, E2E, and public docs

## Summary

Reproduce the incident through the real stack. The mock agent ignores
`session/cancel` and keeps streaming turn output. On desktop and phone, Stop
must settle the session, keep it input-ready, end the abandoned output, and
answer the next message from a replaced execution. Re-run the existing flows
that now take the stop path, and document the outcome.

## In scope

- Mock agent (`apps/backend/cmd/mock-agent`): `/e2e:ignore-cancel <marker>`.
  - Emits `<marker>` as text, then starts one execute-kind tool. Every 250ms it
    emits an in-progress tool update and a text chunk `IGNORE_CANCEL_TICK <n>`,
    for a bounded duration with a 60s default, then ends the turn.
  - `Cancel` for that session returns without cancelling the prompt. Emission
    uses a context detached from ACP request cancellation, so only process exit
    ends it, as with the observed omp turn.
  - Implement the command next to `cancelHoldAcceptanceMarker` in `main.go`, or
    in a new `ignore_cancel.go`.
- Mock unit test `TestIgnoreCancelPromptKeepsStreamingAfterCancel` in
  `apps/backend/cmd/mock-agent`. A Cancel notification must not end emission or
  return the prompt. Use a short configured duration; no fixed sleeps longer
  than the tick.
- Desktop E2E `apps/web/e2e/tests/session/unacknowledged-cancel-stop.spec.ts`
  and phone E2E
  `apps/web/e2e/tests/session/mobile-unacknowledged-cancel-stop.spec.ts`.
  Share a helper if the bodies match. Keep the default e2e join timeout (3s);
  do not override `KANDEV_E2E_PROMPT_CANCEL_JOIN_TIMEOUT`.
  1. Seed an idle session. Send `/e2e:ignore-cancel <unique marker>` and wait
     for its acceptance marker and at least one tick.
  2. Only after the marker, capture nonempty `agent_execution_id` A and the
     isolated host mock's PID plus process birth identity; confirm it is live
     and owns this turn.
  3. Activate `cancel-agent-button` (desktop click, phone tap) and expect its
     existing disabled "Cancelling..." state.
  4. Await the cancel response or authoritative settled pending projection.
     Immediately assert the captured process has exited, before waiting for
     any idle control or sending follow-up. This is the pre-fix RED, not
     runtime inventory, agentctl-server exit or a new execution ID.
  5. Confirm `WAITING_FOR_INPUT`, idle composer, and task not `IN_PROGRESS`.
     Compare the old message contents and revisions (or tick watermark)
     across settled reload and follow-up to catch in-place updates.
  6. Send `/e2e:simple-message` and expect its mock response.
  7. Expect nonempty `agent_execution_id` B to differ from A.
  8. Phone only: the cancel control keeps a touch target of at least 44px, and
     the document has no horizontal overflow (reuse
     `assertNoDocumentHorizontalOverflow`).
  Use no new fixed sleeps; `pnpm e2e:sleep-ratchet` must pass.
- Make the existing disabled shared cancel control visible while the selected
  session's authoritative `cancellation_pending` is true even after
  `isWorking` becomes false. Keep `showCancelAgent={false}` authoritative.
  Suppress only premature idle Send, not existing active queue behavior.
  Reuse `ChatInputContainer` and the shared submit state; no extra control.
- Desktop and phone: hold a deterministic bounded fixture barrier after
  the real `WAITING_FOR_INPUT` write and before receipt retirement. Use the
  isolated test harness only; no production debug flag or browser state
  injection. Assert REST/subscription still report pending, the visible
  disabled control persists across reload, and the same slot shows idle only
  after releasing the barrier and observing authoritative settlement.
  Cover the corresponding pending/not-working and excluded-surface cases in
  the composer component tests.
- Plumb `cancellation_epoch` through boot, REST and the authenticated initial
  subscription/live projection. Current socket snapshots establish epoch,
  not stale responses; revisions order only within epoch. Extend store merge
  tests for delayed old-connection snapshots/events, old REST, and stale
  optimistic state. Test an open desktop and phone page reconnecting after
  multiple earlier cancels: before restart use a high revision, then verify
  recovered pending and its lower-revision clear without reload. Hold/release
  an old transport input to prove it cannot overwrite either new projection.
- On the real gateway hold the new epoch snapshot after sampling pending,
  deliver its newer live clear first, then release the older snapshot.
  Both composers must finish settled. Also inject a post-idle settlement
  failure and prove the same enabled Cancel control retries the exact
  intent and a follow-up is delivered once, without restarting. Also test a
  duplicate `session.subscribe` and a failed or empty snapshot read: the
  marked snapshot or bounded REST fallback establishes the epoch, and the
  composer is never stuck in Cancelling.
- Add `tests/session/unacknowledged-cancel-stop-containment.spec.ts` (an `/e2e:ignore-cancel` variant whose tool double-forks a `setsid` child; assert it exits after exact stop). It runs only with the `realLeaf` e2eTuning switch (fake leaf off, real probe) on a delegated Linux host, and fails rather than skips there; elsewhere it asserts legacy cancel.
- Add a CI job on `ubuntu-24.04` that runs the setsid variant and the real
  cgroup tests through `sudo systemd-run --scope -p Delegate=yes --uid=$(id -u)
  --gid=$(id -g)` (binaries built as the user); there they fail rather than skip. The
  main desktop and phone specs run against the fake-leaf E2E profile (scope
  design, test seam) and are routed to every shard; a bare container has no
  delegation evidence and is not a CI option.
- Exactly `tests/session/resilient-output-delivery.spec.ts` (desktop and mobile) and `tests/chat/queue-admission-reliability.spec.ts` gain a process-exited assertion (the exception to the rule against editing passing cancel-hold specs); the acknowledged guards gain a same-process-alive assertion. A fallback to legacy cancel fails. The fake leaf is global under the e2e environment.
- Also re-run the journal and delivery specs (`tests/session/durable-stream-recovery`, `durable-record-recovery`, `delivery-retention`, `pruned-delivery-recovery`, `fresh-start-submission-recovery`, `history-continuation-recovery`, `session-stream-overload-isolation`, `delivery-storage-diagnostics`, their mobile variants and `tests/chat/send-now-not-delivered`) on the qualified profile, and once with the `forceUnqualified` switch in one extra shard so the legacy ACK path keeps browser coverage; until the flag is promoted in prod, that shard re-runs every cancel-hold and delivery spec above, not a sample.
- Public docs also say exact stop ends the agent's earlier background workloads.
- The fake leaf kills by agentctl's spawn record for every launch; the mock writes a per-session PID file for every launch; a `forceUnqualified` switch (not fake-leaf off) gives legacy coverage and each spec asserts its qualification state at start.
- Test mechanisms live in the `e2eTuning` block of `profiles.yaml` (never dev
  or prod): a fake-leaf switch (still kills and proves exit of the mock process tree; honored only under the e2e environment in backend and agentctl), a settlement-hold file barrier, a post-idle settlement failure
  injector, and a mock-agent PID file written next to the marker. Add them to
  the plan inventory.
- Extend `session-merge.ts` and its ws handlers (`agent-session.ts`,
  `session-activity.ts`) for the revision-per-tuple-change rule, with a new
  `session-merge-cancellation.test.ts` (equal-revision stale REST case).
- Public docs: add one sentence to the cancellation paragraph in
  `docs/public/agents-and-profiles.md` (section "Handle a quiet agent turn").
  It says that if the agent does not stop within a few seconds, Kandev stops the
  agent process and keeps the session. Agents that support session restore
  resume the conversation on the next message. Add a note that
  agents must be stopped and delivery drained before downgrading Kandev, and
  that processes started outside the agent's cgroup, for example by an
  already-running daemon, are not stopped. State the outcome for service,
  npx, desktop and Docker installs (qualified only with delegation).
  Do not use em dashes.

## Out of scope

- New controls or a new composer layout (the only new copy is the `cancellation_in_progress` and updater refusal messages in all locales).
- Rewriting existing `/e2e:cancel-hold` specs, unless a re-run fails because it
  pinned the old process-retaining behavior. In that case update only the
  pinned assertion to the new contract and record it under Results.

## ASCII UI preview

**UI-01: Pending stop in the task chat composer** ([plan context](plan.md#ascii-ui-preview)).
Same inline slot on desktop and phone; only existing touch sizing differs.
The transcript remains the scroll owner; this does not add a drawer or route.

```text
Current:  WAITING_FOR_INPUT + pending  [Message input] [Send]
Revised:  WAITING_FOR_INPUT + pending  [Message input] [Cancelling (disabled)]
Settled:  WAITING_FOR_INPUT + settled  [Message input] [Send]
```

The drawing expands the existing icon's accessible label; it does not add
visible copy. Verify AC-002.7 in Chromium and mobile-chrome with the real
settlement barrier. Preserve 28px desktop and at least 44px phone hit targets.

## Existing flows to re-run

Timeout/stop-path guards use the default 3s join and a longer hold:

- `tests/session/resilient-output-delivery.spec.ts`,
  `tests/session/mobile-resilient-output-delivery.spec.ts`.
- `tests/chat/queue-admission-reliability.spec.ts` (lost accepted Quick Chat
  response case; its mobile variant does not cancel).

Stall specs (`tests/session/stall-notice-recovery.spec.ts` and mobile): the uncertain variant cancels through the stall notice and then kills the runtime child, which now settles through exact reconciliation (`WAITING_FOR_INPUT`, no failure, no uncertain `agent_delivery_recovery`). Keep the original uncertain assertions on the `forceUnqualified` shard and add separate qualified-path tests (desktop and mobile) for the new `WAITING_FOR_INPUT` outcome (fences design); each test is gated by its asserted qualification state (skip when the state does not match), so a file holds both variants.

Acknowledged/same-process guards:

- Desktop/mobile `cancel-turn-availability.spec.ts` (idle cancel visibility after settlement).
- `tests/chat/message-queue.spec.ts` Send now with hold `8s` and join `12s`.

- Desktop/mobile `mcp-pending-changes.spec.ts` and
  `mcp-session-exclusions.spec.ts`: hold overridden to `0s`.
- `tests/chat/cancel-progress-task-switch.spec.ts`: join overridden to `120s`.
- `tests/chat/mobile-cancel-progress-reload.spec.ts`, desktop/mobile
  `queued-prompt-cancel.spec.ts`, and `quick-chat-cancel-palette.spec.ts`:
  join overridden to `12s`.

## Acceptance

1. The pre-fix desktop spec fails the exact PID/birth liveness assertion at
   step 4, before follow-up/readiness recovery. The corrected desktop and phone
   flows prove the old process has exited. Task 02 covers inconclusive recovery.
2. Both projects keep the disabled control visible across idle projection
   and reload while settlement is blocked. The slot returns to idle only
   after completion, with existing touch geometry and no overflow.
3. Public docs validation passes.

## Verification

From `apps/backend`:

    go test ./cmd/mock-agent -run 'TestIgnoreCancel' -count=1

From `apps/backend`:

    go test -race ./internal/gateway/websocket ./internal/orchestrator -run 'TestSessionSubscribeCancellationSnapshot|TestCancellationProjection' -count=1

From the repository root:

    pnpm --dir apps/web exec vitest run hooks/domains/system/use-self-update.test.ts hooks/message-request.test.ts components/task/chat/chat-input-container.test.tsx components/task/chat/chat-input-toolbar.test.tsx lib/state/slices/session/session-slice.upsert.test.ts lib/state/slices/session/session-merge-cancellation.test.ts

    pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/session/unacknowledged-cancel-stop.spec.ts
    pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-unacknowledged-cancel-stop.spec.ts
    pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/chat/mcp-pending-changes.spec.ts tests/chat/mcp-session-exclusions.spec.ts tests/session/resilient-output-delivery.spec.ts tests/chat/queue-admission-reliability.spec.ts tests/chat/cancel-progress-task-switch.spec.ts tests/chat/queued-prompt-cancel.spec.ts tests/chat/quick-chat-cancel-palette.spec.ts
    pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-mcp-pending-changes.spec.ts tests/chat/mobile-mcp-session-exclusions.spec.ts tests/session/mobile-resilient-output-delivery.spec.ts tests/chat/mobile-cancel-progress-reload.spec.ts tests/chat/mobile-queued-prompt-cancel.spec.ts
    pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/session/durable-stream-recovery.spec.ts tests/session/durable-record-recovery.spec.ts tests/session/delivery-retention.spec.ts tests/session/pruned-delivery-recovery.spec.ts tests/session/fresh-start-submission-recovery.spec.ts tests/session/history-continuation-recovery.spec.ts tests/session/session-stream-overload-isolation.spec.ts tests/session/delivery-storage-diagnostics.spec.ts tests/chat/send-now-not-delivered.spec.ts
    pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-durable-stream-recovery.spec.ts tests/session/mobile-durable-record-recovery.spec.ts tests/session/mobile-delivery-retention.spec.ts tests/session/mobile-pruned-delivery-recovery.spec.ts tests/session/mobile-fresh-start-submission-recovery.spec.ts tests/session/mobile-history-continuation-recovery.spec.ts tests/session/mobile-session-stream-overload-isolation.spec.ts tests/session/mobile-delivery-storage-diagnostics.spec.ts tests/chat/mobile-send-now-not-delivered.spec.ts
    KANDEV_E2E_FORCE_UNQUALIFIED=1 pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/session/durable-stream-recovery.spec.ts tests/session/durable-record-recovery.spec.ts tests/session/delivery-retention.spec.ts tests/session/pruned-delivery-recovery.spec.ts tests/session/fresh-start-submission-recovery.spec.ts tests/session/history-continuation-recovery.spec.ts tests/session/session-stream-overload-isolation.spec.ts tests/session/delivery-storage-diagnostics.spec.ts tests/chat/send-now-not-delivered.spec.ts tests/session/resilient-output-delivery.spec.ts tests/chat/queue-admission-reliability.spec.ts tests/session/stall-notice-recovery.spec.ts
    KANDEV_E2E_FORCE_UNQUALIFIED=1 pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-durable-stream-recovery.spec.ts tests/session/mobile-durable-record-recovery.spec.ts tests/session/mobile-delivery-retention.spec.ts tests/session/mobile-pruned-delivery-recovery.spec.ts tests/session/mobile-fresh-start-submission-recovery.spec.ts tests/session/mobile-history-continuation-recovery.spec.ts tests/session/mobile-session-stream-overload-isolation.spec.ts tests/session/mobile-delivery-storage-diagnostics.spec.ts tests/chat/mobile-send-now-not-delivered.spec.ts tests/session/mobile-resilient-output-delivery.spec.ts tests/session/mobile-stall-notice-recovery.spec.ts
    sudo systemd-run --scope -p Delegate=yes --uid=$(id -u) --gid=$(id -g) env PATH="$PATH" HOME="$HOME" KANDEV_REQUIRE_CGROUP_TESTS=1 KANDEV_E2E_REAL_LEAF=1 "$(command -v pnpm)" --dir apps/web e2e:run --host --shards 1 --project chromium tests/session/unacknowledged-cancel-stop-containment.spec.ts   # CI fails on any skip
    go test ./internal/profiles -count=1   # from apps/backend, after the e2eTuning edit
    pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/session/stall-notice-recovery.spec.ts tests/chat/message-queue.spec.ts
    pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-stall-notice-recovery.spec.ts
    node scripts/validate-public-docs.mjs
    pnpm --dir apps/web e2e:sleep-ratchet
    bash scripts/lint-go-changed <changed .go files>

## Likely files

- `profiles.yaml` (`e2eTuning`), the CI workflow files, `apps/web/lib/state/slices/session/session-merge.ts`, the ws handlers and the gateway client, and the mock PID file
- Add one shared `cancellation_in_progress` code-to-i18n mapping in all locales and cover it in the component tests of the refused surfaces.
- Create `hooks/message-request.test.ts` (new) for the refusal handling.
- Map the updater `downgrade_blocked_by_active_agents` code to localized copy in all locales in `use-self-update.ts` (see the localization guide).
- Cover every cancellation consumer (palette, stall-notice action, queue controls and pills, `use-continue-turn-error`, kanban and drawer status) with component tests for pending, retryable and summary-only hydration (fences design).
- Plumb `cancellation_retryable` through the web session types, `session-merge.ts` and the ws handlers, and enable the idle composer Cancel while it is set (component tests in `chat-input-container` and `chat-input-toolbar`).
- Web `message.add` callers (`app/office/tasks/[id]/advanced-panels/chat-panel.tsx`, `components/task/task-changes-panel.tsx`, `components/task/use-review-dialog.ts`, `hooks/message-request.ts`, `review/use-send-finding-to-agent.ts`, `kanban/use-plan-actions.ts`, `comments/use-run-comment.ts`, `session/use-request-changes-walkthrough.ts`) handle the `cancellation_in_progress` refusal through the existing error path, and the composer submit with typed content during the fence is refused the same way.
- `apps/backend/internal/task/handlers/task_session_summary_projection.go`, `apps/backend/internal/backendapp/boot_state_task_detail.go`
- `apps/backend/cmd/mock-agent/main.go`
- `apps/backend/cmd/mock-agent/ignore_cancel.go` (new)
- `apps/backend/cmd/mock-agent/ignore_cancel_test.go` (new)
- `apps/web/e2e/tests/session/unacknowledged-cancel-stop.spec.ts` (new)
- `apps/web/e2e/tests/session/mobile-unacknowledged-cancel-stop.spec.ts` (new)
- `apps/web/components/task/chat/chat-input-container.tsx`
- `apps/web/components/task/chat/chat-input-toolbar-primitives.tsx`
- The corresponding `*.test.tsx` files listed in Verification.
- `docs/public/agents-and-profiles.md`

## Results

Not started.
