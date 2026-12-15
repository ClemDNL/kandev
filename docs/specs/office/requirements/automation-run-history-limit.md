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
- **Open run**: a run the concurrency cap counts as outstanding
  (`openRunPredicateSQL`): one with a live retry launch or an unsettled
  retry group, a triggered run, or a task-created run whose task exists, is
  not archived and whose current session is not cancelled. A succeeded,
  failed or skipped run is not open because its task still exists; live
  task work, retry or delivery obligations and ownership are protected
  separately below.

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
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.4:** When enabled, the limit
  shall be a whole number from 1 to 10,000. The editor shall show a field-level
  validation message and block save for invalid input. The API shall reject
  invalid values without changing saved settings; `0` explicitly turns the
  limit off.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.5:** While the switch is on,
  localized help text visible without hover shall state that recording new
  runs permanently deletes older eligible runs and their automation-created
  tasks, including visible Kanban tasks, transcripts, and workspace files.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-001.6:** Saving shall persist the
  switch and the number. Reopening the automation shall show the saved state.
  A change to either control shall mark **Repeat runs** as changed until it is
  saved or reverted, like the section's other fields.
  Saving other fields shall not overwrite a retention setting changed
  elsewhere. If the limit itself is edited from an out-of-date view, reject
  that save, show the current policy, and preserve the user's unsaved edits.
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
  excess runs without user action, subject to the safety rules below. Every
  recorded run counts toward the limit, whatever its trigger or status,
  including skipped runs.
  Removing an individual run after recording shall not cancel pruning already
  authorized by that firing. Explicit delete-all can cancel that pending work.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.2:** Saving or changing the
  limit shall not authorize pruning. A new run must be recorded under the
  new limit before it can authorize deletions. A pending pass under an older
  limit shall not authorize new deletions after the change.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.3:** The system shall not delete
  an excess run that is open, still needed by retry or delivery, or whose task
  has admitted or active work. A concurrent start or resume that wins admission
  shall not be cancelled by pruning; if deletion wins, no work shall start
  using that task. Protected or refused runs can leave history over the limit.
  A parked session after a completed turn is not active by itself, but a live
  turn, an unanswered clarification or approval, or an accepted answer not
  yet handled is active work even while the session is parked.
  Running or admitted task shells, including script and remote shells, also
  protect the task. Retention shall never stop a shell to make a task eligible.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.4:** When the system deletes an
  excess run, it shall also delete that run's task, including a visible Kanban
  task, with the task's sessions, transcript, and workspace files, through the
  same task deletion that a user's task delete performs.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.5:** A run task shall survive
  pruning when another run, a shared continuation, a pull request follow-up,
  or another automation still uses it. Only the excess run is removed if its
  removal preserves the task's effective access restrictions.
  Keep the row if removing it would revoke a surviving task's automation
  binding, change which run authorizes its credentials, or make an ambiguous
  binding authoritative.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.6:** Pruning shall not delete a
  task without proven automation-run ownership in the same workspace, change
  another automation's history, or broaden access to any surviving transcript
  or task. Workspace-level configuration permission alone does not grant
  authority to delete creator-protected runs.
  Keep the task when deletion would affect task-scoped canvases, ownership,
  hierarchy, or another task's blockers. Workspace-scoped canvases shall
  remain unchanged. Keep the run as well if removing it would change surviving
  task authority or remove the only lasting ownership record for later cleanup.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.7:** A cleanup refusal before
  deletion shall leave the task and run intact. Failures shall be logged with
  the automation, run, and task identifiers; later eligible runs shall still
  be considered. A refused run can be retried on a subsequent firing.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.8:** Pruning shall not delay,
  fail, or change the outcome of the firing that recorded the run. A pruning
  failure shall not stop later firings.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.9:** No new deletion shall
  commit with the limit off or for a run within the newest N at the point of
  deletion. Ordinary deletion continues to have its existing semantics.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.10:** Pruned runs shall disappear
  without navigation or reload from the workspace Automations page, automation
  history page, and the open Recent Runs table in the editor. With a healthy
  connection, start a refresh within two seconds of a matching notification,
  even during bursts. If an in-progress guarded mutation or read owns the run
  list, coalesce the invalidation and refresh after that operation settles.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.11:** When a run and its
  exclusively owned task are pruned, their deletion commits together. If the
  backend stops afterward, any unfinished resource cleanup shall resume on
  restart without waiting for another run. An interrupted, uncommitted delete
  shall not remove either record or activate irreversible resource cleanup.
  The surviving task shall accept usage records again after recovery. Completed
  deletion shall preserve usage history under the ordinary task-delete rules.
  Keep both records when an SSH workspace is dirty or cannot be verified
  before deletion. If cleanup is refused after commit, do not claim that
  files were removed; preserve retryable cleanup without discarding changes.
  For a present SSH directory, require the executor's recorded reclaim
  opt-in and verified original ownership. A replacement at the same path
  is never eligible for removal.
  Worktree, Local, SSH and workspace-free tasks are eligible. Tasks with
  data-bearing Docker, Kubernetes, Sprites or plugin resources are kept with
  their run and logged; no provider destroy operation is invoked.
  Kandev-managed writers attributed to the workspace (the task's own
  sessions, shells, processes and edits, and other tasks reaching it through
  a declared source, repository registration or Kandev Git maintenance) are
  excluded until removal. Writes by processes outside Kandev, or undeclared
  writes into this workspace from another task's process, after the final
  check are not covered and may be lost.
  A Worktree with a populated submodule, or from a partial clone, is kept
  with its run.
- **AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.12:** Automatic pruning shall
  not allow an already processed delivery to launch again or change how the
  automation matches retry groups or assigns new PR review-request generations.
  An explicit delete-all shall still reset history-backed trigger deduplication;
  deleting an individual retained run shall keep its existing effect. The
  independent plugin webhook duplicate window does not change.
  The empty All view shall offer an explicitly confirmed reset when
  history-backed receipts remain. This action shall clear only those
  receipts; it shall not delete new runs or any tasks, continuations, or
  plugin webhook receipts. No status-filtered view offers this reset.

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
- **Mixed-version upgrades and in-place downgrades.** The upgrade requires
  coordinated cutover; rolling back to an older backend requires a compatible
  backup, not simply turning the limit off.
- **Branches.** Automatic pruning deletes no branches and writes no refs;
  automation branches remain after their checkout is removed.
- **The worktree reclaim of older runs.** The existing per-automation workspace
  reclaim keeps the newest ten checkouts and never deletes runs. Its count,
  ranking and limit-off behavior are unchanged. With the limit on, every
  checkout it selects follows the retention removal rules, whatever the
  run's history rank: the full idle reservation, the no-discard verdict, no
  cleanup hook, no ref changes, and inventory kept on refusal and restart.
- **Writes from outside Kandev.** Editors, terminals, or other host or SSH
  processes that Kandev does not manage are not fenced, nor are undeclared
  writes into this workspace from another task's process. Write isolation
  and isolated workspace provisioning are out of scope (maintainer decision
  on issue #5804).
- **Container and remote-provider workspaces.** Docker, Kubernetes, Sprites
  and plugin environments are kept rather than destroyed by pruning.
