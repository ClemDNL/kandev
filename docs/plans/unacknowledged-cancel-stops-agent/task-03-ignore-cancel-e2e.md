---
id: "03-ignore-cancel-e2e"
title: "Ignore-cancel mock, E2E, and public docs"
status: planned
wave: 3
depends_on:
  - "01-lifecycle-unacknowledged-cancel"
  - "02-orchestrator-stop"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.1
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.2
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.3
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.4
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.7
system_design:
  - ../../specs/tasks/system-design/workflow-cancelled-turn-completion.md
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
  1. Seed an idle session and record `agent_execution_id` A from
     `apiClient.listTaskSessions`.
  2. Send `/e2e:ignore-cancel <marker>` and wait for the marker and at least one
     tick.
  3. Activate `cancel-agent-button` (click on desktop, tap on phone). Expect the
     existing disabled "Cancelling..." state, then the idle composer.
  4. Expect the session to be `WAITING_FOR_INPUT` and the task not to be
     `IN_PROGRESS`.
  5. At observed Stop settlement and before any follow-up, assert the original
     mock process has exited. Use the isolated host fixture to capture its PID
     and process birth identity before Stop and check that exact process, not
     runtime inventory, agentctl-server exit or a new execution ID. Compare
     abandoned message contents and revisions (or tick watermark) across
     settled reload and follow-up to catch in-place updates.
  6. Send `/e2e:simple-message` and expect its mock response.
  7. Expect nonempty `agent_execution_id` B to differ from A.
  8. Phone only: the cancel control keeps a touch target of at least 44px, and
     the document has no horizontal overflow (reuse
     `assertNoDocumentHorizontalOverflow`).
  Use no new fixed sleeps; `pnpm e2e:sleep-ratchet` must pass.
- Public docs: add one sentence to the cancellation paragraph in
  `docs/public/agents-and-profiles.md` (section "Handle a quiet agent turn").
  It says that if the agent does not stop within a few seconds, Kandev stops the
  agent process, keeps the conversation, and resumes it on the next message.
  Do not use em dashes.

## Out of scope

- New UI, copy in `t()` catalogs, or locale changes. None are needed.
- Rewriting existing `/e2e:cancel-hold` specs, unless a re-run fails because it
  pinned the old process-retaining behavior. In that case update only the
  pinned assertion to the new contract and record it under Results.

## Existing flows to re-run

Each cancels `/e2e:cancel-hold` with the default 3s join timeout and 8s hold,
so it now takes the stop and resume path:

- `tests/chat/mcp-pending-changes.spec.ts`, `tests/chat/mobile-mcp-pending-changes.spec.ts`
- `tests/chat/mcp-session-exclusions.spec.ts`, `tests/chat/mobile-mcp-session-exclusions.spec.ts`
- `tests/session/resilient-output-delivery.spec.ts`, `tests/session/mobile-resilient-output-delivery.spec.ts`
- `tests/chat/queue-admission-reliability.spec.ts` (the lost accepted Quick Chat
  response case cancels a held prompt through `agent.cancel`; its mobile
  variant does not cancel)

Acknowledged-path guards, which override the join timeout to 12s:
`tests/chat/cancel-progress-task-switch.spec.ts`,
`tests/chat/mobile-cancel-progress-reload.spec.ts`,
`tests/chat/queued-prompt-cancel.spec.ts`,
`tests/chat/mobile-queued-prompt-cancel.spec.ts`, and
`tests/chat/quick-chat-cancel-palette.spec.ts` (its `beforeAll` sets 12s).

## Acceptance

1. Before Tasks 01 and 02, the old exact process is still alive at step 5,
   before any follow-up can trigger readiness recovery. After them it has
   exited. Task 02 covers slow/inconclusive stop and recovery separately.
2. Desktop and phone specs pass, and the re-run list passes or has documented
   contract-only assertion updates.
3. Public docs validation passes.

## Verification

From `apps/backend`:

    go test ./cmd/mock-agent -run 'TestIgnoreCancel' -count=1

From the repository root:

    pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/session/unacknowledged-cancel-stop.spec.ts
    pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-unacknowledged-cancel-stop.spec.ts
    pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/chat/mcp-pending-changes.spec.ts tests/chat/mcp-session-exclusions.spec.ts tests/session/resilient-output-delivery.spec.ts tests/chat/queue-admission-reliability.spec.ts tests/chat/cancel-progress-task-switch.spec.ts tests/chat/queued-prompt-cancel.spec.ts tests/chat/quick-chat-cancel-palette.spec.ts
    pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-mcp-pending-changes.spec.ts tests/chat/mobile-mcp-session-exclusions.spec.ts tests/session/mobile-resilient-output-delivery.spec.ts tests/chat/mobile-cancel-progress-reload.spec.ts tests/chat/mobile-queued-prompt-cancel.spec.ts
    node scripts/validate-public-docs.mjs
    pnpm --dir apps/web e2e:sleep-ratchet
    bash scripts/lint-go-changed <changed .go files>

## Likely files

- `apps/backend/cmd/mock-agent/main.go`
- `apps/backend/cmd/mock-agent/ignore_cancel.go` (new)
- `apps/backend/cmd/mock-agent/ignore_cancel_test.go` (new)
- `apps/web/e2e/tests/session/unacknowledged-cancel-stop.spec.ts` (new)
- `apps/web/e2e/tests/session/mobile-unacknowledged-cancel-stop.spec.ts` (new)
- `docs/public/agents-and-profiles.md`

## Results

Not started.
