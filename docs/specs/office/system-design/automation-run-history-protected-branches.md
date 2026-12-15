---
status: draft
system: office
requirements:
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002
---

# Automation Run History: Protected Branches

## Purpose and boundaries

This companion to [Worktree removal](automation-run-history-worktree-removal.md)
defines how a task branch kept by retention stays a durable witness for
the commits it audited, once its checkout is gone. Retention itself writes
no refs. This design constrains the Git operations Kandev issues; it is not
write isolation for Git that agents or users run themselves.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002` | Protected-ref record; Managed fetches; Other ref mutations; Writers during removal |

## Protected-ref record

`git worktree lock` protects the registration, not the branch ref. Before
the first checkout move, under the common Git fence, the job publishes a
durable protected-ref record for the task branch and its audited tips. It
is honored while the job is blocked and after restart, for both
dispositions, and phase 4 turns it into a kept record. A Kandev recreate
that re-registers a checkout for the branch with every audited tip
reachable retires the record: from then on the branch is an ordinary task
branch with a live checkout, and its owner's later rewrites (Pull with
rebase, Rebase, amend) are not retention effects.

## Managed fetches

While a record exists, every Kandev-issued command that can write refs in
that common Git directory takes the common Git fence and, under it,
resolves its effective destination set: configured fetch refspecs and
refmap read callback-free in its execution context, plus the exact
refspecs on its command line. That covers repository refresh, clone
refresh (`repoclone/clone.go`), scoped fetch, the Worktree manager's
named-branch fetch, agentctl fetch and pull (`GitOperator.Pull`), and the
Office config workspace's status fetch and pull (`configloader/git.go`)
when that clone shares the common Git directory. If a destination could
prune or overwrite a protected branch (a pattern that matches it, or an
exact destination equal to it), the command fails closed with a retryable
configuration error, writes no ref and never falls through to an unchecked
command. Other destinations, such as an explicit `<b>:<b>` fetch of an
unrelated branch, proceed. A later config change therefore cannot let a
managed fetch prune or overwrite a protected branch.

## Other ref mutations

Kandev's other built-in ref mutations obey the same record. Worktree
recreate (`worktree add -B` in `manager_lifecycle.go`, including retries
and the PR snapshot path) and any branch reset resolve the proposed new tip
under the common Git fence. A protected branch may move only if every
audited tip stays raw-reachable from the new tip; otherwise the ref is
left unchanged and the operation returns a typed conflict.

Pull integration, Rebase, amend and RenameBranch (`agentctl/server/process/git.go`)
act only on the branch checked out in their own working tree, so they
reach a kept branch only after a recreate has attached it, which retires
the record as above. Any other Kandev ref update that names a protected
branch without a checkout may run only if the current tip stays an
ancestor of the result; otherwise it returns a typed conflict.

## Writers during removal

During removal, Git run in a Kandev shell or process for a linked
workspace is a declared writer like any other write and is fenced by that
shell's or process's admission, whoever typed the command; Git in an
unlinked process is outside the guarantee. After cleanup settles, the
rules above cover Kandev-issued Git only and are not permanent write
isolation.
