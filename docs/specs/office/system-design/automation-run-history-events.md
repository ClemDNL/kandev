---
status: draft
system: office
requirements:
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002
---

# Automation Run History: Deletion Events

## Purpose and boundaries

This companion to [automation run history limit](automation-run-history-limit.md)
and [task cleanup](automation-run-history-task-cleanup.md) defines how task
events behave around a retention deletion: who may receive them, how stale
frames are dropped, and how the browser keeps a pruned card from returning.
It does not own the deletion itself or the run-history prune hint.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002` | Deletion audience; Routing stale frames; Browser membership |

## Deletion audience

The gateway routes a task event to the workspace when its task and run
protection lookups (`store.go`, `service.go`) report no creator protection.
After a joint commit both rows are gone, so both lookups would report none
for a protected task. Retention therefore captures the deleted task's
protected audience (creator protection and owner set) in the same locked
snapshot as deletion and stores it with the committed cleanup marker. The
reason-bearing `task.deleted` uses a minimal projection (task and workspace
IDs and the reason, no title, description, metadata or session IDs) and
goes only to clients in that audience that still pass workspace
authorization. Everyone else receives only the ID-free prune hint. A
missing task or run never yields an unprotected audience.

## Routing stale frames

Ordinary task events captured before the commit can reach a gateway after
it. Every workspace projection that identifies a task goes through one
check: lifecycle frames (created, updated, state-changed),
`session.state_changed`, the `routeTaskProjection` branch for status
summaries and review events, `session.pending_action_changed`, task-linked
GitHub pull request and GitLab merge request updates, and per-task option
frames (`task_notifications.go`). A payload naming several tasks is
filtered entry by entry. The check resolves the exact task incarnation and its
effective audience in one authoritative read, with four distinct results:
`missing`, `protected`, `unprotected` and `error`. Only an affirmative
live `unprotected` result takes the workspace branch. `missing` drops the
frame; `protected` routes to the protected audience; `error` drops it.
The current helper (`automation_credential_access.go`) maps a missing task
to unprotected and must not be used for this decision. This does not depend
on cleanup records, so it holds after physical cleanup and record
retirement. The existing explicit pre-bind routing path stays separate and
requires a live, proven run.

## Browser membership

A frame can pass that read and still be delivered after the deletion and
the last board read. Lifecycle frames therefore carry the task's
incarnation and a workspace-monotonic change sequence assigned in the
writing transaction. The web task store (`lib/ws/handlers/tasks.ts`)
retires a task ID only on a terminal `task.deleted`, and then ignores every
later upsert for it, since task IDs are never reused. A `task.deleted`
carrying `transfer_operation_id` is a live task leaving this scope: it goes
to scoped membership reconciliation before any tombstone and never retires
the ID, so the same task can move back.

A watermark is a closed, committed prefix for its scope, not an allocation
order. Every membership-changing write (create, delete, move, archive and
unarchive) increments a per-workspace counter row under a row lock held
through its commit, taking both workspaces in stable order for a move, so
no lower number can commit after a higher one is visible. Both snapshot
endpoints (`workflow_handlers.go`) read membership and that counter in one
database snapshot. Frames for other updates carry the current counter
value without taking the lock; they never decide absence.

An authoritative board snapshot returns its membership rows and a
watermark from the same database snapshot, for its exact scope (workspace,
workflow and the caller's authorization projection). For that scope the
store keeps the latest complete snapshot watermark. An upsert or
`task.created` for an ID absent from that snapshot, with a sequence at or
below its watermark, never creates a card, even for an ID the browser has
never seen. A later sequence, such as a task moved back or newly created,
still applies, and an event for another scope is unaffected. A truncated
snapshot sets no watermark; events it does not cover are resolved by a
canonical membership read, never by inferring absence.

The snapshot's membership and watermark are applied in one step by the
shared board reconciliation, for both the multi-workflow loader
(`use-all-workflow-snapshots.ts`) and the single-workflow loader with live
membership (`use-workflow-snapshot.ts`, `task-overview-merge.ts`). Which
in-flight or already merged cards survive is decided by event sequence,
not by arrival after fetch start: a card inserted by an event at or below
the new watermark and absent from the snapshot is evicted, while a card
from a later event is kept.

Task-route and boot hydration (`session-page-state.ts`,
`task-detail-route.tsx`, `state-hydrator.tsx`, `state/hydration/hydrator.ts`)
is a board writer too. It applies the same ordering: a retired task ID, or
a row at or below the current complete-scope watermark and absent from
that snapshot, is not inserted, and a partial hydration payload never
advances a watermark.

A canonical task read used as the membership fallback (`fetchTask` in
`task-transfer.ts`) carries the task's change sequence and projection
scope. Its result goes through the same admission check as an event
(`admitTaskEvent`), never straight to `handleTaskUpdated`: a result for a
retired ID, or at or below the scope watermark for an ID absent from that
snapshot, is discarded.
