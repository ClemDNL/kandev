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
| `REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002` | Supported boundary; Removal footprint; Independent checkouts; Physical exclusivity; Storage maintenance; Mount confinement; Cleanliness verdict; Directory incarnation; Shared Git directory; Removal effects; Windows hosts; Overlapping legacy removal; Legacy reclaim ordering; Upgraded inventory |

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

A Kandev-managed writer, for this guarantee, is an operation with a
declared link to the candidate footprint: the candidate task's own
sessions, turns, shells, processes and file and Git operations, other tasks
sharing its environment or reaching it through a declared source or
repository registration, and the named Git maintenance paths below. An
unlinked host process reaching across the filesystem into the footprint,
whether an external editor or another task's process, makes an out-of-band
write outside the guarantee. The maintainer confirmed this boundary on
issue #5804; it matches existing task deletion. Retention writes no refs, so
the shared Git directory risk is limited to the footprint's own locked
registration. Public docs state this.

## Removal footprint

The removal target is each provider-owned recursive removal root, not only
the checkouts. In the parent-root layout (`env_preparer_worktree.go`), that
root is the task workspace directory above the repository checkouts, and
it can hold files written directly by the task. Exclusivity, placement,
identity and mount checks below apply to the whole footprint; the
cleanliness verdict applies to each checkout inside it. Phase 2 moves the
footprint root as one unit; phase 4 removes each checkout's admin directory.
Enumerate every recursive removal root on its own: the original parent
root, each checkout needed for the Git checks, and each admin directory.
Identity, mount confinement and incarnation apply to every root that is
renamed or removed, including the parent. Scan the whole footprint, without
following links and without running Git, for independent repositories: any
`.git` file or directory outside the known checkouts, and any directory that
looks like a bare or separate Git directory (a `HEAD` file next to
`objects/` and `refs/`), fail closed unless the job already attested that
exact Git directory. An unreadable candidate also fails closed, while
ordinary task-owned root files stay allowed.
Record the footprint's canonical paths, and both names of every pending
rename, on the reservation and the committed cleanup job. Later path
admissions are checked against them after the task row is gone until
removal settles. A root that cannot be proved exclusive keeps the task and
run.

The footprint has two kinds of root. Task-data roots (the parent root and
each checkout) must be physically exclusive. The per-worktree admin entry
(`<common-git-dir>/worktrees/<id>`, `manager_state.go`) always lies inside
its source repository. The verified enclosing source repository, and any
registration or source that contains the entry only by containing that
repository's common Git directory, is expected topology, not a borrower.
The common Git fence, the worktree lock, the reciprocal registration and
the entry's incarnation protect it instead. A registration or source whose
path equals or lies inside the admin entry, or equals, contains or lies
inside a task-data root, still makes the footprint nonexclusive.

The exemption covers passive topology only, not write scope. A declared
writer whose root contains the admin entry (a folder source, a Local
task whose workspace is the enclosing repository, or a shared environment)
is admitted against an admin-entry fence. Retention takes that fence with
the reservation, before the preflight verdict, and records it on the
reservation and then on the committed job, so it survives restart until
both checkout and admin removal settle. A live or admitted writer keeps
the candidate before commit; after commit the job waits with its bytes
intact. New writers with such a root are refused while the fence is held,
and a long-lived shell or process holds its admission for its lifetime.
The final verdict also records a digest of every regular file and symbolic
link in the admin entry, recursively and without following links, with the
exact `gitdir` backlink and `commondir` resolved to their ownership (as
`manager_state.go` checks them). That includes HEAD, the index,
worktree-local refs, `info/`, `config.worktree`, standalone recovery refs
such as `ORIG_HEAD` and `AUTO_MERGE`, Kandev's own
`kandev-nested-workspace.include` and `.exclude` (`workspace_exclusion.go`)
and unfinished-operation state. The only exclusion is this operation's own
`locked` file. A job that blocks before the admin `moved`
checkpoint (phase 4) releases the fence; resuming retakes it and requires
the digest to match, otherwise the admin entry is kept. From that
checkpoint on, the digest no longer applies, because removal itself
changes those files. The fence stays held, across restart and blocked
attempts, until the moved admin directory is gone.

## Independent checkouts

Recovery adoption (`task_environment_adoption.go`) can publish the
candidate as its own source clone, with `<candidate>/.git` as its common
Git directory. Deleting that root would delete its only object store and
branch. Such a checkout keeps the existing unconditional no-discard
refusal of `auditAdoptedWorktreeCleanup` (`manager_cleanup_audit.go`):
automatic pruning keeps its task and run before commit, and overlapping
legacy removal keeps the checkout and its inventory. The attested Git
directory exception in the footprint scan never covers a checkout's own
common Git directory. Public docs state this exception.

## Physical exclusivity

Another Kandev task can reach the same files through a durable folder or
repository workspace source, without sharing the candidate's environment.
The existing borrower check counts environment references by worktree ID
only. Before commit, compare every durable source registered by any other
task by physical ancestry, not by lexical paths. Resolve each path to its
filesystem and its path inside that filesystem (Linux mountinfo root field,
macOS `getmntinfo`, Windows final path after reparse resolution). A bind
mount or other alias elsewhere can expose the footprint's bytes under an
unrelated path. A source whose filesystem-relative path equals, contains or
lies inside a task-data root, or equals or lies inside the admin entry,
makes the target nonexclusive: keep the task and run. If the placement
cannot prove two paths disjoint, fail closed. Source attach
(`service_workspace_sources.go`) canonicalizes the requested path and
checks it under the candidate task's row fence, and after commit against
the footprint recorded on the cleanup job. A source overlapping a footprint
with a live retention reservation or committed cleanup job is rejected. A
source that wins first protects the footprint. Managed writes through such
a source are admitted against the source's task and also against every
overlapping footprint's task. Reported and detected adoption
(`service_worktree_adoption.go`) writes Git metadata before it publishes
sources: `ensureNestedWorkspaceExclusion` (`workspace_exclusion.go`)
changes per-worktree include and exclude files and shared Git config. It is
admitted before that first change, for the adopting task, the outer
checkout and its admin entry, and holds the admission through source
publication and any compensation. Its config writes also take the common
Git fence. A losing adoption changes no include, exclude, config or
inventory.

Host Git inspection by path counts too. The repository status route
(`repository_handlers.go`, `repository_discovery.go`) runs plain
`git status` on a selected path, which may be an unregistered linked
checkout, and fresh-branch preparation (`fresh_branch.go`) calls it before
its Git effects. Both take the reciprocal physical-footprint and
admin-entry admission for the resolved path before the first `git status`
and hold it until the command and its descendants settle. Fresh-branch
preparation holds it from its first status probe through fetch and
checkout, under the common Git fence. A losing request returns retryable
busy and starts no Git command.

Workspace repository registrations count as well, attached or not, under
the same rule. Every write that publishes or changes a local repository
path takes the same reciprocal physical-path admission as source
attachment, in the transaction that writes the row: create, exact Host
create, find-or-create backfill and local-path update
(`service_resources.go`), including direct store and exact or CAS variants.
The admission is serialized with the prune's overlap scan and checks live
reservations and committed cleanup footprints. A registration that wins
protects the footprint; one that loses writes no row and no partial update.
Host-path operations that create or adopt a directory take the same
admission. Local repository initialization
(`local_repository_initialization.go`) checks reservations and committed
cleanup footprints before it creates or mutates its staging parent, and
holds the admission through publication and registration. An initialization
that wins protects the footprint; one that loses fails before writing.

## Storage maintenance

Storage inventory, dependency cleanup and orphan quarantine must see
retention work even after the task row is gone. Prepared, committed and
blocked retention jobs project an explicit `retention_reserved`
classification on every recorded root name that never conveys discard
authority, unlike the ordinary cleanup projection in
`task/retention/protection.go`. Dependency removal and orphan quarantine
take the same reciprocal physical-path admission with a fresh check at the
effect boundary, with or without a task row. Only the exact retention
cleanup attempt bypasses it as owner. A storage operation already past its
inventory read and losing that admission makes no move, deletion or
inventory change.

## Mount confinement

Pinned descent with `O_NOFOLLOW` does not stop at a mount point, and a mount
under a Git-ignored directory passes the Git verdict. The preflight and the
committed-removal recheck read the mount table (`/proc/self/mountinfo` on
Linux, `getmntinfo` on macOS) and refuse if any mount point lies at or
below any original destructive root (parent root, checkout or admin
directory) or the moved directory, including same-device bind mounts, or if
any mount exposes a subtree of the footprint elsewhere. An unreadable mount
table fails closed. Recursive removal also compares each opened
directory's mount identity (Linux `statx` mount ID, otherwise device) with
the root's and stops at any difference. A mount found after commit blocks
the job before further traversal, keeping its inventory. Ordinary cleanup
keeps its existing behavior.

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
- **Tracked content.** Status can accept cached stat data as proof that a
  file is unchanged, and `core.trustctime` or `core.checkStat` can narrow
  what it compares. For every materialized tracked path, hash the working
  file with Git's built-in conversion for that path (`git hash-object
  --stdin-paths`; external filters are already refused) and compare it with
  the staged blob from `git ls-files -s`, without writing the index. A
  mismatch, an unreadable file or a conversion Git cannot apply without a
  filter fails closed. This runs at preflight and at the final recheck.
  Also compare each indexed entry's type and mode with no-follow metadata,
  independent of `core.filemode`. A regular file must still be regular with
  the indexed executable bit where the filesystem represents one, and a
  symbolic link must still be a link whose target bytes match its blob. On
  Windows, where the executable bit is not represented, compare type only.
  An ambiguous or unreadable mode fails closed.
- **Submodules and nested repositories.** Any populated submodule makes the
  checkout ineligible: keep the task and run and log the reason. In a
  linked worktree its Git directory lies under the admin directory, so its
  commits can exist only there, and no witness outside the target can be
  kept valid without writing refs. Any nested Git directory, or a submodule
  whose population cannot be determined, also fails closed. Uninitialized
  submodules are allowed.
- **Object storage.** A surviving branch ref does not prove that its
  objects survive. Inspect the pinned common Git directory without
  following links or running callbacks, and refuse any
  `objects/info/alternates`, `objects/info/http-alternates` or
  `info/grafts`, as `inspectAdoptionMetadataEntry`
  (`workspace_adoption_metadata.go`) already does for adoption. Refuse a
  partial clone: `extensions.partialClone`, any `remote.*.promisor`, or a
  `.promisor` pack. Audit commands also set `GIT_NO_LAZY_FETCH=1`, so a
  missing object fails instead of being fetched, and
  `GIT_NO_REPLACE_OBJECTS=1`, so a replace ref cannot change identity,
  content or ancestry (as `changes/git_history.go` already does). Unreadable object
  configuration fails closed. Production materialization can create such a
  clone (`repoclone/clone.go` uses `--filter=blob:none` on some remotes, for
  example GitLab without a token or SSH without HTTPS auth). Those Worktrees
  stay ineligible and keep their task and run; clone mode is unchanged, and
  public docs state the exclusion.
- **Gitlinks.** Run the parent status with all submodule ignores
  overridden, so a changed gitlink in the index counts as an uncommitted
  change.
- **Per-worktree Git state.** HEAD must be a symbolic ref to the task's own
  branch. Retention keeps that branch, and Git refuses to delete a branch
  checked out in a registered worktree until phase 4. A fetch with
  `--prune` acts on the destinations of the configured refspecs, and both
  Kandev refreshes (`repository_fetch.go`, `repoclone/clone.go`) use them.
  They run in the persisted repository or clone directory, whose effective
  configuration can differ from the checkout's (per-worktree config,
  conditional includes). Read every remote's `fetch` refspecs and `mirror`
  setting callback-free, at preflight and at the final verdict, in the
  checkout and in each refresh entry directory that resolves to the same
  common Git directory, with the same normalized Git environment the
  refresh uses. Any destination that can match `refs/heads/*` in any of
  these contexts refuses removal. Kandev configures no such refspec, so with
  remote-tracking destinations only, every committed change stays reachable;
  a later out-of-band config change is outside the guarantee. Kandev itself
  sets `origin` before fetches (`repoclone/clone.go`, `executor_resume.go`)
  and can check out branches in the repository directory, so a conditional
  include that such a change can activate (`includeIf.hasconfig:` or
  `includeIf.onbranch:`) anywhere in those config chains refuses removal;
  `gitdir` conditions are evaluated statically per context. A
  detached HEAD or any worktree-local ref fails closed. Enumerate all of
  Git's worktree-local namespaces callback-free (`refs/worktree/*`,
  `refs/bisect/*`, `refs/rewritten/*`); an unreadable enumeration fails
  closed. Reflogs are not preserved, matching `git worktree remove`.
  The repository-shared `refs/stash` is not removed.
- **Recovery refs.** A finished Kandev rebase or merge leaves a clean
  checkout with a symbolic HEAD, but its old tip can survive only through a
  standalone per-worktree ref in the admin directory (`ORIG_HEAD`,
  `AUTO_MERGE`) outside `refs/*`. Read every such file callback-free. Each
  exact commit it names must be reachable in the raw object graph, checked
  callback-free and without replacement objects, from the
  candidate's own verified task branch, which retention keeps and Kandev
  fetches never prune. Any other ref, including a local tag or another
  branch that a pruning fetch or maintenance could remove, is not a witness.
  An unreachable commit, or unreadable evidence, refuses removal;
  retention still writes no refs.
- **Unfinished Git operations.** Porcelain status can be empty while an
  operation is in progress, for example after Kandev's merge leaves
  conflicts that a user resolves to the current contents. Reject state in
  the pinned admin directory for merge (`MERGE_HEAD`), cherry-pick or
  revert (`CHERRY_PICK_HEAD`, `REVERT_HEAD`, `sequencer/`), rebase
  (`rebase-merge/`, `rebase-apply/`) and bisect (`BISECT_LOG`).

## Directory incarnation

At reservation, persist the incarnation of every recorded root (parent
root, each checkout and each admin directory) with the cleanup job: device
and inode, birth time where the
filesystem reports it, and a random generation token. Store the token as a
user extended attribute on each directory itself, not as a file inside it,
so it stays readable until that directory's own root unlink and Git status
does not see it. Each reservation owner uses its own attribute name
(`user.kandev.retention.<operation-id>.<owner-token>`), creates it once with
`XATTR_CREATE` and never rewrites it. Expiry fences only database
ownership, so a stalled former owner that resumes can touch only its own
name and never a successor's evidence. Device and inode alone can be
reused after a removal and are never sufficient. Every Unix destructive
root must have its marker created and read back before commit, whether or
not the filesystem reports a birth time; birth time is supplementary
evidence only. If any marker cannot be created or read back, refuse before
commit and keep the task and run.
Every physical effect, including the first audit after restart and every
step on a moved directory, compares a freshly pinned handle with that
evidence. Path, branch/HEAD, registration and the task-root marker are
insufficient. A mismatch or missing evidence keeps a blocked job and never
finalizes inventory. Abort removes only that owner's own token, best
effort; a leftover token never authorizes another operation.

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
phase gap or a restart. Git refuses to lock an already locked registration,
so first persist a `lock_intent` bound to the operation and the admin
entry's incarnation. On first entry and on recovery, under the common Git
fence: an unlocked registration is locked; a lock whose reason is exactly
this operation's counts as acquired; a foreign or unreadable lock blocks
the job, and a lock is never removed to retry. The no-discard verdict then
runs again on the unmoved checkout before the rename. Phase 4 then moves
the admin directory out of the registration area, which ends the
registration atomically.

## Removal effects

Retention removes only what its audit pinned, in durable phases recorded
on the cleanup job with separate checkout and admin-directory identities:

1. **Audited.** The final verdict passed on the pinned handle.
2. **Moved.** Persist `move_intent` with the source and destination names
   and the pinned incarnation. Rename the pinned footprint root, relative to
   its pinned parent, with no-replace semantics: `renameat2` with
   `RENAME_NOREPLACE` on Linux, and `renameatx_np` (`unix.RenameatxNp`, as
   in `local_repository_publish_darwin.go`) with `RENAME_EXCL` on macOS,
   both with the pinned source and destination parent descriptors and
   relative basenames, for the move and any rollback. The destination is an
   operation-specific directory on the same volume (for example
   `.kandev-retention/<operation-id>` under the worktree base). These calls
   resolve the source by name within its pinned parent, so verify the
   destination's incarnation before anything else. On a mismatch, rename it
   back with the same no-replace call and block the job; nothing is
   deleted. Then persist `moved`. Recovery from
   `move_intent` pins both names. If the original still has the recorded
   incarnation and the destination is absent, repeat the complete
   no-discard audit and mount check under the current fences before
   retrying the rename: a verdict from before a restart is never reused for
   an unmoved source. A matching destination with an absent original is
   recorded as `moved`; anything else blocks. A later replacement at the
   original path is never touched.
3. **Contents removed.** Recursively remove the moved directory. Restart in
   this phase resumes on the moved directory by its incarnation, without a
   new cleanliness audit: partial removal is Kandev's own work.
4. **Registration removed.** Still holding the admin-entry fence described
   in Removal footprint, with its digest matching, and under the common Git
   fence, verify the exact admin directory by recorded identity and
   generation, found by that identity rather than through a checkout
   handle. Move it out of the registration
   area to an operation-specific directory under the common Git directory
   (for example `kandev-retention/<operation-id>`) with the same intent and
   no-replace rename as phase 2. Git no longer sees it as a registration,
   so no prune can act on it. Persist the admin `moved` checkpoint after
   verifying the destination and before the first unlink; then recursively
   remove it. Phase-4 recovery has its own verdict, because no checkout
   remains to audit. Before the admin `moved` checkpoint, require the
   durable checkout-removal checkpoint, the admin-entry fence and a
   matching digest, then, under the common Git fence, verify the original
   admin incarnation, the recorded `gitdir` and `commondir` (a backlink to
   any other checkout fails closed; the removed checkout need not exist for
   the comparison), a lock carrying this operation ID, no
   unfinished-operation state and mount confinement before retrying the
   rename or adopting an interrupted one. Also confirm, from the pinned
   common Git directory, that the persisted checkout HEAD and every audited
   recovery commit are still raw-reachable from the retained task branch,
   since a declared writer may have moved that branch while the fence was
   released; otherwise keep the admin entry. This holds on first entry and
   in recovery, for both dispositions. An interrupted rename is
   reconciled as in phase 2 without
   assuming any child was deleted. After the checkpoint, resume on the
   moved directory by incarnation and mount checks only, still holding the
   admin-entry fence. Never adopt a foreign lock, never query checkout
   status in this phase, and never run repository-wide `git worktree prune`;
   unrelated stale or temporarily unavailable registrations stay.
5. **Refs untouched.** Retention writes no refs: no branch deletion and no
   `compactManagedBranch`. The branch stays in the common Git directory and
   keeps its commits, so no ref race with sibling checkouts, Local
   preparation or agent Git commands can strand a surviving checkout.
   Redundant automation branches therefore remain after pruning; public docs
   state this.

A failure before phase 2 keeps the original and the job. Absence under the
verified placement proves completion only for a name whose `moved` state is
recorded; absence after `move_intent` alone is reconciled as above.

Configured repository, workspace and session cleanup scripts never run for
retention, and no script runs with the worktree as its working directory.
Ordinary manual task deletion keeps its existing hooks and Git effects.

## Windows hosts

Native Windows Worktrees follow the same phases with native equivalents.
The existing no-reparse handles in `directory_handle_windows.go` refuse any
junction, symbolic link or volume mount point in the footprint; that
replaces the mount-table check. Incarnation is the volume serial number and
128-bit file ID plus the owner's generation token in its own NTFS
alternate data stream on each directory, created with `CREATE_NEW`; a
volume without alternate streams refuses before commit.
Moves rename through the verified source handle opened with `DELETE`
access (`SetFileInformationByHandle` with `FileRenameInfo`, `ReplaceIfExists`
false, and the pinned destination parent as `RootDirectory`), never by
name, with the same intent and recovery. Tests cover a clean success, a
junction, a replacement directory at the original name, and a source
swapped after the last identity check: the replacement stays at its
original path and the destination is unchanged.

## Overlapping legacy removal

When legacy ten-checkout removal targets an overlapping candidate (its
automation has an enabled history policy), it uses this disposition while
holding the shared reservation from task cleanup: the full cleanliness
verdict including dirt checks even with `removeBranch=false`, the removal
effects above, no configured cleanup hook, and inventory retained on
refusal. Its job records a checkout-only disposition: the footprint is the
checkout and its admin entry, including both pending names of each, for
physical, storage and admin-entry admission. The task root, run and task
stay, and no ref is written,
on the first attempt and after restart. The surviving checkout inventory
row also records a keep-ref disposition. Archived maintenance selection
(`worktree/store.go`), final eligibility and compaction recovery
(`branch_cleanup.go`) honor it, so a later maintenance tick never deletes
or compacts that branch. Count and ranking are unchanged; non-overlapping
legacy removal keeps its current behavior.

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

A checkout that the ten-checkout sweep already reclaimed leaves its task,
run and a `deleted` inventory row, which alone does not prove the bytes are
gone. Before commit such a candidate gets an `already_reclaimed`
disposition. An exact completed retention reclaim checkpoint is reused when
one exists. Otherwise, on a verified placement, require authoritative
absence: no entry at the checkout name under the pinned parent, and no
registration naming the checkout path. Git names the admin entry
independently of Kandev's worktree ID (`manager_lifecycle.go`), so new
placements persist the verified Git admin basename and incarnation. With
one recorded, require that entry absent. Without one (legacy rows), audit
every entry under `<common-git-dir>/worktrees` pinned under the common Git
fence: each must be provably another live registration; one that names the
original checkout, or is unreadable or ambiguous, prevents the absence
verdict. This path never repairs or deletes such an entry.
Any remaining parent root and other resources are audited under the normal
rules. A present replacement, a foreign home or an ambiguous placement
fails closed and keeps the task and run.

New materializations record placement at creation, as task cleanup
requires. Placement is necessary for eligibility, not sufficient: the
verdict above still applies, including the partial-clone refusal.
