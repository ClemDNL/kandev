---
id: "03-editor-field-and-refresh"
title: "Editor field and pruned refresh"
status: pending
wave: 2
depends_on:
  - "01-run-history-limit-setting"
plan: "plan.md"
requirements:
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002
acceptance_criteria:
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.1
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.3
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.4
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.5
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.6
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.7
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.10
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.12
system_design:
  - ../../specs/office/system-design/automation-run-history-limit.md
  - ../../specs/office/system-design/automation-run-history-events.md
---

# Task 03: Editor field and pruned refresh

## Summary

Add **Limit run history** and **Runs to keep** to the editor's **Repeat runs**
card with validation and localized help text, map them to `run_history_limit`,
and refresh open run pages when `automation.runs.pruned` arrives.

## In scope

- Type, form fields, defaults, policy revision, payload mapping, conflict
  handling and `canSave` validity. Classify each Save against the saved
  baseline, including trigger drafts. Send a policy-only change as a
  dedicated request with `run_history_limit` and
  `expected_run_history_policy_revision` alone; on `retention_busy`, retry
  exactly that request with backoff for up to 30 s. A mixed save keeps its
  draft unsent and shows the error until the user resubmits. Hold a
  policy-only save at `retention_busy`, change the prompt from a peer, then
  release: assert the exact wire keys, policy success and the peer's prompt.
  A dirty trigger draft plus a policy change never auto-retries.
  Before promoting a discovered local repository (`createRepositoryAction`),
  a Save that edits an existing automation and changes its policy calls
  `automation.retention_preflight` (Task 01) for the proposed
  limit and revision and stops with no repository, trigger or automation
  mutation on `stale` or `busy`. Promotion is an existing, idempotent,
  user-chosen workspace action and is not rolled back. If a race rejects
  the update after a successful preflight, only that registration remains,
  and the retained draft references it by ID. Test a reservation committed
  before the preflight and a stale policy with a discovered repository and a
  dirty trigger draft: nothing changes, and the draft submits after the
  conflict is resolved. Test the documented race after the preflight too.
  Classify the policy change before any repository side effect. A create
  with a discovered repository and the limit on, and an unrelated
  discovered-repository edit from a stale policy baseline, call no policy
  preflight; a genuine stale mixed update still stops before promotion.
- `RunHistoryLimitField` and the section dirty keys.
- `automation.runs.pruned` WS handler emitting on the run-recorded channel, and
  the narrowed channel listener type. The same handler refetches Kanban
  membership once per workspace per coalescing window and reconciles an
  open task route through `reconcileTaskMembership` with generic handling.
  Only an exact `task.deleted` with reason `automation_retention` shows the
  localized retention notice.
- Subscribe the editor's Recent Runs table through `useAutomationRuns`.
  Persist one scoped invalidation during a guarded read/manual delete and
  clear it only when an authoritative read covering it is accepted. Test
  successful and failed delete, stale response order, and remount while
  deletion owns the store. On an idle terminal-only list, deliver one
  notice, fail or supersede its first read with the socket connected and no
  later event: the bounded retry converges on the next successful read.
  Apply the same pending-until-accepted contract to the automation history
  page (`use-automation-activity.ts`) and the workspace Automations page
  (`use-workspace-runs.ts`). Test both idle pages with exactly one prune
  notice and a failed first read: they converge without another event,
  navigation or reconnect; leaving the page stops the retry.
- Project the confirmed receipt-only reset in `RunsSection` from the
  authorized empty-All page envelope. Use the dedicated reset action with no
  delete-all fallback, and refresh after success or a raced-history conflict.
  Final successful per-row delete re-reads authoritative availability without
  a notification. Test filters, failed reads, and concurrent replacement.
  Keep the All control reachable after the final row is removed while another
  filter remains selected. Cover switching to All without remounting.
  Bind receipt-only reset to the confirmed opaque revision and logical ID;
  stale revisions require a fresh confirmation. An uncertain reply may only
  reuse the old scope and logical ID.
- Send confirmed unscoped history deletion via the versioned action with
  a logical operation ID retained through an uncertain WS outcome. A repeat
  reuses that ID; never retry as a fresh delete or fall back to the legacy
  action. Bind it to the current workspace, automation and caller.
  On `pending`, read the same operation until terminal with bounded backoff;
  retain unresolved state across reconnect/remount and reconcile history
  only at terminal. Test completion without firing or prune notifications.
  End a reset `partial` with a failing first history read and a successful
  retry, with no event, navigation or reconnect: no deleted run reappears,
  destructive controls and the receipt reset stay disabled until the read
  is accepted, and only surviving rows are actionable.
  Send the exact confirmed history revision and handle `not_admitted` as a
  terminal no-effect outcome requiring a fresh confirmation. Test a lost
  first frame and rejection of its late arrival after resolution.
- Both reset dialogs fetch the purpose-scoped `automation.runs.reset_preview`
  on open and freeze purpose, scope and revision; the delete-all dialog shows
  its run count, the receipt dialog shows no count. An accepted refresh that
  changes the confirmed scope disables confirm and asks to reopen; an
  unchanged poll does not. A refresh never updates the frozen revision, and
  no destructive request takes a revision from a list or timeline. Test a
  refresh while the dialog is open, including timeline mode. With fake
  timers, run several unchanged scheduled-retry polls while the dialog is
  open: confirm stays enabled; then a real cohort change disables it, and a
  server stale-revision rejection requires reopening.
- A status-filtered delete-all dialog freezes its status scope and the exact
  expanded run IDs (`expandRetryGroupRunIDs`) when it opens. A relevant
  accepted refresh disables confirm and asks to reopen; confirmation never
  deletes a run or retry attempt that appeared after opening. Test a new
  matching run and a new attempt in a shown retry group arriving between
  open and confirm. The frozen set depends on the view: in Attempts, it is
  the visible attempt IDs only; in the retry timeline, a status-filtered row
  stands for its whole retry group, and the dialog states the full count,
  including other-status attempts, before freezing those IDs. Test the same
  mixed-status group (a Failed attempt next to a Scheduled one) in both views
  through the real dialog, asserting the exact delete requests (per-run in
  Attempts, one group-scoped request with frozen IDs and generation per
  timeline group) and the surviving attempts. In Attempts, a Failed attempt of a group with a
  live Scheduled attempt is skipped and counted; the sibling's status,
  launch, outbox entry and later dispatch are unchanged. Test a timeline
  selection spanning more than 50 loaded runs next to the Attempts control,
  asserting the dialog count and the exact requested IDs. A timeline group
  only partly loaded is reported as skipped and gets no request. In one filter,
  combine a row without a retry group and a retry group: the groupless row
  gets a per-run request and the group one group request carrying the
  preview's IDs and generation. In Attempts, put a live sibling outside the
  loaded page: the preview's skip count includes it and the surviving work
  is unchanged. Filter Scheduled with a sole scheduled retry, and with two
  displayed attempts of one live group: the dialog counts them as skipped,
  points to the retry timeline and sends no request for them. Each per-run
  request carries the selected status and the selecting row's version; a
  timeline group request carries the selecting run ID, selected status,
  group generation and the preview's full `{run_id, status_revision}`
  vector for its attempts. Assert that wire vector through the real
  dialog, and that a sibling-only change with no client refresh is
  rejected with no cancellation. A stale-row rejection shows an error and
  refreshes, without retrying the delete. A transport failure or pending
  claim is not a refusal: the filtered list stays stale and destructive
  controls disabled while the editor reads each request's state by its
  logical operation ID, then refreshes with bounded retry. In a mixed batch,
  drop a committed group reply and fail the first refresh, with no
  notification: no deleted attempt reappears or becomes actionable, and no
  request is resent. A group that returns `partial`, followed by a failed
  first refresh, never restores the pre-operation snapshot; controls
  resume only after an authoritative read. A batch with one succeeded
  groupless delete and one group refused as stale before effects, followed
  by a failed first refresh and no notification, takes the same stale path:
  the deleted row neither reappears nor is resent. A single groupless
  request that ends `partial` (stopped, then refused) with a failed first
  refresh and no notification keeps the stale path and never restores the
  pre-stop row. A versioned reset that ends in a zero-row `partial`, with a
  failed first browser read, keeps controls disabled until a history read
  applies. A reset that ends `succeeded`, with a failed first post-result
  read and a later read containing a new terminal run, keeps controls and
  the receipt reset unavailable until that read applies, with no
  notification, reconnect or second reset. Through the actual per-row
  delete control, lose a committed reply, and separately stop then refuse,
  each with a failed first refresh: the control settles by operation ID and
  neither the deleted row nor an unchanged Running row becomes actionable.
- The prune handler keeps a workspace-scoped Kanban invalidation pending
  until an authoritative current board read for that workspace applies, with
  bounded retry while it is shown and scope/generation checks on completion
  (`use-workflow-snapshot.ts`). Test one notice, a lost `task.deleted`, one
  failed or superseded board read, and a successful retry without
  navigation, reconnect or another notice. In the task store
  (`lib/ws/handlers/tasks.ts`), an upsert for a task retired by
  `task.deleted` is ignored. Against the latest complete snapshot watermark
  for the exact board scope, an upsert or a delayed first `task.created`
  for an ID absent from that snapshot, at or below its watermark, creates
  no card, including for an ID never seen before. A later-sequence create,
  a moved-back task and an event for another workflow still apply, and a
  truncated snapshot sets no watermark. On a peer that missed
  `task.deleted`, start the board read, deliver a pre-delete `task.created`
  before it applies, then apply a complete snapshot that omits the task,
  through both the multi-workflow and single-workflow loaders: the card is
  evicted; an above-watermark create or move in the same window stays.
  Delay task-route enrichment that started while the task was live until
  after that complete snapshot, on a peer that missed `task.deleted`: the
  card is not reinserted; a later valid task admission still applies.
  Hold a canonical `fetchTask` started by a delayed first `task.created`
  before the prune, lose `task.deleted`, apply a newer complete snapshot
  omitting the ID, then release the read: the card is not admitted; a
  later valid task admission still applies.
  Deliver the production source-removal `task.deleted` with
  `transfer_operation_id`, then a later move back with the same ID: the
  card returns. A genuine prune followed by a stale upsert stays rejected.
- Copy in every supported locale. Correct `deleteAllRunsDescription` and
  `deleteAllRunsScopedDescription`: manual deletion removes run records and
  hidden run tasks, while visible Kanban tasks stay.

## Out of scope

- Backend behavior and the Playwright specs (Task 04).

## Acceptance

- Off by default; enabling shows the saved value or 50 and the warning.
  Untouched policy fields are omitted on update; explicit disable sends `0`
  with the baseline revision. Two unrelated saves from a stale editor must
  both omit policy fields; adopt the returned policy in unchanged controls
  and preserve deliberate in-flight edits. On a stale policy conflict, show
  current policy and keep the draft without arming a future implicit write.
  With the unrelated save response held, edit the old enabled count after
  submit while another editor disables it. Resolve the response to Off with
  a newer revision; the staged draft must not be sent with that revision
  on the next save, and requires a fresh deliberate edit against Off.
- Values outside 1 to 10,000 or non-integers show the inline message and keep
  save disabled; changes mark **Repeat runs** as changed.
- A prune hint refreshes every mounted matching history scope, including an
  automation editor for a workspace other than the active board one; it is
  coalesced within the fixed 300 ms window during a sustained burst. With
  workspace A active and B's editor open on terminal-only runs, a real B
  hint refreshes only B's matching history, with no switch, poll or reload,
  and an unrelated hint refreshes nothing. Verify with fake timers and the
  existing request-order boundaries.

## ASCII UI preview

From [plan.md](plan.md#ascii-ui-preview), desktop limit on (AC-001.1, .3, .5):

```text
| Max concurrent runs                                        [  1  ] |
|                                                                    |
| Limit run history                                          [ (o) ] |
| Runs to keep                                               [ 50  ] |
| New runs permanently delete older eligible runs and their tasks,    |
| including visible Kanban tasks, transcripts, and workspace files.  |
```

Phone (AC-001.7): same order, 44 px targets, wrapped help text. See the plan's
phone view.

Empty Recent Runs (AC-002.12), [full preview](plan.md#ascii-ui-preview):

```text
Recent Runs     All
No runs yet
[ Reset trigger deduplication ]
```

Confirmation uses the existing desktop dialog / phone drawer, and states
that previously processed deliveries may run again. The phone control uses
the current single-column settings flow and a 44 px hit target.
An empty status-filtered view keeps the **All** control and hides reset until
the user switches to it.

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/automations/automation-editor-groups.test.tsx components/automations/automation-payload.test.ts components/automations/automation-editor-save.test.ts components/automations/runs-section.test.tsx lib/ws/handlers/automation-runs.test.ts components/runs/use-automation-run-recorded.test.ts)
(cd apps/web && pnpm exec vitest run hooks/domains/settings/use-automation-runs.test.ts hooks/domains/settings/use-automation-runs-delete.test.ts components/runs/use-automation-activity.test.ts components/runs/use-workspace-runs.test.ts hooks/use-workflow-snapshot.test.ts lib/ws/handlers/tasks.test.ts lib/ws/handlers/task-transfer.test.ts hooks/domains/kanban/use-all-workflow-snapshots.test.ts hooks/domains/kanban/use-all-workflow-snapshots-inflight.test.ts lib/state/slices/task-overview-merge.test.ts lib/state/hydration/hydrator.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm run lint)
```

## Files likely touched

- `apps/web/lib/types/automation.ts`
- `apps/web/lib/automation-run-recorded.ts`
- `apps/web/lib/ws/handlers/automation-runs.ts`
- `apps/web/lib/ws/handlers/automation-runs.test.ts`
- `apps/web/components/runs/use-automation-run-recorded.ts` and its paired test
- `apps/web/components/automations/automation-payload.ts`
- `apps/web/components/automations/automation-payload.test.ts`
- `apps/web/components/automations/automation-editor.tsx`
- `apps/web/components/automations/automation-editor-save.ts` and its paired test
- `apps/web/components/automations/automation-editor-groups.tsx`
- `apps/web/components/automations/automation-editor-groups.test.tsx`
- `apps/web/hooks/domains/settings/use-automation-runs.ts` and paired tests,
  plus the automation-run store slice for pending invalidation
- `apps/web/components/runs/use-automation-activity.ts` and
  `use-workspace-runs.ts` with their paired tests (one notice, a failed or
  superseded read, bounded retry, accepted rows, cancellation on scope exit)
- `apps/web/src/locales/*/automations.json`

## Dependencies

Task 01 (API field). The notification name comes from the system design, so
this task does not wait for Task 02.

## Risks

- Test fixtures that build a full `AutomationFormState` or `Automation` need the
  new fields; update them rather than loosening types.
- `Number.parseInt` fallback in the concurrency field coerces invalid input to
  1; the limit field must keep the raw value so invalid input stays visible.

## Parallelism

`parallel-safe` with Task 02: frontend-only files.

## Inputs

- System design: Frontend, Refresh.
- Patterns: `MaxConcurrentRunsField`, `RepeatRunsSection`, the automation
  editor's `canSave` reason, `registerAutomationRunHandlers`.

## Results

Pending.
