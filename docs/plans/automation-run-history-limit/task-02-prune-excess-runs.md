---
id: "02-prune-excess-runs"
title: "Prune excess runs"
status: pending
wave: 2
depends_on:
  - "01-run-history-limit-setting"
plan: "plan.md"
requirements:
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002
acceptance_criteria:
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.1
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.2
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.3
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.4
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.5
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.6
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.7
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.8
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.9
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.10
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.11
system_design:
  - ../../specs/office/system-design/automation-run-history-limit.md
---

# Task 02: Prune excess runs

## Summary

After each recorded run, a background worker deletes the automation's runs
beyond its newest N, with their hidden or visible automation tasks, skipping
open, retry-pending, and live runs. A pass that deleted runs publishes
`automation.runs.pruned`, which the gateway forwards to the workspace.

## In scope

- `Store.ListPrunableRuns` with ranking over all runs, the shared open-run
  predicate, terminal retry states, and the live-session check.
- `Service.PruneRunHistory`, per-run locking and re-checks, task deletion rule
  for `automation_run` and `automation_task` origins with the existing
  reference checks.
- Origin-string method on the task origin lookup port and its backendapp
  adapter.
- Observer composition in `NewService`, coalescing worker, start and join in
  `Components`.
- Event, WS action, and gateway subscription.

## Out of scope

- Frontend handling of the notification (Task 03).
- Changes to `DeleteRun`, `DeleteAllRuns`, or the worktree reclaim.

## Acceptance

- With limit 3 and 5 finished runs, a recorded run leaves the 3 newest; open,
  retry-pending, and live-session runs beyond the limit remain; another
  automation's runs are untouched; limit `0` and saving delete nothing.
- Hidden and visible run tasks are deleted through `TaskDeleter`; tasks still
  referenced (retained run, continuation, PR continuation, other automation) or
  of a non-automation origin are kept; a task delete error keeps that run, logs
  it, and the pass continues.
- The observer returns without database work; the worker coalesces requests,
  stops on `Components.Stop`, and a pass that deleted runs publishes one
  `automation.runs.pruned` with `workspace_id` and `automation_id` forwarded to
  the workspace only.

## Verification

```bash
(cd apps/backend && go test ./internal/automation/ -run 'PruneRunHistory|ListPrunableRuns|RunHistoryPruner|RunRecordedObserver' -race -count=1)
(cd apps/backend && KANDEV_TEST_POSTGRES_DSN="$KANDEV_TEST_POSTGRES_DSN" go test ./internal/automation/ -run 'ListPrunableRuns' -count=1)
(cd apps/backend && go test ./internal/gateway/websocket/ -run 'AutomationRunsPruned' -race -count=1)
(cd apps/backend && go test ./internal/backendapp/ -run 'AutomationTaskOrigin' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
```

## Files likely touched

- `apps/backend/internal/automation/run_history_limit.go` (new)
- `apps/backend/internal/automation/run_history_limit_test.go`
- `apps/backend/internal/automation/service.go`
- `apps/backend/internal/automation/provider.go`
- `apps/backend/internal/automation/run_recorded.go`
- `apps/backend/internal/backendapp/turn_adapters.go`
- `apps/backend/internal/events/types.go`
- `apps/backend/pkg/websocket/actions.go`
- `apps/backend/internal/gateway/websocket/automation_notifications.go`
- `apps/backend/internal/gateway/websocket/automation_notifications_test.go`
- `apps/backend/internal/gateway/websocket/system_notifications.go`

## Dependencies

Task 01.

## Risks

- The observer runs while callers hold `automationRunLock`; any synchronous
  database or lock work in it deadlocks or slows firings.
- `ROW_NUMBER()` with `openRunPredicateSQL` binds arguments in a fixed order;
  argument drift between engines must be caught by the PostgreSQL run.
- Deleting a visible task emits the normal task-deleted events; an open task
  view of that task closes.

## Parallelism

`parallel-safe` with Task 03: backend-only files.

## Inputs

- System design: Pruning, Failure and recovery, Events.
- Patterns: `Service.DeleteRun`, `runTaskHasReferences`,
  `Store.RunWorkspaceInUse`, `openRunPredicateSQL`, `subscribeAutomationRunCreated`,
  `Components.Start`/`Stop` worker shape.

## Results

Pending.
