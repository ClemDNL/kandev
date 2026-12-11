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
| `REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002` | Supported boundary; Removal footprint; Physical exclusivity; Mount confinement; Cleanliness verdict; Directory incarnation; Shared Git directory; Removal effects; Overlapping legacy removal; Legacy reclaim ordering; Upgraded inventory |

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

## Removal footprint

The removal target is each provider-owned recursive removal root, not only
the checkouts. In the parent-root layout (`env_preparer_worktree.go`), that
root is the task workspace directory above the repository checkouts, and
it can hold files written directly by the task. Exclusivity, placement,
identity and mount checks below apply to the whole footprint; the
cleanliness verdict applies to each checkout inside it. Phase 2 moves the
footprint root as one unit; phase 4 removes each checkout's admin directory.
Record the footprint's canonical paths on the reservation and the
committed cleanup job, so source attachment can be checked against them
after the task row is gone until removal settles. A root that cannot be
proved exclusive keeps the task and run.

## Physical exclusivity

Another Kandev task can reach the same files through a durable folder or
repository workspace source, without sharing the candidate's environment.
The existing borrower check counts environment references by worktree ID
only. Before commit, compare canonical paths and placement of every durable
source registered by any other task. A source that equals, contains or lies
inside the candidate footprint (task root or checkout) makes the target
nonexclusive: keep the task and run. Source attach and adoption
(`service_workspace_sources.go`) canonicalize the requested path and check
it under the candidate task's row fence, and after commit against the
footprint recorded on the cleanup job. A source overlapping a footprint
with a live retention reservation or committed cleanup job is rejected. A
source that wins first protects the footprint. Managed writes through such
a source are admitted against the source's task and also against every
overlapping footprint's task.

## Mount confinement

Pinned descent with `O_NOFOLLOW` does not stop at a mount point, and a mount
under a Git-ignored directory passes the Git verdict. The preflight and the
committed-removal recheck read the mount table (`/proc/self/mountinfo` on
Linux, `getmntinfo` on macOS) and refuse if any mount point lies at or
below the checkout or the moved directory, including same-device bind
mounts. An unreadable mount table fails closed. Recursive removal also
compares each opened directory's mount identity (Linux `statx` mount ID,
otherwise device) with the root's and stops at any difference. A mount
found after commit blocks the job before further traversal, keeping its
inventory. Ordinary cleanup keeps its existing behavior.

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
  HEAD and other ref in its Git directory must be reachable from a ref in an
  object store outside every removal target, for example the primary
  checkout's `.git/modules/<name>`. A submodule's own tracking ref stored
  inside a removal target (as with a linked worktree's `modules/` under its
  admin directory) is not a surviving copy. It must have no stash entry. Any
  nested Git directory that is not a registered submodule, or any submodule
  that cannot be verified, fails closed and keeps the task and run.
- **Gitlinks.** At every level, compare each initialized child's HEAD with
  the parent's index gitlink and the parent's index with its HEAD, and run
  the parent status with all submodule ignores overridden. A clean child at a
  different commit than its gitlink is an uncommitted change.
- **Per-worktree Git state.** Removing the admin directory drops
  per-worktree HEAD and refs such as `refs/worktree/*` and `refs/bisect/*`.
  Each must be reachable from a ref outside every removal target; the kept
  branch counts. Reflogs are not preserved, matching `git worktree remove`.
  The repository-shared `refs/stash` is not removed.
- **Unfinished Git operations.** Porcelain status can be empty while an
  operation is in progress, for example after Kandev's merge leaves
  conflicts that a user resolves to the current contents. Reject state in
  the pinned admin directory for merge (`MERGE_HEAD`), cherry-pick or
  revert (`CHERRY_PICK_HEAD`, `REVERT_HEAD`, `sequencer/`), rebase
  (`rebase-merge/`, `rebase-apply/`) and bisect (`BISECT_LOG`). Apply the
  same check to each populated submodule's Git directory.

## Directory incarnation

At reservation, persist the incarnation of the checkout and of its admin
directory with the cleanup job: device and inode, birth time where the
filesystem reports it, and a random generation token. Store the token as a
user extended attribute on each directory itself, not as a file inside it,
so it stays readable until that directory's own root unlink and Git status
does not see it. Device and inode alone can be reused after a removal and
are never sufficient. If either directory has neither a birth time nor
extended-attribute support, refuse before commit and keep the task and run.
Every physical effect, including the first audit after restart and every
step on a moved directory, compares a freshly pinned handle with that
evidence. Path, branch/HEAD, registration and the task-root marker are
insufficient. A mismatch or missing evidence keeps a blocked job and never
finalizes inventory. Abort removes the tokens on a best-effort basis; a
leftover token never authorizes another operation.

## Shared Git directory

Sibling worktrees share a common Git directory, so Kandev writers there are
not fenced by the task or path checks. Take a fence keyed by verified
placement and the canonical common Git directory for phases 1–2 and 4
below, but not across recursive removal. The same fence must also be taken by
repository refresh (`repository_fetch.go` `fetch --all --prune`), worktree
add and recovery, every Kandev `git worktree prune` caller, and ordinary
cleanup. Before the move, lock the registration with
`git worktree lock --reason kandev-retention:<operation-id>` so that a
sibling's prune cannot retire the pending admin directory across the
phase gap or a restart. Phase 4 then moves the admin directory out of the
registration area, which ends the registration atomically.

## Removal effects

Retention removes only what its audit pinned, in durable phases recorded
on the cleanup job with separate checkout and admin-directory identities:

1. **Audited.** The final verdict passed on the pinned handle.
2. **Moved.** Record intent, then rename the pinned checkout, relative to its
   pinned parent, to an operation-specific directory on the same volume
   (for example `.kandev-retention/<operation-id>` under the worktree
   base). Verify that the moved directory has the recorded incarnation. The
   original path is then vacant; a later replacement there is never touched.
3. **Contents removed.** Recursively remove the moved directory. Restart in
   this phase resumes on the moved directory by its incarnation, without a
   new cleanliness audit: partial removal is Kandev's own work.
4. **Registration removed.** Under the fence, verify the exact admin
   directory by recorded identity and generation, found by that identity
   rather than through a checkout handle, and rename it to an
   operation-specific directory under the common Git directory (for example
   `kandev-retention/<operation-id>`). Git no longer sees it as a
   registration, so no prune can act on it. Then recursively remove it;
   restart resumes on the moved directory by its generation. Never run
   repository-wide `git worktree prune`; unrelated stale or temporarily
   unavailable registrations stay.
5. **Refs untouched.** Retention writes no refs: no branch deletion and no
   `compactManagedBranch`. The branch stays in the common Git directory and
   keeps its commits, so no ref race with sibling checkouts, Local
   preparation or agent Git commands can strand a surviving checkout.
   Redundant automation branches therefore remain after pruning; public docs
   state this.

A failure before phase 2 keeps the original and the job. If the rename
cannot be verified, the job stays blocked. Absence of the moved directory
or admin directory under the verified placement proves that phase complete.

Configured repository, workspace and session cleanup scripts never run for
retention, and no script runs with the worktree as its working directory.
Ordinary manual task deletion keeps its existing hooks and Git effects.

## Overlapping legacy removal

When legacy ten-checkout removal targets an overlapping candidate (its
automation has an enabled history policy), it uses this disposition while
holding the shared reservation from task cleanup: the full cleanliness
verdict including dirt checks even with `removeBranch=false`, the removal
effects above, no configured cleanup hook, and inventory retained on
refusal. Its job records a checkout-only disposition: the footprint is the
checkout alone, the task root, run and task stay, and no ref is written,
on the first attempt and after restart. Count and ranking are unchanged;
non-overlapping legacy removal keeps its current behavior.

## Legacy reclaim ordering

The disposition must not depend on timing between a legacy removal and an
enable from a peer. Every legacy removal of an automation-run checkout first
records a durable reservation through the task-row admission barrier. It
takes the task row, then the automation row with `FOR UPDATE NOWAIT` as
pruning does; contention defers it to the existing reclaim queue. The
reservation records the disposition chosen from the policy read under that
lock: `legacy` when the limit is off, retention when on. A policy update
that enables the limit checks for unsettled `legacy` reservations of the
automation under the same automation row lock and returns retryable
`retention_busy` while any exists. An enable that commits first forces the
retention disposition. Each reservation settles when its removal completes
or aborts; restart reconciles it under cleanup custody. Count and ranking
are unchanged.

## Upgraded inventory

Worktrees materialized before the upgrade have no recorded placement. The
retention worker never treats the current backend's home as their source.

- **Standalone backend.** No other backend can own the checkout. Under the
  reservation, verify the persisted path, branch and task ownership, the
  original repository and common Git directory, and the reciprocal
  registration (the admin directory's `gitdir` names the checkout and the
  checkout's `.git` names the admin directory). The path must lie under that
  backend's configured worktree base. Then read checkout HEAD and the
  branch ref callback-free and require both to match the registration. The
  legacy inventory stores no live HEAD, so neither a session base nor a
  branch-compaction recovery SHA substitutes for this proof. Persist the
  matched HEAD with the directory and admin identities; from then on they
  govern as above.
- **Shared retention on PostgreSQL.** An unstamped resource is
  indeterminate. Keep its task and last cleanup-owning run, log the
  identifiers and reason, and document the limitation. Resources
  materialized after the upgrade carry placement and are eligible.

New materializations record placement at creation, as task cleanup
requires.
