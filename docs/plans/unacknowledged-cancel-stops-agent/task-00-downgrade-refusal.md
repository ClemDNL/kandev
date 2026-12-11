---
id: "00-downgrade-refusal"
title: "Downgrade refusal marker"
status: done
wave: 0
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.11
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.13
system_design:
  - ../../specs/tasks/system-design/unacknowledged-cancellation-scope.md
  - ../../specs/tasks/system-design/unacknowledged-cancellation-fences.md
---

# Task 00: Downgrade refusal marker

## Summary

Shipped releases open any store, so a downgrade cannot be refused by schema
version. Add a durable marker that startup checks, and ship it in a release
before intent allocation is enabled.

## In scope

- A `kandev_meta` key holding a required enforcement level. Startup refuses,
  with an operator message, when the level exceeds what the binary supports.
  This binary supports level 0 and so refuses level 1.
- The level constant, reader and one shared refusal helper, called inside
  `provideSQLite` and `providePostgres` right after `ensureMetaTable`, and from
  `maintenance.Run` (after opening its raw or read-only connection, before
  `createVerifiedBackup` and `openMaintenanceRepository`; dry run also refuses) and `inventoryrepair`'s shared `runRepair` (`Apply` and `Rollback`), before staging sweeps,
  the mismatch snapshot, backup pruning, migrations and launcher work. Writer API with an injectable predicate; the
  real predicate (intents, obligations, protected streams that are live or not
  SQL-proven drained) come from WO-01 and WO-02; factory reset is WO-02.
- No intent allocation, agentctl change or UI in this work order.

- On PostgreSQL every backend acquires the shared `K_presence` advisory lock on a dedicated, pinned connection (distinct from the exclusive `K_marker` transaction lock) for the process lifetime, before the marker check (WO-00 must ship first so later binaries hold it).
- Define the `exact_cancel_store_epoch` key (`kandev_meta`) and its advance, and in the same transaction as the forfeit record advance it and write `exact_cancel_epoch_cause.<epoch>=accept_downgrade`. The PostgreSQL override requires an explicit `--no-running-backends` flag (tested).
- `kandev maintenance accept-downgrade`: driver-agnostic, outside `maintenance.Run` and exempt from the refusal; under the ownership lock (on PostgreSQL, exclusive on the database-scoped advisory lock that every running backend holds, failing fast) record forfeited intents and streams (generic summary from a WO-00 binary) and clear the marker.

## Out of scope

- Everything in WO-01 to WO-03.

## Regression tests

| Test | Fails before because |
| --- | --- |
| `TestStartupRefusesWithExactCancelMarker` | Startup opens a store whose marker is present |
| `TestAcceptDowngradeAdvancesEpochAndRequiresConfirmation` | The override advances the epoch and writes the accept_downgrade cause in the forfeit transaction and, on PostgreSQL, refuses without `--no-running-backends` |
| `TestAcceptDowngradeRefusesWhileBackendRuns` | Two-process PostgreSQL test: the override fails fast while a backend holds the shared lock |
| `TestAcceptDowngradeOverride` | The override clears the marker on SQLite and PostgreSQL, records what was forfeited, and refuses without the ownership lock |
| `TestExactCancelMarkerWriterFollowsPredicate` | No writer exists; with an injected predicate, set and clear follow it globally and one session's clearing never clears another's |

## Acceptance

1. A binary supporting the level starts normally with and without the marker.
2. A binary simulated at a lower supported level refuses a higher marker.
3. A downgraded binary running offline maintenance or worktree repair refuses a marked store. The refusal runs before any sweep, snapshot, prune, migration or launcher mutation (a refused boot leaves `backups/` byte-identical), and the writer follows an injected predicate globally.

## Verification

From `apps/backend`:

    go test -race ./internal/launcher ./internal/persistence ./internal/maintenance ./internal/task/inventoryrepair ./cmd/worktree-inventory-repair ./internal/backendapp ./internal/task/repository/sqlite -run 'TestStartupRefusesWithExactCancelMarker|TestExactCancelMarker|TestAcceptDowngrade' -count=1
    KANDEV_TEST_POSTGRES_DSN=<dsn> go test -race ./internal/launcher ./internal/persistence ./internal/maintenance -run 'TestStartupRefusesWithExactCancelMarker|TestAcceptDowngrade' -count=1
    go run ./cmd/sqlguard ./internal
    go test -race ./internal/persistence/storeconformance -count=1

From the repository root:

    bash scripts/lint-go-changed <changed .go files>

## Likely files

- `apps/backend/internal/persistence/provider.go`, `apps/backend/internal/maintenance/run.go`, `apps/backend/internal/task/inventoryrepair/apply.go`
- `apps/backend/internal/launcher/maintenance_database.go` (add the `accept-downgrade` target)
- `apps/backend/internal/task/repository/sqlite/`

## Results

The precursor supports enforcement level 0. `exact_cancel_required_level`
guards both database drivers, offline database maintenance, and inventory
repair apply/rollback. SQLite also checks before adopting a legacy database.
The marker writer evaluates a store-wide predicate in the caller's
transaction; this work order does not allocate protected state.

PostgreSQL boot holds a shared presence lock on a dedicated connection.
The offline override takes the exclusive transaction-scoped form on that
same key, distinct from the marker transaction lock. Losing its connection
aborts the forfeit transaction and releases the presence lock together.
The override records a generic summary and epoch cause atomically with
marker removal. No schema migration was needed.

- RED: marked SQLite and PostgreSQL stores opened, maintenance and repair
  did not refuse, and the override was not recognized. The writer regression
  also failed when its predicate did not set the marker.
- GREEN: the work-order race selectors passed against SQLite and isolated
  PostgreSQL 16, including cross-process lock exclusion with `MaxConns=1`
  and rollback on a conflicting epoch-cause record. SQLite store conformance
  passed with a three-minute test deadline.
- `go run -trimpath ./cmd/sqlguard ./internal`, scoped Go lint,
  `make fmt-backend`, the public-doc validators, and the documentation
  catalog validator passed. Root `make fmt` timed out during the unchanged
  web tree's formatting pass; this work order changes no web code.
- The release gate remains: publish this precursor before merging the
  coupled WO-01/WO-02 delivery that writes a level-1 marker.
