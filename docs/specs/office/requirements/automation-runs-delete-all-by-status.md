---
status: draft
system: office
created: 2026-08-12
owners:
  - clem
---
# Automation runs — status-scoped delete all Requirements

## Overview

The Recent Runs table on an automation's settings page
(`/settings/workspaces/<id>/automations/<id>`) can filter by status (Skipped,
Archived, Cancelled, ...), but the "delete all runs" action always clears
every run for the automation regardless of the active filter. A user who
filters to one status to tidy just those runs cannot delete them as a group:
they must click the per-row delete button once per run. The delete-all
control also sits in the section header above the table, away from the
per-row delete buttons, so its scope is easy to misread.

## Requirements

### REQ-OFFICE-AUTOMATION-RUNS-DELETE-ALL-BY-STATUS-001: Automation runs — status-scoped delete all

**Intent:** The Recent Runs table on an automation's settings page
(`/settings/workspaces/<id>/automations/<id>`) can filter by status (Skipped, Archived, Cancelled,
...), but the "delete all runs" action always clears every run for the automation regardless of the
active filter. A user who filters to one status to tidy just those runs cannot delete them as a
group: they must click the per-row delete button once per run. The delete-all control also sits in
the section header above the table, away from the per-row delete buttons, so its scope is easy to
misread.

#### Acceptance criteria

- **AC-OFFICE-AUTOMATION-RUNS-DELETE-ALL-BY-STATUS-001.1:** The delete-all control moves into the **rightmost cell of the Recent Runs table header** — the same column as the per-row delete buttons.
- **AC-OFFICE-AUTOMATION-RUNS-DELETE-ALL-BY-STATUS-001.2:** Delete-all acts only on the **currently active status view**:
- **AC-OFFICE-AUTOMATION-RUNS-DELETE-ALL-BY-STATUS-001.3:** Filter "All" deletes the confirmed history cohort through the versioned unscoped reset. Retrying the confirmed operation shall not delete newly recorded runs.
  If the cohort changed before first admission, reject the stale confirmation.
- **AC-OFFICE-AUTOMATION-RUNS-DELETE-ALL-BY-STATUS-001.4:** Any status filter → exactly the runs shown in that view are deleted; runs of every other status are untouched. Exception: in the retry timeline, a shown row stands for its whole retry group, so deleting it deletes every attempt in that group, including attempts of another status. The confirmation then states the full number of runs it deletes. The dialog freezes exactly those IDs at open. In the Attempts view, deletion never cancels or changes an attempt outside the frozen IDs: an attempt whose retry group still has live work is skipped, the confirmation states how many it skips, and the retry timeline deletes the whole group instead.
- **AC-OFFICE-AUTOMATION-RUNS-DELETE-ALL-BY-STATUS-001.5:** The confirmation dialog names the scope: the existing copy when the filter is "All", and a status-named variant (e.g. "Delete all Skipped runs?") when a status filter is active, including the count of other-status retry attempts it also deletes.
- **AC-OFFICE-AUTOMATION-RUNS-DELETE-ALL-BY-STATUS-001.6:** Deleting runs deletes their hidden automation-run tasks, identical to the per-run delete and the existing delete-all today. Visible automation-created Kanban tasks and their workspaces survive every manual delete, including the versioned unscoped reset, whether the run history limit is on or off. Only automatic pruning deletes visible tasks.
- **AC-OFFICE-AUTOMATION-RUNS-DELETE-ALL-BY-STATUS-001.7:** The delete-all control is hidden when the active view shows no runs.
  A separate receipt-only reset may appear in an empty **All** view under the
  [automation run history limit](automation-run-history-limit.md) contract;
  it never deletes runs or tasks.
- **AC-OFFICE-AUTOMATION-RUNS-DELETE-ALL-BY-STATUS-001.8:** A failed delete-all keeps the existing failure behavior: an error toast, then the store reverts to the server's run list (or to the pre-delete snapshot when the recovery refresh also fails). A versioned reset or any filtered request that ends `partial` (an effect such as a stop committed before a refusal, even with no run removed), a filtered delete where one request changed state and another was refused, or a filtered delete with any request whose outcome is unknown or pending, may already have deleted runs: after the error toast the list stays marked stale instead of reverting to the snapshot, the outcome is settled without resending the delete, an authoritative read is retried with bounded backoff, and destructive controls stay disabled until one is accepted.

## Migrated source detail

## Why

The Recent Runs table on an automation's settings page
(`/settings/workspaces/<id>/automations/<id>`) can filter by status (Skipped,
Archived, Cancelled, ...), but the "delete all runs" action always clears
every run for the automation regardless of the active filter. A user who
filters to one status to tidy just those runs cannot delete them as a group:
they must click the per-row delete button once per run. The delete-all
control also sits in the section header above the table, away from the
per-row delete buttons, so its scope is easy to misread.

## What

- The delete-all control moves into the **rightmost cell of the Recent Runs
  table header** — the same column as the per-row delete buttons.
- Delete-all acts only on the **currently active status view**:
  - Filter "All" → the confirmed run history is cleared through
    `automation.runs.reset_history`. The editor tracks pending status with
    the same logical operation until terminal.
  - Any status filter → exactly the runs shown in that view are deleted;
    runs of every other status are untouched, except that a retry-timeline
    row stands for its whole retry group, so its other-status attempts are
    deleted with it.
- The confirmation dialog names the scope: the existing copy when the filter
  is "All", and a status-named variant (e.g. "Delete all Skipped runs?") when
  a status filter is active, with the full count including any other-status
  retry attempts. It freezes exactly those run IDs when it opens.
- Deleting runs also deletes their eligible hidden automation-run tasks,
  identical to the per-run delete and the existing delete-all today. Visible
  Kanban tasks and their workspaces survive; only automatic pruning deletes
  them.
- The delete-all control is hidden when the active view shows no runs.
- A failed delete-all keeps the existing failure behavior: an error toast,
  then the store reverts to the server's run list (or to the pre-delete
  snapshot when the recovery refresh also fails). A `partial` result never
  restores the pre-delete snapshot; see AC .8.

## Scenarios

- **GIVEN** the Recent Runs table expanded with runs of mixed statuses and
  the "All" filter active, **WHEN** the user clicks the delete-all button in
  the table header and confirms, **THEN** every run is removed and the table
  shows the no-runs empty state.
- **GIVEN** the "Skipped" filter active with 2 skipped and 1 succeeded run,
  **WHEN** the user clicks delete-all in the table header and confirms,
  **THEN** the 2 skipped runs are removed, the succeeded run remains, and
  switching the filter back to "All" still shows the succeeded run.
- **GIVEN** the "Archived" filter active, **WHEN** the user deletes all,
  **THEN** only runs whose displayed status is Archived are removed.
- **GIVEN** the retry timeline with the "Scheduled" filter active and a
  retry group whose earlier attempt Failed, **WHEN** the user opens
  delete-all, **THEN** the dialog counts both attempts, and confirming
  deletes exactly those two runs and no run recorded after the dialog opened.
- **GIVEN** a filter whose view is empty ("No runs match this filter"),
  **WHEN** the user looks at the table header, **THEN** no delete-all control
  is shown.
- **GIVEN** the table is expanded, **WHEN** the user looks at the table
  header, **THEN** the delete-all control sits in the rightmost header cell,
  horizontally aligned with the per-row delete buttons.
- **GIVEN** the delete-all request fails, **WHEN** the user confirms the
  dialog, **THEN** an error toast appears and the table reverts to the
  server's run list.

## Out of scope

- The legacy `automation.runs.delete_all` remains available to old callers
  as a one-shot action. Filtered deletion covers loaded runs only. In the
  Attempts view that is the visible attempts of its single recent-runs
  request (the newest 50 runs). In the retry timeline it is every attempt
  of each shown group, within the loader's page bounds (up to 100 pages of
  runs and of retry groups), so it can exceed 50 runs. Runs beyond these
  windows are not deleted. The dialog's counts, including skipped attempts,
  come from a server preview of the exact displayed IDs; rows without a
  retry group are deleted one by one, and each retry-timeline group as one
  confirmed group. A timeline group with attempts outside the loaded
  window is skipped and counted, never deleted.
- No visible change to the per-run delete button (its new client call uses
  the same operation-ID settlement as a filtered item), the status filter
  chips, or the
  workspace-wide runs feed (detail rail/drawer).
