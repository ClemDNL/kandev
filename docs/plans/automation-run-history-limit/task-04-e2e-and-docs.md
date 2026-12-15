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
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.5
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.6
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.7
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.2
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.1
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.10
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.12
system_design:
  - ../../specs/office/system-design/automation-run-history-limit.md
---

# Task 04: E2E and public docs

## Summary

Prove the editor flow and live pruning in a browser on desktop and phone, and
document the setting in the public automation guide.

## In scope

- Desktop: enable, save, reload, invalid value blocks save. Open both history
  pages and the editor's Recent Runs table with only terminal rows. Hold
  pruning before its first destructive claim. Seed another terminal run and
  wait for the real `automation.run.created` refresh and response to settle
  everywhere with the older row still present. Hold the durable notice
  reader so it cannot emit. Release the worker and assert that each surface
  starts its matching read within two seconds of receiving the fast
  notification, and that the row then disappears without navigation or
  reload. Ensure there's no polling or unrelated refresh. In a separate case,
  drop the fast message, then release or tick the durable reader and assert
  convergence through it.
- Phone: save and reload the enabled limit, check control order, actual 44 px
  hit targets and wrapping without horizontal overflow. Both viewports assert
  the explicit visible Kanban-task warning when on and its absence when off.
- From two open editors, disable in one, then save an unrelated edit twice
  consecutively in the stale editor. Verify both requests omit both policy
  fields, the switch reconciles to Off after the first response, and all
  older rows survive a subsequent terminal firing.
- Prune a keyed webhook run and manually remove the final retained row from
  its status filter on both desktop and phone. Wait for the authoritative
  empty result; assert no reset while filtered, then switch to All in place.
  Cancel preserves dedup; confirm then replay the key and assert exactly one
  admission. Check the phone confirmation drawer and hit target.
- Reconnect while an accepted unscoped reset is pending. Finish its
  recovery without publishing a run event and assert the open editor
  refreshes at the terminal outcome without a second confirmation.
- Lose the initial reset frame, admit a new run before the client resolves
  the operation, and verify the editor cannot delete it without confirming
  the refreshed history.
- `docs/public/automation-and-mcp.md`: the setting, its consequence, and when
  deletion happens. Correct the existing manual-deletion paragraph: manual
  deletion removes run history and hidden run tasks, while visible Kanban
  tasks stay. Describe the delete-all preview, stale-confirmation
  rejection, pending status, and webhook `503` responses during a reset.
  State that pruning removes checkouts but keeps automation branches, works
  for Worktrees on Linux, macOS and Windows only after Task 02 records native
  results for each, and keeps Worktrees that have populated submodules.
- `docs/public/operations.md`: coordinated cutover, old-writer exclusion, and
  backup-based downgrade. In `docs/public/websocket-api.md`, document the
  revision precondition and policy conflict payload.
  Document receipt-only and versioned unscoped reset separately, including
  logical retry scope and unkeyed callers' uncertain-outcome rule.
  Cover current-version backup verification without an active worker and
  offline custody rebind after fencing the source backend.
  Document the separate NATS coordination bridge for shared retention and
  authenticated webhook backpressure during a manual reset. Explain that
  peer-private artifacts are retained rather than treated as removed.

## Out of scope

- New production behavior. Put the synchronization seam in test support and
  fix any defects in the owning work order, recording them there.

## Acceptance

- Both specs pass on their projects.
- The public guide describes the switch, range, the permanent deletion of
  visible automation-created Kanban tasks and artifacts, and the distinction
  between saving the setting and recording a new run.
- Upgrade directions cover both engines, identify the old credential/restart
  fence, and distinguish disabling the policy from restoring deleted data.
- Document singleton cleanup custody, separate opt-in for SSH reclaim,
  and that dirty or unverifiable SSH workspaces delay cleanup rather than
  granting discard consent.
- Document that pruning covers Worktree, Local, SSH and workspace-free tasks,
  keeps tasks on other executors, and protects Kandev-managed writers only;
  writes from outside Kandev after the final check can be lost. A process
  launched for another task that writes into this checkout without a
  declared source counts as such a write. A recovery-adopted checkout that
  is its own source clone is never removed by pruning, and keeps its task.
  A Worktree from a partial clone (for example a GitLab remote without a
  token, or SSH without HTTPS auth) keeps its files, task and run. Once
  pruning kept a branch in a repository, a Kandev fetch or pull there fails
  with a configuration error if the fetch settings could overwrite local
  branches.
- Document that, with shared retention on PostgreSQL, Worktrees created
  before the upgrade are kept rather than pruned; that pruned Kanban cards
  and open task views close; and that a folder another task attached inside
  a checkout keeps that checkout. Document the `retention_busy` retry.

## ASCII UI preview

The specs assert the plan's desktop and phone views of **Repeat runs**; see
[plan.md](plan.md#ascii-ui-preview).

## Verification

```bash
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/automations-run-history-limit.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/mobile-automations-run-history-limit.spec.ts)
git diff --check -- docs/public
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/web/e2e/tests/automations-run-history-limit.spec.ts` (new)
- `apps/web/e2e/tests/mobile-automations-run-history-limit.spec.ts` (new)
- `docs/public/automation-and-mcp.md`
- `docs/public/operations.md`
- `docs/public/websocket-api.md`

## Dependencies

Tasks 02 and 03.

## Risks

- `seedAutomationRun` records through `RecordRun`. Use the explicit test
  barrier in the existing E2E runtime and page observations, never fixed
  sleeps or substituted production events.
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
