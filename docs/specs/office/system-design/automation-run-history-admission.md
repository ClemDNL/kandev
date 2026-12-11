---
status: draft
system: office
requirements:
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002
---

# Automation Run History: Dispatch and Reset Admission

## Purpose and boundaries

This companion to [automation run history limit](automation-run-history-limit.md)
owns the ordering of ordinary publication, managed delivery, and manual
unscoped reset against pruning. It does not own retention policy or physical
task cleanup. Existing retry-specific operation and launch ownership remains
in force.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002` | Ordinary publication and launch; Managed delivery settlement; Unscoped reset |

## Ordinary publication and launch

Insert the admitted ordinary run with its pending-publish ownership in the
same transaction. This record identifies the exact run, publisher incarnation,
handoff token, and the existing trigger/dedup identity. Do not store raw
webhook payload or initial input: preserve existing redaction/projection.
The publisher offers the same run and handoff token using the current
execution transport. `ReconcileOpenRuns` does not use its generic unbound-run
fallback on a pending handoff, even before a consumer exists.

The writer fence changes `pending_publish` to a single exact-run dispatch
claim before any task creation, continuation selection/mutation, or provider
work; do not rely on `WithRetryRunLock`'s pre-lock lookup. Missing, terminal,
wrong-token, or already-consumed deliveries have no side effects. Keep the
ID-less legacy path separate: identified failures update the exact run only,
never create a replacement via `RecordRun` or reenter the automation mutex.

A live publisher renews its ownership through handoff. Recovery may fence
a lost publisher with a token-checked writer transition against consumption.
If no consumer has ever been admitted, the winning recovery transition can
re-offer the same occurrence only when the existing safe persisted inputs
are sufficient. Otherwise settle proven non-launch and apply existing
webhook retry semantics for a proven taskless failure. A stale event carrying
the invalidated token cannot launch. If the consumer won, keep the exact
launch claim, never infer non-launch or release the key because the publisher
or its transport disappeared.

For a consumed claim, retain owner incarnation, attempt token, exact
operation identity, and preparation/task, queued start and acceptance
identities. Ceiling deferral hands off the same claim to the exact durable
queue item; consuming it can continue once. Startup reconciliation,
stop/cancel, provider settlement and queue completion use token-checked
updates. Resume an accepted/ambiguous operation only after previous-owner
fencing and authoritative reconciliation. Preserve its dedup key while
acceptance is unknown. A timeout alone is not proof of no side effect. Do not
hold SQL locks across launch I/O.

## Managed delivery settlement

Before enqueue, persist an exact-run claim and the immutable original managed
destination and stable input occurrence ID. The host pins the selected
session and queue incarnation with its durable admission of that occurrence.
`DispatchManagedAutomationRun` sends outside the writer fence. Pruning and
startup reconciliation consult host-owned, status-only settlement evidence
keyed by original destination/installation, occurrence, and original queue
incarnation. This is a private host path, not a bypass for plugin reads. The
host retains terminal identity long enough to settle outstanding occurrences
across session replacement, reinstall, approval revocation, or detachment.
If the acknowledgement was lost, resolve its original admitted incarnation
from the host ledger; never consult the replacement queue to infer absence.

Reconcile pending operations even if the run displays Failed or the enqueue
retry limit was reached. Unknown or evicted evidence cannot prove absence.
Only definitive non-admission under the original identity or a proven
terminal input permits row-only pruning. Never redirect, launch a replacement
input, or delete the conversation or its input ledger during settlement.

## Unscoped reset

Writer-side admission happens before cancellation, teardown, or other
destructive effects. In one transaction check creator authority across both
runs and receipts; persist the authorized exact run cohort, task and launch
references, reset operation ID and owner token. A denied reset does not stop
anything. Fence new admission/binding, prune claims, and competing resets.
Previously admitted operations can settle under their exact enrolled identities
and record the resulting task reference for this cohort, never an unrelated
run. Do not add runs to the frozen cohort after admission.

A busy automation does not silently acknowledge a one-shot trigger. During
reset, an authenticated HTTP webhook that was not durably accepted gets a
retryable 503 with `Retry-After`, without consuming its key. Keep the existing
acknowledgements for true duplicates and filtered deliveries. Manual Run
returns a typed conflict rather than claiming success. Schedule/provider
pollers defer without advancing the occurrence past the gate; already
accepted plugin deliveries stay in their durable queue for retry. The reset
receipt-only action keeps its separate empty-history precondition.

Reset phases are `admitted`, `executing`, and `finalized`. While executing,
persist the outcome for each exact cancellation and task cleanup, or reconcile
it against its durable operation and resource-cleanup record before trying
again. Unresolved provider acceptance keeps the fence. Recheck task sharing
under the reference fence at each removal. The owner token covers state writes
and the provider operation identity; do not transfer the claim while an old
owner can still issue non-idempotent effects. On request cancellation or
restart, recover by the original token and cohort, independent of future
firings. Before effects, an owned operation may safely abort after draining
admitted work; after any irreversible effect, resume/reconcile instead of
unfencing an incomplete reset. Do not hold SQL locks across I/O.

The final transaction removes only the admitted cohort and authorized
receipts, settles the reset operation, and releases the gate together.
Retain a terminal acknowledgement keyed by logical reset request ID; a retry
of that request after a lost reply observes the original result, never resets
later history. When ownership is ambiguous, block competing mutation until
reconciliation rather than reporting false success.
