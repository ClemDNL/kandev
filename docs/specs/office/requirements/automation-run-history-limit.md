---
status: draft
system: office
created: 2026-12-09
owners:
  - kandev
---

# Automation Run History Limit Requirements

## Overview

Every automation firing records a run, and every run that started an agent
keeps a task with its sessions, transcript, and workspace. Today those runs are
removed only by an explicit per-run delete or delete-all action, so a scheduled
automation grows its history, its tasks, and its disk use without bound.

This capability lets a user opt in, per automation, to keeping only the newest
runs. When the limit is on, older runs are deleted automatically together with
the tasks, transcripts, and workspace files they own.

Office owns this contract because automation runs, their tasks, and the
automation editor are Office primitives. It extends, and does not replace, the
manual deletion contracts in [automation runs](automation-runs.md) and
[status-scoped delete all](automation-runs-delete-all-by-status.md). The
time-based retention of Office routine runs in
[run history retention](run-history-retention.md) is a separate capability.

## Terminology

- **Run history limit** (or **limit**): the number of newest runs an automation
  keeps when the limit is on. Off means every run is kept.
- **Newest runs**: the automation's runs ordered by recorded time, newest first,
  with the run identifier as a stable tiebreak. This is the order of the
  automation's run history.
- **Excess run**: a run of the automation that is not among its newest runs up
  to the limit.
- **Pruning**: the automatic deletion of excess runs.
- **Run task**: the task an automation run created, either a hidden automation
  run task or a visible Kanban task created by an automation in normal task
  mode.
- **Open run**: a run the automation still counts as outstanding: admitted,
  queued, running, or bound to a task that is neither deleted, archived, nor
  cancelled. This is the same definition that the concurrency cap uses.

## Requirements

### REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001: Configure the run history limit

**Intent:** A user can choose, per automation, whether history is bounded and
how many runs are kept, with the consequence stated where the choice is made.

**User story:** As a workspace manager, I want to keep only an automation's
newest runs, so that a frequently firing automation does not fill the database
and disk with runs nobody will open again.

#### Acceptance criteria

- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.1:** The automation editor's
  **Repeat runs** section shall show a **Limit run history** switch after **Max
  concurrent runs**. While the switch is on, the section shall show a **Runs to
  keep** whole-number field. While it is off, the field shall be absent.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.2:** A new automation shall start
  with the limit off. After an upgrade, every existing automation shall have the
  limit off, so no run is deleted until a user turns it on.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.3:** Turning the switch on shall
  fill **Runs to keep** with 50 when the automation has no saved limit, and with
  the saved limit otherwise.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.4:** The system shall accept a
  limit only as a whole number from 1 to 10,000. When the user enters another
  value, the editor shall show a field-level validation message and shall not
  save. When an API client sends another value, the system shall reject the
  request with a validation error and shall leave the saved automation
  unchanged.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.5:** While the switch is on,
  help text visible without hover shall state that older runs are permanently
  deleted together with their tasks, transcripts, and workspace files, and that
  deletion happens when new runs are recorded.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.6:** Saving shall persist the
  switch and the number. Reopening the automation shall show the saved state.
  A change to either control shall mark **Repeat runs** as changed until it is
  saved or reverted, like the section's other fields.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.7:** On a phone, the switch and
  the field shall appear in the same section and order as on desktop. Each
  control shall provide a touch target of at least 44 pixels. The help text
  shall wrap without horizontal page scrolling, in every supported locale.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.8:** An automation YAML export
  shall include the key `run_history_limit` with the saved number directly
  after `max_concurrent_runs` when the limit is on, and shall omit the key when
  the limit is off.

### REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002: Prune excess runs

**Intent:** When the limit is on, the automation keeps its newest runs and
removes every older run with what that run owns, without risking work that is
still in progress.

#### Acceptance criteria

- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.1:** When a run is recorded for
  an automation whose limit is on, the system shall delete that automation's
  excess runs without user action, subject to
  AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.3. Every recorded run counts toward
  the limit, whatever its trigger or status, including skipped runs.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.2:** Saving a limit shall not
  delete a run. Runs that already exceed a newly saved or lowered limit shall be
  deleted when the automation next records a run.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.3:** The system shall not delete
  an excess run that is open, that awaits an automatic retry, or whose task has
  an agent session starting or running. Such a run shall remain and be
  reconsidered when the automation next records a run, so the history can
  briefly hold more runs than the limit.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.4:** When the system deletes an
  excess run, it shall also delete that run's task, including a visible Kanban
  task, with the task's sessions, transcript, and workspace files, through the
  same task deletion that a user's task delete performs.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.5:** The system shall keep a run
  task, and delete only the run, while a retained run of the same automation,
  the automation's shared continuation task, a pull request follow-up, or
  another automation still references that task.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.6:** Pruning shall never delete
  a task that was not created by an automation run, and shall never delete or
  change another automation's runs.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.7:** When deleting a run's task
  fails, the system shall keep that run and its task, log the failure with the
  automation, run, and task identifiers, continue with the remaining excess
  runs, and retry the run when the automation next records a run.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.8:** Pruning shall not delay,
  fail, or change the outcome of the firing that recorded the run. A pruning
  failure shall not stop later firings.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.9:** While the limit is off, the
  system shall not delete a run automatically. Manual per-run delete and delete
  all keep their existing behavior whether the limit is on or off.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.10:** While the Automations page
  or the automation's history page is open in a client with access to the
  automation's workspace, runs deleted by pruning shall disappear without
  navigation or reload. The page shall request current runs within two seconds
  of the pruning pass that deleted them.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.11:** When the backend stops
  during pruning, every run already deleted shall have been deleted completely
  with its task, and every other run shall remain intact for the next pass.

## Out of scope

- **Time-based retention.** The limit counts runs; it has no age window.
- **Pruning on save or on a schedule.** The user chose deletion only when new
  runs are recorded. An automation that never fires again keeps its excess runs.
- **A confirmation dialog or a preview count.** The help text states the
  consequence; saving opens no dialog.
- **Workspace-wide or instance-wide defaults.** The limit is per automation.
- **YAML import.** Automations have no YAML import path; only export changes.
- **Archival before deletion.** Deleted runs, tasks, transcripts, and workspace
  files are not recoverable.
- **Branches.** Deleting a task follows the existing task delete contract for
  workspace cleanup; this capability does not add branch deletion.
- **The worktree reclaim of older runs.** The existing per-automation workspace
  reclaim, which keeps the newest ten checkouts and never deletes runs, is
  unchanged and runs whether the limit is on or off.
