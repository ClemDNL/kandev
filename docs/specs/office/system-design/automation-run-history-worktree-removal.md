---
status: draft
system: office
requirements:
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002
---

# Automation Run History: Worktree Removal

## Purpose and boundaries

This companion to [automation run history limit](automation-run-history-limit.md)
and [task cleanup](automation-run-history-task-cleanup.md) defines the
retention disposition for host Worktree checkouts. It covers what the
no-discard verdict proves, which Git effects removal may perform, and which
existing checkouts are eligible after upgrade. Task cleanup owns writer
admission, reservation, the joint commit and the durable cleanup job.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002` | Supported boundary; Cleanliness verdict; Directory incarnation; Removal effects; Overlapping legacy removal; Upgraded inventory |

## Supported boundary

Host Worktree workspaces are supported under the maintainer decision on
issue #5804 (option 1). The guarantee covers Kandev-managed writers only.
The idle predicate and the task-row admission barrier in task cleanup
exclude live turns, pending interactions, shells, managed processes, direct
workspace mutations and new launches from the final check through removal.
Removal reuses the existing fail-closed audited worktree path without
discard consent: pinned directory identity, worktree registration and HEAD
verification, and refusal of dirty or unverifiable state. A refusal before
commit keeps the task and run; after commit it keeps the bytes and the
recoverable cleanup job.

Processes outside Kandev (an editor, terminal, or other host program) are
not fenced; an out-of-band write after the final destructive recheck can be
lost. Public docs and the plan state this boundary. Write isolation and
isolated workspace provisioning are out of scope.

## Cleanliness verdict

Every Git inspection in retention preflight and in the committed removal
audit uses the callback-safe primitives in `worktree/preservation.go`
(`--no-optional-locks`, `core.fsmonitor=false`, `core.untrackedCache=false`)
and fails closed on external clean/process filters via
`rejectPreservationFilters`. Plain `git status` from `InspectDirtyWorktrees`
or `verifyCheckoutClean` must not run for retention. Keep the cleanup
audit's identity, registration and dirt checks. The preflight, the
committed-removal recheck and overlapping legacy removal use the same
verdict. It is separate from the preservation status projection:

- **Index flags.** Status can report clean while an index flag hides a
  modified tracked file. Read entry flags with the same callback-free
  configuration. Any assume-unchanged entry fails closed. A skip-worktree
  entry is accepted only when sparse checkout is enabled, the path is outside
  the sparse patterns and the path is not materialized. A materialized
  skip-worktree file fails closed.
- **Submodules and nested repositories.** The preservation projection
  ignores submodules. Recursively verify each populated submodule with the
  same callback-safe status, flag and filter checks. Every local branch tip,
  HEAD and other ref in its Git directory must be reachable from one of its
  remote-tracking refs, and it must have no stash entry. Any nested Git
  directory that is not a registered submodule, or any submodule that
  cannot be verified, fails closed. Top-level status or branch redundancy
  never implies nested safety.
- **Per-worktree Git state.** Removing the admin directory drops
  per-worktree refs such as `refs/worktree/*` and `refs/bisect/*`. Each
  must be reachable from a remote-tracking ref or another surviving ref, or
  the verdict fails. Reflogs are not preserved, matching
  `git worktree remove`. The repository-shared `refs/stash` is not removed.

## Directory incarnation

At reservation, persist the workspace directory incarnation (device, inode
and birth time where available, plus the worktree admin-directory identity)
with the cleanup job. Every physical effect, including the first audit
after restart, compares a freshly pinned handle with that evidence. Path,
branch/HEAD, registration and the task-root marker are insufficient. A
mismatch or missing evidence keeps a blocked job and never finalizes
inventory.

## Removal effects

Retention removes only what its audit pinned:

- After the pinned directory is removed, delete only the exact admin
  directory whose recorded identity and `gitdir` target match the pinned
  checkout. Never run repository-wide `git worktree prune`; unrelated stale
  or temporarily unavailable registrations stay.
- Ref mutations, including branch deletion and `compactManagedBranch`, run
  with hooks disabled (as `submodule.go` already does) and as an
  expected-old-value `update-ref`.
- Ancestry proofs for branch redundancy use actual objects, with
  replacement objects disabled as in `workspace_adoption.go`. If redundancy
  cannot be proved, the branch is kept. Without a proved redundancy,
  retention performs no ref mutation and no compaction.

Configured repository, workspace and session cleanup scripts never run for
retention, and no script runs with the worktree as its working directory.
Ordinary manual task deletion keeps its existing hooks and Git effects.

## Overlapping legacy removal

When legacy ten-checkout removal targets an overlapping candidate (its
automation has an enabled history policy), it uses this disposition while
holding the shared reservation from task cleanup: the full cleanliness
verdict including dirt checks even with `removeBranch=false`, the removal
effects above, no configured cleanup hook, and inventory retained on
refusal. Count and ranking are unchanged; non-overlapping legacy removal
keeps its current behavior.

## Upgraded inventory

Worktrees materialized before the upgrade have no recorded placement. The
retention worker never treats the current backend's home as their source.

- **Standalone backend.** No other backend can own the checkout. Admit a
  legacy Worktree only when the recorded repository's own registration lists
  the recorded path with the recorded branch and HEAD, and the path lies
  under that backend's configured worktree base. Stamp placement and capture
  the incarnation at reservation; from then on it governs as above.
- **Shared retention on PostgreSQL.** An unstamped resource is
  indeterminate. Keep its task and last cleanup-owning run, log the
  identifiers and reason, and document the limitation. Resources
  materialized after the upgrade carry placement and are eligible.

New materializations record placement at creation, as task cleanup
requires.
