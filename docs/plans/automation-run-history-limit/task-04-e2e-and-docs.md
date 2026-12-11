---
id: "04-e2e-and-docs"
title: "E2E and public docs"
status: pending
wave: 3
depends_on:
  - "02-prune-excess-runs"
  - "03-editor-field-and-refresh"
plan: "plan.md"
requirements:
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002
acceptance_criteria:
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.1
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.4
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.6
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.7
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.1
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.10
system_design:
  - ../../specs/office/system-design/automation-run-history-limit.md
---

# Task 04: E2E and public docs

## Summary

Prove the editor flow and live pruning in a browser on desktop and phone, and
document the setting in the public automation guide.

## In scope

- Desktop spec: enable, save, reload, invalid value blocks save; with limit 2,
  three seeded runs leave the two newest on the open history page without
  reload.
- Phone spec: controls in order, 44 px targets, no horizontal overflow.
- `docs/public/automation-and-mcp.md`: the setting, its consequence, and when
  deletion happens.

## Out of scope

- New backend or frontend behavior. Fix defects in the owning task's files and
  record them in that task's results.

## Acceptance

- Both specs pass on their projects.
- The public guide describes the switch, the 1 to 10,000 range, what is
  deleted, and that deletion happens when new runs are recorded.

## ASCII UI preview

The specs assert the plan's desktop and phone views of **Repeat runs**; see
[plan.md](plan.md#ascii-ui-preview).

## Verification

```bash
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/automations-run-history-limit.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/mobile-automations-run-history-limit.spec.ts)
git diff --check -- docs/public
```

## Files likely touched

- `apps/web/e2e/tests/automations-run-history-limit.spec.ts` (new)
- `apps/web/e2e/tests/mobile-automations-run-history-limit.spec.ts` (new)
- `docs/public/automation-and-mcp.md`

## Dependencies

Tasks 02 and 03.

## Risks

- `seedAutomationRun` records through `RecordRun`, so pruning runs in the
  background; assertions must wait on the page, not on a fixed sleep.
- The editor screenshot in the public guide may need a recapture if the guide
  references the card's contents.

## Parallelism

`sequential`

## Inputs

- Patterns: `automations-live-runs.spec.ts`, `automations-settings.spec.ts`,
  `mobile-automation-detail.spec.ts`, `apiClient.seedAutomation`,
  `apiClient.seedAutomationRun`.

## Results

Pending.
