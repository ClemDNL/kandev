---
created: 2026-12-08
status: planned
requirements:
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002
system_design:
  - ../../specs/tasks/system-design/workflow-cancelled-turn-completion.md
legacy_specs: []
---

# Fix plan: Unacknowledged cancellation stops the agent

## Overview

A user stopped an `omp acp` turn, Kandev showed it as stopped, and five seconds
later the session returned to running on its own. The agent had ignored
`session/cancel`. Kandev released its own prompt bookkeeping but left the
process running, then treated the agent's continuing output as a new
agent-started turn. This package stops the agent process when a cancellation is
not acknowledged. It keeps the session resumable and prevents the abandoned
turn's output from reviving the session.

The user chose this policy over two alternatives: stop only on evidence of
continued activity, and never stop. The
[decision record](../../decisions/2026-12-08-unacknowledged-cancel-stops-agent.md)
captures that choice.

## Ownership and requirement conformance

Tasks own turn cancellation, prompt admission, and cancellation settlement, per
the [cancelled-turn design](../../specs/tasks/system-design/workflow-cancelled-turn-completion.md).
The intended behavior was missing from requirements. Criterion 001.1 says that
a cancelled turn stops, but the failure modes allowed escalation to reconcile
locally without stopping a working agent. This package adds
REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002 (criteria 002.1 to 002.7) and
amends the escalation failure mode to reference it. The system design gains the
[unacknowledged cancellation stop](../../specs/tasks/system-design/workflow-cancelled-turn-completion.md#unacknowledged-cancellation-stop)
section.

## Evidence and root cause

Task `f7dccba2-cc4c-4b68-8b65-01c2cebe7518`,
session `9352ffaf-bdcf-474b-80a3-dad9f04323e8`, execution `b5c9cf27-...`,
ACP session `01a255bd-...`. Times are local (UTC+1) on 2026-12-08.

| Time | Source | Event |
| --- | --- | --- |
| 14:29:00.099 | backend | User Stop: `cancelling agent turn` |
| 14:29:00.100 | agentctl | `cancelling session`; omp was streaming one long bash tool |
| 14:29:03.101 | agentctl | `in-flight session/prompt did not end after cancel; releasing prompt gate` (3s) |
| 14:29:03.110 | backend | `agent cancel not acknowledged; escalating immediately`; execution marked failed, then ready; task to `REVIEW` |
| 14:29:03.396 onward | normalized ACP | omp keeps emitting `tool_update in_progress` every ~0.6s, now with no `prompt_generation` |
| 14:29:08.463 | backend | `wakeup-driven turn detected; flipping execution back to Running` (`tool_update`) |
| 14:29:17.950 | agentctl | omp starts a new tool call and its permission request is auto-approved |
| 14:29:18.174 | backend | Task reconciled back to `IN_PROGRESS` |
| 14:29:24 and 14:29:36 | backend | User messages rejected: `agent is already running` |
| 14:29:36.267 | backend | Send now cancels again; agentctl acknowledges at once because no turn remains, and omp keeps running |
| 14:30:06.619 | backend | Prompt readiness times out after 30s; `stopping prompt-unready agent execution before resume` kills omp |
| 14:30:15.865 | backend | Resumed execution restores the ACP session; the queued message is delivered |

On 2026-12-07 at 15:51 to 15:55, execution `b26676f5-...` had the same
sequence. After the first unacknowledged cancel, Send now dispatched a new
prompt into the still-running omp turn. Across the retained agentctl logs,
omp-acp reached the unacknowledged path 13 times.

Root cause:

1. `cancelAgentExecution` (`lifecycle/manager_interaction.go`) handles
   `ErrTurnCancelNotAcknowledged` only with local escalation:
   `escalateStuckCancel` or `cancelDispatchOnlyPrompt` releases the prompt and
   marks the execution `Ready`. Nothing stops the process, though agentctl has
   already released its prompt gate.
2. Later frames from the abandoned turn carry prompt generation 0, so
   `recordActivity` (`lifecycle/manager_events.go`) does not recognize them as
   stale. It treats them as a wakeup-driven turn, sets `Running`, and publishes
   `agent.running`.

The smallest reliable reproductions are a lifecycle test with the agentctl test
server returning `ErrTurnCancelNotAcknowledged` followed by a generation-0
`tool_update in_progress`, and an orchestrator test whose mock cancellation
returns the joined not-acknowledged error.

## Scope

### In scope

- Lifecycle signal: `ErrCancelNotAcknowledged`, the sticky per-execution flag,
  suppression of `agent.ready` on unacknowledged escalation, revival fences for
  activity and unnumbered completion, admission fences for prompt, steer, and
  readiness, and sticky retry.
- Orchestrator stop helper used by both shared cancellation seams, with exact
  token-scoped teardown ownership, a detached relock, settlement to
  `WAITING_FOR_INPUT`, and the workflow context reset quiescence rule.
- A mock-agent scenario that ignores `session/cancel`, plus desktop and phone
  E2E coverage.
- Re-running the existing E2E flows that cancel `/e2e:cancel-hold` past the
  default grace, which now stop the process.
- One public documentation sentence describing the new outcome.

### Out of scope

- Agent-side cancel compliance in omp or other providers.
- Changing the prompt-cancel join timeout, `cancelWaitTimeout`, or
  `cancelEscalationTimeout`.
- Passthrough terminal sessions, disconnected-stream cancellation, session
  Stop, and task Stop.
- agentctl event tagging for abandoned turns.
- Stale output emitted by an agent right after native restore. This was seen
  once on 2026-12-07 at 15:55:04 with execution `765d3de0-...` and needs its
  own investigation if it recurs.
- New UI controls, copy, runtime flags, schemas, or WebSocket events.

## Technical approach

### Work order 01: Lifecycle signal, ready suppression, and fences

Add `ErrCancelNotAcknowledged` and the sticky
`AgentExecution.cancelUnacknowledged`. Set the flag in every
`cancelAgentExecution` branch where agentctl reports the cancel as
unacknowledged and this execution still owns the prompt. Return the sentinel
joined with whatever the escalation returned. Ownership conflicts stay
unmarked. With the flag set, escalation does not publish `agent.ready` or
request MCP reconfiguration. Otherwise `handleAgentReady` would settle the turn
after a failed stop. Neither activity nor generation-0 completion can revive
the execution. Prompt, steer, readiness, and active generation refuse it for
its lifetime, and a repeat cancel returns the sentinel immediately. Update the
`CancelAgent` doc comment, which currently promises that the process is never
terminated.

### Work order 02: Orchestrator stop

Add the stop helper in a new orchestrator file. Call it from
`cancelAgentWhileUnlocked` and `cancelAgentWhileUnlockedForPrompt` after the
guard is reacquired. Claim exact teardown under the guard with
`preserveActiveTurn=true` and fail closed on an incomplete foreign claim. Stop
the process with the guard released, classify absence with
`agentruntime.IsNotFound`, and relock with a detached bounded context. Then
CAS-complete or token-delete the claim. A confirmed stop proceeds to existing
reconciliation whatever else the joined error carries. Workflow context reset
treats a not-acknowledged outcome as quiescent and keeps plain escalation
fail-closed.

### Work order 03: Ignore-cancel mock and E2E

Add `/e2e:ignore-cancel <marker>` to the mock agent. Cover the user flow on
desktop and phone: Stop settles, the session stays input-ready, no output from
the abandoned turn appears, and a follow-up message is answered by a replaced
execution. Re-run the affected `cancel-hold` specs and add the public
documentation sentence.

### Compatibility matrix

| Path | Before | After | Evidence |
| --- | --- | --- | --- |
| Acknowledged cancel | Process kept | Process kept | WO-01 acknowledged test; existing cancel specs |
| Acknowledged cancel, completion lost (10s timeout) | Local escalation | Unchanged | WO-01 timeout test |
| Unacknowledged cancel, Kandev prompt in flight | Local escalation; agent keeps running | Process stopped; session `WAITING_FOR_INPUT` | WO-01, WO-02, WO-03 |
| Unacknowledged cancel, dispatch-only prompt | Same as above | Same as above | WO-01 dispatch-only test |
| Unacknowledged cancel, dispatch-only, successor took ownership | `ErrPromptActivityNotOwned` | Unchanged; successor neither marked nor stopped | WO-01 ownership test |
| Unacknowledged cancel, no Kandev prompt (agent-started turn) | Returned nil; agent keeps running | Process stopped | WO-01 no-prompt test |
| Disconnected stream before cancel | Local escalation | Unchanged | WO-01 disconnected test |
| Send now, peer, clarification | Shared seam | Stop, then the existing resume path for the replacement prompt | WO-02 silent-seam test; WO-03 cancel-hold reruns |
| Workflow context reset | Fails on any escalation | Stop, then the no-live-execution reset path; plain escalation still fails | WO-02 reset test; existing reset tests |
| Coordinator `CancelTurn`, step-completion watchdog | `ForPrompt` seam; escalation counts as confirmed | Stop, then confirmed | WO-02 ForPrompt-seam test |
| Stop failure or concurrent teardown in progress | Not applicable | Cancellation fails; no `agent.ready`; session stays `RUNNING`; flag kept; retry stops; prompts refused | WO-01 ready and retry tests; WO-02 failure and concurrent-owner tests |
| Passthrough (Ctrl-C) | Unchanged | Unchanged | Existing passthrough cancel tests |

## Design review

The [maintainer audit](https://github.com/kdlbs/kandev/issues/5784#issuecomment-7527012016)
approved the policy. Its five findings are folded into the system design and
the work orders above: `agent.ready` suppression, workflow reset quiescence,
ownership-conflict and error-join handling, the complete revival and admission
fence with a sticky flag, and token-scoped claim rollback with a detached
relock and `IsNotFound` classification. Of the suggested E2E re-runs,
`quick-chat-cancel-palette.spec.ts` already sets the 12s join timeout and stays
an acknowledged-path guard. `queue-admission-reliability.spec.ts` joins the
stop-path re-run list.

## Dependency order

Run the work orders in order. WO-02 consumes WO-01's sentinel, and WO-03's
end-to-end assertions need both.

## Work orders

- [ ] [Task 01: Lifecycle signal, ready suppression, and fences](task-01-lifecycle-unacknowledged-cancel.md)
- [ ] [Task 02: Stop the agent after an unacknowledged cancel](task-02-orchestrator-stop.md)
- [ ] [Task 03: Ignore-cancel mock, E2E, and public docs](task-03-ignore-cancel-e2e.md)

## Risks

- Agents that settle cancellation in more than 3 seconds now restart on their
  next prompt. This is the selected trade-off. Watch the WARN log for
  frequency.
- The cancelling state lasts until the process stops. Forced stops took
  3 to 21 seconds in the retained logs. The UI request timeout is 15 seconds,
  but backend progress keeps the control state accurate.
- Existing E2E flows that cancel `/e2e:cancel-hold` without a longer join
  timeout now exercise the stop and resume path. WO-03 names and re-runs them.
- If `StopExecution` fails, prompts wait for the 30-second prompt-readiness
  recovery. This fallback already exists.

## Verification strategy

Each work order owns its regressions, which must fail before the fix. The
package needs desktop and phone E2E evidence for the user-visible outcome.
Do not run full suites. Run the named Go test selectors, scoped Go lint on
changed files, the named E2E specs, and the documentation validators.
