---
status: draft
system: office
requirements:
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002
---

# Automation Run History: Legacy Worktrees

## Purpose and boundaries

This companion to [Worktree removal](automation-run-history-worktree-removal.md)
covers checkouts that predate retention or that the existing ten-checkout
sweep selects: how legacy reclaim uses the retention disposition, how its
ordering with an enable is fixed, and which upgraded checkouts are
eligible. The removal verdict, phases and fences are defined in Worktree
removal and apply here unchanged.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002` | Overlapping legacy removal; Legacy reclaim ordering; Upgraded inventory |

## Overlapping legacy removal

When legacy ten-checkout removal targets an overlapping candidate (its
automation has an enabled history policy), it uses the retention
disposition while holding the shared reservation from task cleanup: the
full cleanliness verdict including dirt checks even with
`removeBranch=false`, the removal effects of Worktree removal, no
configured cleanup hook, and inventory retained on refusal. Its job records
a checkout-only disposition: the footprint is the checkout and its admin
entry, including both pending names of each, for physical, storage and
admin-entry admission. The task root, run and task stay, and no ref is
written, on the first attempt and after restart. The surviving checkout
inventory row also records a keep-ref disposition. Archived maintenance
selection (`worktree/store.go`), final eligibility and compaction recovery
(`branch_cleanup.go`) honor it, so a later maintenance tick never deletes
or compacts that branch. Count and ranking are unchanged; non-overlapping
legacy removal keeps its current behavior.

## Legacy reclaim ordering

The disposition must not depend on timing between a legacy removal and an
enable from a peer, nor on which automation's sweep selected the checkout.
Every legacy removal of an automation-run checkout first records a durable
reservation through the task-row admission barrier. The settling
automation stays the ranking key, but the reservation resolves every
automation with a durable reference to the physical target (bound runs,
continuations and retry operations). It takes the task row, then those
automation rows in stable ID order with `FOR UPDATE NOWAIT` as pruning
does; contention defers it to the existing reclaim queue. It records
retention if any of those automations has the limit on, `legacy` only when
all are off, and keeps the target when ownership is ambiguous. A policy
update that enables the limit checks, under its automation row lock, for
unsettled `legacy` reservations on any footprint its runs reference, and
returns retryable `retention_busy` while any exists. A late binding to a
reserved footprint takes the same fence. An enable that commits first
forces the retention disposition. Each reservation settles when its
removal completes or aborts; restart reconciles it under cleanup custody.
Count and ranking are unchanged.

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
  govern as in Worktree removal.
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
Worktree removal verdict still applies, including the partial-clone
refusal.
