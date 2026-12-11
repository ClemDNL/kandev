---
id: "00-downgrade-refusal"
title: "Downgrade refusal marker"
status: pending
wave: 0
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002.4
system_design:
  - ../../specs/tasks/system-design/unacknowledged-cancellation-scope.md
---

# Task 00: Downgrade refusal marker

## Summary

Shipped releases open any store, so a downgrade cannot be refused by schema
version. Add a durable marker that startup checks, and ship it in a release
before intent allocation is enabled.

## In scope

- A `kandev_meta` key naming the unresolved exact-cancel obligations. The
  startup path refuses to continue, with an operator message, when the key is
  present and the binary does not support it.
- Writer API for WO-01 and WO-02: set while an intent or pin-finalization
  obligation exists, clear on finalization, idempotent and transactional with
  the intent.
- No intent allocation, agentctl change or UI in this work order.

## Out of scope

- Everything in WO-01 to WO-03.

## Regression tests

| Test | Fails before because |
| --- | --- |
| `TestStartupRefusesWithExactCancelMarker` | Startup opens a store whose marker is present |
| `TestExactCancelMarkerClearsOnFinalization` | The marker blocks a supported downgrade after all obligations finish |

## Acceptance

1. A binary that supports the marker starts normally with and without it.
2. A real older-binary simulation refuses a store whose marker is present.
3. The marker is absent when no intent or obligation exists.

## Verification

From `apps/backend`:

    go test -race ./internal/backendapp ./internal/task/repository/sqlite -run 'TestStartupRefusesWithExactCancelMarker|TestExactCancelMarker' -count=1
    go run ./cmd/sqlguard ./internal
    go test -race ./internal/persistence/storeconformance -count=1

From the repository root:

    bash scripts/lint-go-changed <changed .go files>

## Likely files

- `apps/backend/internal/backendapp/storage.go`
- `apps/backend/internal/task/repository/sqlite/`

## Results

Not started.
