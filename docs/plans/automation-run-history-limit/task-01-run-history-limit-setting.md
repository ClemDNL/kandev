---
id: "01-run-history-limit-setting"
title: "Run history limit setting"
status: done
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

Persist `run_history_limit` with `0` as off, validate it on automation
create/update, and expose it in automation JSON and YAML export. No run is
deleted by this task.

## In scope

- Column, migration, column lists, create insert, update statement, managed
  schedule column list.
- `Automation.RunHistoryLimit`, policy revision, request fields and validation.
  Update compares the expected revision under the policy write lock when the
  limit is supplied; omitted fields leave policy and actor untouched.
  Map typed conflict details and invalid numeric inputs in the actual
  `automation.update` WebSocket handler; test two observed revisions, including
  a stale explicit `0`, alongside an unrelated edit that must not commit.
  Decode the policy fields presence-aware, with the existing raw-payload
  presence pattern in `handlers.go` (as for `mcp_selection`), so omission
  and explicit `null` differ on create and update.
  A policy-only update changes only the limit, actor and revision and does
  not re-resolve untouched execution configuration, such as a managed
  destination; mixed saves keep their existing validation.
- Export DTO, `buildExportAutomation`, AC-22 field disposition, and AC-40
  key-order/omission amendment.
- `automation.retention_preflight`: an authorized, read-only read on the
  writer database (not `s.ro`) that takes a proposed limit and expected
  revision and returns `ok`, `stale` or `busy` through the same predicate
  function as the update, with no effect. Task 02 adds the legacy
  reservation branch to that shared predicate, so both return `busy` the
  same way. Test a stale revision against the real read.

## Out of scope

- Pruning, events, and any frontend component.

## Acceptance

- A new automation and every pre-existing row read back `run_history_limit = 0`;
  an update without the field keeps the saved value; values `1` and `10000`
  persist; `-1`, `10001` are rejected with no write. Reject explicit stale
  policy updates without writing any part of the request.
  Through the production dispatcher, test omission, explicit `null`,
  fractional and wrong-type values, a missing or invalid expected revision
  and a valid `0`. Rejected updates return `ErrorCodeValidation` and leave
  an unrelated field in the same request unchanged; a create with `null`
  creates no row.
- Export persisted off and enabled settings through both production paths:
  single YAML and per-automation ZIP entries omit it at `0` and place it
  directly after `max_concurrent_runs` when enabled.
- Generic `settings.update` rejects both policy fields without mutation, and
  a generic unrelated patch keeps the existing limit and revision.

## Verification

```bash
(cd apps/backend && go test ./internal/automation/ -run 'RunHistoryLimit|Export|AC22' -race -count=1)
(cd apps/backend && go test ./internal/mcp/handlers -run 'SettingsUpdate.*RunHistory' -count=1)
(cd apps/backend && go test -race ./internal/persistence/storeconformance -count=1)
(cd apps/backend && KANDEV_TEST_POSTGRES_DSN="${KANDEV_TEST_POSTGRES_DSN:?set a test DSN}" go test ./internal/automation/ -run 'RunHistoryLimit' -count=1)
```

## Files likely touched

- `apps/backend/internal/automation/store.go`
- `apps/backend/internal/automation/store_managed_schedules.go`
- `apps/backend/internal/automation/models.go`
- `apps/backend/internal/automation/service.go`
- `apps/backend/internal/automation/export.go`
- `apps/backend/internal/automation/handlers.go` and `handlers_test.go`
- `apps/backend/internal/automation/export_service.go` and export integration tests
- `apps/backend/internal/automation/export_ac22_test.go`
- `apps/backend/internal/automation/export_document_test.go`
- `apps/backend/internal/automation/run_history_limit_test.go` (new)
- `apps/backend/internal/mcp/handlers/settings_handlers_test.go`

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

Implemented the SQLite/PostgreSQL policy fields and migration, revision-checked
automation saves, writer preflight, and single YAML/ZIP export. Policy-only
saves leave the managed destination untouched. The production dispatcher tests
reject malformed and stale settings without applying unrelated fields.

- Verification commands for automation, PostgreSQL, and MCP handlers passed.
- The default 10-minute store-conformance timeout expired during the previous
  stable upgrade suite. The same SQLite/PostgreSQL race suite passed with
  `-timeout=25m` (756.877 s).
- The real generic settings dispatcher/backend/store test
  (`go test ./internal/backendapp -run 'SettingsUpdate.*RunHistory' -count=1`)
  and `go run ./cmd/sqlguard ./internal` passed.
- The documentation catalog and full specification lint passed. The settings
  design now distinguishes the read-only preflight and legacy checkout sweep
  from destructive history pruning; the export design records the excluded
  actor field.
