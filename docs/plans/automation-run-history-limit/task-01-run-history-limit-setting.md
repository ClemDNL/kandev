---
id: "01-run-history-limit-setting"
title: "Run history limit setting"
status: pending
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001
acceptance_criteria:
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.2
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.4
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.6
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.8
system_design:
  - ../../specs/office/system-design/automation-run-history-limit.md
---

# Task 01: Run history limit setting

## Summary

Persist `run_history_limit` on automations with `0` as off, validate it on create
and update, expose it in automation JSON, the settings catalog, and the YAML
export. No run is deleted by this task.

## In scope

- Column, migration, column lists, create insert, update statement, managed
  schedule column list.
- `Automation.RunHistoryLimit`, request fields, `MaxRunHistoryLimit`, service
  validation for create and update.
- Export DTO key and AC-22 disposition entry.
- Settings catalog entry and regenerated web snapshot.

## Out of scope

- Pruning, events, and any frontend component.

## Acceptance

- A new automation and every pre-existing row read back `run_history_limit = 0`;
  an update without the field keeps the saved value; values `1` and `10000`
  persist; `-1`, `10001` are rejected with no write.
- Export emits `run_history_limit` right after `max_concurrent_runs` when set and
  omits it at `0`; the AC-22 test lists the field.
- `go run ./cmd/settings-catalog --check` passes after regeneration.

## Verification

```bash
(cd apps/backend && go test ./internal/automation/ -run 'RunHistoryLimit|Export' -race -count=1)
(cd apps/backend && go test ./internal/settingscatalog/... -count=1)
(cd apps/backend && go run ./cmd/settings-catalog --check)
(cd apps/backend && go test -race ./internal/persistence/storeconformance -count=1)
(cd apps/backend && KANDEV_TEST_POSTGRES_DSN="$KANDEV_TEST_POSTGRES_DSN" go test ./internal/automation/ -run 'RunHistoryLimit' -count=1)
```

## Files likely touched

- `apps/backend/internal/automation/store.go`
- `apps/backend/internal/automation/store_managed_schedules.go`
- `apps/backend/internal/automation/models.go`
- `apps/backend/internal/automation/service.go`
- `apps/backend/internal/automation/export.go`
- `apps/backend/internal/automation/export_ac22_test.go`
- `apps/backend/internal/automation/export_document_test.go`
- `apps/backend/internal/automation/run_history_limit_test.go` (new)
- `apps/backend/internal/settingscatalog/defaults.go`
- `apps/web/lib/settings-discovery/contract.generated.json`

## Dependencies

None.

## Risks

- A column list missed in one read path (`automationColumns`, managed
  schedules) silently returns `0`; the persistence test must read through
  `GetAutomation` and the workspace list.
- PostgreSQL upgrade fixtures in storeconformance may assert the schema.

## Parallelism

`sequential`

## Inputs

- System design: Data and contracts.
- Pattern: `max_concurrent_runs` and the `ALTER TABLE automations ADD COLUMN`
  list in `store.go`.

## Results

Pending.
