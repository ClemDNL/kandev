---
status: draft
system: office
requirements:
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002
---

# Automation Run History: Task Cleanup

## Purpose and boundaries

This companion to [automation run history limit](automation-run-history-limit.md)
defines the task lifecycle boundary for pruning a run that owns a task. The
main design owns selection, authority, policy, and pruning requests. This
part owns idle reservation, the joint deletion commit, and durable recovery.
It uses the task system's existing cleanup queue without adding a second queue.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002` | Idle task deletion and recovery; Preserve retained usage |

## Idle task deletion and recovery

- Use a retention-specific prepare path at the task lifecycle boundary, not the
  ordinary cascade prepare mutations. Preparation may persist the durable
  reservation, a read-only resource inventory, and the token-owned usage
  preservation state below. Do not reparent children, transfer workspace
  ownership, release group membership, remove dependencies, cancel runs,
  finalize sessions, or delete workspace bytes before commit.
  Treat tasks with surviving children, shared environments/group owners, or an
  incoming blocker edge from any extant task as nonexclusive. In particular,
  pruning cannot release a failed blocker on another task. Row-only pruning
  requires both unchanged authority and another durable owner for subsequent
  task cleanup. Revalidate under the task fence. For an eligible leaf, stage
  removal of outbound links, group membership and vacancy in the joint
  transaction. No incoming blockers of surviving tasks are removed. Defer
  normal task change notifications until commit. Use existing workspace
  preflight without discard consent.
  The automatic retention job disables configured repository/workspace/session
  cleanup scripts for **all** providers, local and remote, including effects
  triggered by stopping the runtime. This is a retention-only disposition:
  ordinary manual task deletion keeps its hooks. Host Worktree removal, its
  cleanliness verdict, directory incarnation, Git effects and upgraded
  inventory are specified in
  [Worktree removal](automation-run-history-worktree-removal.md).
  Before deleting an SSH-backed task, verify each SSH task directory in the
  prepared inventory with a read-only ownership and cleanliness probe,
  including SSH-only tasks without a local worktree row. A present directory
  requires recorded launch-time SSH profile reclaim opt-in, proven task and
  directory incarnation ownership, and a clean verdict. If the owned
  location is verifiably absent, no directory needs reclaim permission.
  Disabled/unknown consent for a present directory, dirt, safety refusal,
  or unverifiable evidence keeps both records. Automation retention does
  not grant SSH reclaim permission.
  The same boundary applies to a present SSH directory: Kandev-managed SSH
  sessions and shells are fenced, and existing reclaim checks verify the
  directory incarnation and cleanliness immediately before removal. Shells
  or processes started on that host outside Kandev are not fenced.
- Preserve the ten-checkout worktree-only policy. For worktrees (including
  candidates already selected) that can overlap an enabled history policy,
  order reservation publication and legacy reclaim under the existing
  `retention.AcquireMutation` lease. Acquire it before task/cleanup locks
  and release it after publishing durable reservation or completing the
  legacy removal. Prune defers or waits without other admission locks while
  legacy owns the lease; if it acquires afterward, re-read inventory rather
  than using handles chosen earlier. Legacy rechecks for a foreign live
  prune reservation inside the lease, at the worktree manager's destructive
  boundary, not just at candidate selection.
  At that same boundary, apply the full idle predicate for overlapping
  tasks, including admitted shells and parked interactions. Use the same
  task-row admission barrier to reserve legacy removal for an overlapping
  target while it owns the lease; no new work may start after that check
  and before removal. That reservation never authorizes task deletion.
  Release on completion/abort; process restart reconciles under exclusive
  worker custody. Keep the ordinary legacy policy and ranking unchanged.
  Run history pruning and overlapping legacy removal in the cleanup
  custodian, so the existing lease covers both physical effects. At
  terminal settlement, in the same transaction, record a coalescible
  legacy-reclaim request keyed by exact workspace and automation, before
  pruning or manual deletion can remove the finalizing run. The automation
  is taken from the settling run, never inferred later from the task. On a
  compatible peer, the shared transport carries only a wake for that request
  to the owner rather than running removal locally; the owner drains
  unconsumed requests on start and reconciliation, so a lost wake delays
  but never drops work. The owner re-ranks under that identity and re-reads
  current selection, liveness and ownership. No in-memory observation from
  the peer transfers custody.
  Before any script, removal, or inventory finalization, verify the original
  placement here as for full deletion. Shared, verified storage is required
  for forwarded physical reclaim. An aged-out checkout on a peer-private
  volume remains in place and in inventory; no same-path or missing-path
  result on the custodian may settle it. Report the placement block without
  attempting cleanup there. Outside shared retention, keep the previous
  legacy placement contract.
  Overlapping legacy removal uses the retention disposition in
  [Worktree removal](automation-run-history-worktree-removal.md#overlapping-legacy-removal).
- Treat any task-scoped canvas lifecycle row, including a draft or an active
  release, as a nonexclusive resource that prevents retention from deleting
  the task. Recheck `canvas_lifecycle_metadata.task_id` under the task fence.
  Workspace-scoped canvases with only `origin_task_id` do not participate and
  must remain unchanged. Do not call destructive canvas deletion before the
  joint commit or assume the resource cleanup job handles canvases.
  Task-scoped creation and installation must take that same task-row fence
  and validate the task and reservation in the transaction that admits
  canvas metadata/authority. A concurrent admission that wins protects the
  task; one that loses cannot persist a canvas for a missing/reserved task.
  Follow the existing canvas admission lock before taking the task row; the
  prune transaction does not take a canvas lifecycle lock or perform canvas
  mutations. Use same-database writer admission, not a read-replica check.
- Use a typed **retention** reservation in the prepared cleanup job, not a
  `managed_delete` marker or an ordinary age-cancelled preparation. It carries
  task identity, run ID and the owning prune claim token. Treat reserve and
  complete inventory as two uncommitted phases; tag them as committed only
  inside the successful joint delete. The idle check and reservation share the
  transaction and task row fence. The start/resume barrier must recognize
  this reservation as well as existing kinds; never stop a live task.
  The worker keeps the owning claim alive through preparation. Reconciliation
  bypasses the generic age-based cancel for retention. Under the same task
  row fence, cancel only a still-uncommitted reservation whose claim was
  released or is expired; use the exact token for cancellation, renewal and
  final commit. A takeover must retire the old reservation before claiming
  the task with a fresh token. Check both ownership and expiration again at
  commit; a stalled old worker cannot revive its reservation, commit deletion,
  or touch the new cleanup job. Recovery never cancels a currently owned
  reservation just because another backend started.
- Reservation is reciprocal with ordinary delete (including Keep Files),
  archive, cascade, and archive/workspace reclaim. Before changing ownership
  or consent, normal producers must reject/defer a live retention reservation,
  and retention must refuse any foreign prepared or active cleanup, under the
  same task-row lock. Check the actual lifecycle entry and all underlying
  reservation writers. `resource_cleanup.go` activation, cancel, restore and
  snapshot CAS paths must recognize retention: only the committed phase can
  activate; only the exact owner can prepare or cancel while uncommitted (or
  token-fenced expiry reconciliation can cancel). Generic callers cannot
  overwrite consent, activate an uncommitted job, cancel or revive it.
  This fence does not depend on Usage History being enabled.
- Serialize reservation and final commit with all task admission paths
  (new or existing sessions, prompt/queue admission, resume, launch recovery)
  and task-reference writers. Extend the existing shared row fence rather
  than adding a process-only lock. A writer must verify the live task and
  check the barrier in the same transaction that admits work or binds the
  reference. `managedSessionStateWriter` is the start/resume state-write
  boundary; `taskCleanupBarrierLocked` already protects session/worktree
  creation. Inventory remaining writers, including retry and both continuation
  policies, with a path-specific regression for each family. For dependency
  insertion, both `CreateTaskBlocker` and `ReplaceTaskBlockers` must acquire
  both endpoint task row fences in canonical task-ID order and validate live
  endpoints in that transaction; SQLite must reserve its writer first. A
  committed edge protects the candidate; a late edge is rejected rather than
  dangling. `task_blockers` has no task FK, so a preflight read is insufficient.
  If a writer wins first, revalidation sees its admission/reference. If
  retention wins first, the losing writer defers or returns the lifecycle's
  busy/not-found result without launching against the claimed task.
- Apply the task fence to shell scope setup, registration, activation, resume,
  and every lazy start/restart. Resolve task environments to their current
  owning task. Record admission under the shared task-row lock before a
  provider operation can escape the transaction; keep the admission until
  the provider confirms the PTY is stopped or start failed without a live
  PTY. Expiry or a disconnected browser alone is not proof of an idle
  runtime. Include ordinary, bottom-panel, and script shells, including
  remote agentctl-only scopes with no `user_terminals` row. Use the actual
  runtime inventory, not absence of rows, for existing/untracked scopes;
  if inventory is incomplete or a scope cannot share the fence, refuse
  pruning that task. No retention operation may call `StopScope` on admitted
  work. The shell that loses a race fails or defers before touching the
  runtime or workspace, not after returning a successful start.
- Direct workspace mutations are writers too. Inventory every backend path
  that mutates a task workspace through agentctl or the host checkout,
  including the file editor (`ApplyFileDiff` and other file writes in
  `workspace_file_handlers.go`), streaming uploads in
  `workspace_file_http_handlers.go`, Git operations in `git_handlers.go`,
  `manager_workspace_branch.go`, the task changes coordinator, provider
  PR/merge/fork helpers that touch the checkout, and canvas authoring
  writes. Before calling the client, each records an admission against the
  owning task under the shared task-row fence. It holds the admission until
  authoritative completion; a streaming upload holds it until the upload
  settles. An uncertain RPC result keeps admission until the execution is
  stopped or the operation is confirmed finished. A client lease pins only
  the client, so it is not admission. A losing writer fails before issuing
  the RPC; a winning writer keeps the task.
- Cold execution ensure and recovery are admissions too. The shared
  `GetOrEnsureExecution` path, controller creation and workspace admission
  (`manager_workspace_admission.go`) take a reciprocal admission bound to
  the task, environment and executor incarnation before any side effect,
  for every executor including SSH and repository-free environments that
  have no Worktree recovery claim. Hold it through authoritative creation
  settlement. Repeated read-only checks are not a reservation. A reserved
  task rejects the ensure before it creates an executor or controller.
- Kandev-managed processes are writers for their lifetime. This includes
  non-PTY commands from `process_runner.go` (dev servers, scripts) and the
  embedded code-server from `vscode_handlers.go`, including instances
  already running. Record admission against the exact task, environment and
  executor incarnation before launch, and keep it until the agentctl process
  inventory proves the process and its owned descendants exited. A
  disconnected browser, a launch response, or unknown/incomplete inventory
  is not quiescence; reuse the runtime-reclaim process checks in
  `manager_lifecycle.go`. An ambiguous start stays protective across restart.
  The language-server bridge is the same kind of writer. Gateway lease
  creation (`lsp_handler.go`, `lsp_lease.go`) records admission against the
  task, environment and execution before dialing agentctl, and agentctl's
  launch and restart (`agentctl/server/api/lsp.go`, `StartPipedProcess`)
  refuse without it. The admission is carried through delayed install and
  start and through detached or resumed leases until the exact process and
  its descendants are proved stopped. A client or lease pin is not
  admission; a losing bridge never starts a process on the task host.
- Agent-owned background work is a writer too. A detached launch whose tool
  card is terminal (`event_handlers_streaming.go`) still writes until the
  provider's background-complete signal. Protection carries from the
  owning turn to the exact workload without a gap: a turn is not idle for
  retention until every detached launch reported in it is recorded as a
  nonterminal row in `task_session_background_work` or
  `task_session_background_runs` (`background_work.go`), and any
  nonterminal row protects the task, across restart. Only authoritative
  runtime settlement, or process inventory proving the workload and its
  descendants exited, clears it. The process-local parked projection
  (`parked_projection.go`), a terminal tool card, a missing probe sample or
  an unverified launch is not settlement.
- Agentctl's workspace Git tracker is a Kandev writer too. Its background
  poll and explicit fresh status (`workspace_git_poll.go`,
  `workspace_git_status.go`) run `git status`, which can invoke fsmonitor
  and filter callbacks; `GIT_OPTIONAL_LOCKS=0` and a temporary index do not
  prevent that. Every tracker observation is admitted against the task like
  any writer. The reservation refuses new observations for the candidate
  until abort or removal settles, and drains in-flight ones before the
  preflight verdict: agentctl process inventory must prove each observation
  and its descendants exited. Unprovable drain keeps the candidate. Abort
  resumes polling. The asynchronous detail queue
  (`workspace_git_status_worker.go`), with its correction and retry path,
  is covered too: a basic observation transfers its admission to the
  queued detail job without a gap, or the job acquires a new admission
  before its first workspace access and drops on loss. The admission lasts
  until the detail command, its text conversion callbacks and descendants
  settle. The reservation drops or fences every queued job.
- Read-labeled agentctl Git commands are callback-capable too: commit
  history and commit detail (`GitLog`, `GitShowCommit` in `git_log.go`) can
  start a signature verifier through `log.showSignature`. Every agentctl Git
  command on the checkout is admitted at the agentctl command boundary
  against the task, environment and physical footprint, and holds the
  admission until the command and its descendants settle. A request that
  already obtained its client but loses admission starts no command. These
  read routes also pass `-c log.showSignature=false` and `--no-textconv`.
- Use the task deletion transaction (`deleteTaskWithVacatedStep`) to commit
  task/session removal together with qualified run deletion, dedup evidence
  and the committed cleanup marker. Wire a narrow internal transaction
  participant from backend assembly, not automation SQL in task service code.
  On PostgreSQL keep the task lifecycle's normal hierarchy/step/task order:
  the task participant obtains the task row before attempting the automation
  row, as the existing retry identity trigger does at session/turn insert.
  Attempt the automation row lock with `FOR UPDATE NOWAIT` when already
  inside that boundary; contention rolls back/skips the prune candidate,
  never the foreground admission. Taskless pruning needs only the automation
  row. No retention path holds the automation row while waiting for any
  task/hierarchy/session/turn lock: take all needed lifecycle locks first,
  and acquire no further contended locks after the automation lock. Where a
  new binding-side barrier check is needed inside an existing automation-first
  writer, do not introduce a blocking task acquire; enter the task fence
  first, or defer a busy binding using its existing retry outcome. SQLite
  reserves the writer before first read. No admission mutex or transaction
  spans preflight, inventory capture, process exits, teardown or publication.
  Row-only deletion uses the same writer eligibility and access checks
  without reserving task cleanup.
- Aborting before commit leaves both rows, hierarchy, dependencies and
  workspace ownership unchanged and releases only this operation's barrier.
  After commit, task history is gone and file teardown can be pending: the
  existing resource cleanup worker starts or retries the explicitly committed
  job after restart. Never activate a reserved/prepared retention job merely
  because the task is missing. Never report post-commit failure as rollback.
  The task-deleted event follows [retention deletion events](#retention-deletion-events);
  the prune event follows the run commit. Publish failure does not roll back
  deletion; reconnect or foreground reads still return current history.

## Retention deletion events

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

Ordinary task events captured before the commit (created, updated,
state-changed) can reach a gateway after it. For lifecycle and projection
events the gateway distinguishes a live, unprotected task from a missing
or deleted one: a non-delete frame is routed only while the task row of
the same incarnation still exists, and is dropped otherwise. This does not
depend on cleanup records, so it holds after physical cleanup and record
retirement. The existing explicit pre-bind routing path is unchanged.

A frame can pass that check and still be delivered after the deletion and
the last board read. Lifecycle frames therefore carry the task's
incarnation and a workspace-monotonic change sequence assigned in the
writing transaction, and authoritative board snapshots return the
workspace sequence at read. The web task store
(`lib/ws/handlers/tasks.ts`) retires a task ID on an exact `task.deleted`
and ignores every later upsert for it, since task IDs are never reused.
When a snapshot shows a task absent, the store records that snapshot's
sequence for the ID and ignores upserts at or below it; a later change,
such as a task moved back, carries a higher sequence and still applies.

## Physical provider admission

The retention worker uses an explicit provider allowlist, not the normal
`performTaskCleanup` provider fallback:

- Host Worktree, through
  [Worktree removal](automation-run-history-worktree-removal.md).
- Local executor tasks. The retention job never removes the selected
  checkout or folder, which the task does not own. If the inventory shows any
  other task-owned data-bearing resource, refuse before commit.
- SSH, under recorded reclaim opt-in and the checks above.
- Tasks without a materialized workspace or executor resource.

Data-bearing Local Docker or Remote Docker writable layers, Kubernetes
volumes, Sprites sandboxes, plugin environments and any other provider are
not admitted in this capability. Before the joint commit, such a task and
its last cleanup-owning run are kept, logged with their identifiers and
provider, and invoke no provider destroy operation. The normal manual delete
route keeps its existing behavior. Public docs list the supported executors.

## Committed cleanup custody and SSH retries

Retention cleanup's startup reset requires exclusive process-lifetime custody.
Reuse backend `ownershiplock` before starting or activating the physical
worker and hold it until every owned cleanup call has stopped and joined.
Pruning has a designated custodian for the database and verified shared
storage, but **ordinary cleanup is not globally assigned to it**. Partition
the existing cleanup queue's claims, startup resets and inline activation by
recorded storage placement; each placement has its own exclusive home lock
and persistent identity. With all limits off, a private peer may still run
its regular cleanup. The same-path file in a different home is not its
target. A mixed-placement ordinary job has per-placement cleanup obligations
under its original operation and cannot settle until each owner verifies its
portion; do not let the first worker claim, reset, or complete another
placement's portion. Unknown placement remains pending rather than being
silently assigned to the caller. Retain the existing verified local-home
behavior for standalone legacy jobs.

Ordinary cleanup jobs committed before the upgrade carry no placement. On
shared PostgreSQL, the cutover readiness check fails while any unplaced
pending or active ordinary job remains. Operators drain those jobs with the
old workers after fencing old producers, or resolve each one offline:
backfill placement only from proven identity (the resource path verified
under exactly one home with matching incarnation evidence), or abandon it
with an explicit operator command that keeps its files and logs them. Never
guess a home. A standalone backend keeps its verified local-home behavior.

Compatible peers can record runs and participate in retries. Only the
designated retention custodian prunes and executes retention work for its
verified scope. A different lock directory must not claim or reset that
custody. Cross-host physical takeover without storage-backed single custody
is unsupported; fence and drain the original owner first.
No database connection timeout or expired *pruning* lease can transfer
committed physical cleanup custody.

Database custody does not prove access to a peer's filesystem. Bind local
workspace, session, terminal and executor inventory to the original
storage placement/incarnation at materialization (runtime home/volume plus
resource identity), including session-scoped paths such as `quick-chat`.
Before any joint task/run deletion, verify under the reservation that all
owned resources are physically addressable by the custodian using the
recorded placement. Do not build a path under the current backend's home
for an unknown or foreign resource. If the task spans private homes or
placement is unknown, refuse full deletion and keep its last ownership
record. Compatible peers can still run retries and keep ordinary local work.
Upgraded inventory without recorded placement follows
[Worktree removal](automation-run-history-worktree-removal.md#upgraded-inventory).
After a committed job, missing or changed placement blocks cleanup while
preserving the original inventory; only absence under the verified original
placement proves completion. Adopting relocated storage requires
verified identity as part of the offline handoff, not rewriting a path by
guessing. Test different homes on one PostgreSQL database with a real
peer-local workspace, including a same-named or absent custodian path.

Claim each job atomically with its attempt identity and use that returned
identity through execution, persistence and completion; never reload another
attempt's generation. When the old process has exited, the new lock holder
can recover its interrupted jobs without another firing. If a provider
operation can continue after the old process exits, verify the original
operation is finished before reissuing it; an unknown outcome is not proof
that a teardown did not start. Test with two PostgreSQL connections and a
compatible peer starting while the owner is blocked after claim and inside
teardown. Assert retry admission/recovery on the peer with all limits off,
without resetting the cleanup job, and recover only after the old owner exits.

### Restoring compatible backups

The live lock identity is not a permanent ban on restoring to a new volume.
For backup validation, restore into isolated storage and use offline,
read-only database and inventory checks; do not start an active worker,
mount production workspaces, connect to real executors, or send events.
This does not rebind production custody.

For an actual compatible restore, first fence the source backend's launch
and executor access. Use an explicit offline custody rebind against the
restored database, naming the recorded source binding and target home.
On the same host, acquire the source custody lock as well as the target
lock before replacing the binding; fail if either is held. When old storage
is unavailable, do not infer death from a missing file or failed connection:
require externally verified host/workload fencing and exclusive storage
custody before performing the offline rebind. There is no live takeover or
force mode while the original owner may still act. Keep both database
writers and provider work fenced through rebind, then start the single
replacement worker under the new lock. Before physical cleanup, reconcile
target incarnation and outstanding provider operations from the restored
job; unknown or mismatched targets stay blocked, not silently deleted.
Test a compatible restore on a distinct volume with pending cleanup and
prove that a live, unfenced owner cannot be displaced.

### Identity-bound SSH cleanup

For eligible SSH directories, the admitted inventory carries a provider-backed
incarnation in addition to the route and path. Bind it to the verified host,
remote parent identity, and a stable task-directory generation recorded when
that directory was materialized. Verify the same instance at preparation and
at destructive I/O through an identity-bound provider operation that cannot
delete a replacement inserted between verification and removal. Do not treat
a resolved path, a clean Git probe, or a marker read followed by a separate
path-only removal as ownership. If the provider cannot supply those guarantees
for an existing directory, retain the task and run. Apply the same proof to
linked checkout removal and the matching registration; never remove a
replacement's worktree registration.

The retention cleanup stop reason is **runtime-only**. The pre-reclaim
stop path must verify the exact owned controller/process (using tracked
or persisted launch proof) before stopping it and must not run configured
workspace or session cleanup scripts. Carry that disposition through
`resource_cleanup_jobs.go` into SSH `StopInstance`, both the tracked and
persisted paths; an unverified handle or provider that cannot isolate stop
from workspace effects blocks that teardown. Do not use the normal terminal
delete reason which allows provider session cleanup. No workspace mutation
is allowed before the separate identity-bound, no-discard reclaim operation.
Have the SSH materialization path (`executor_ssh_operations.go`) return
and persist the original incarnation at allocation and route the real
provider (`executor_ssh.go`, `executor_ssh_reclaim.go`) through this
contract; do not mock away the path-based fallback in verification.

On retry, first reconcile any previously accepted provider operation; do not
repeat while its result is unknown. A verified missing original name under
the recorded, accessible parent and matching host can settle an absent
target before Git probing. Distinguish an authoritative missing entry from
permissions, transport failure, traversal/symlink refusal, or an inaccessible
parent. A different incarnation at that name must be preserved, not treated
as the original to remove.

| SSH outcome after commit | Retention cleanup disposition |
| --- | --- |
| Original verified removed or absent | Mark that target complete. |
| Dirty checkout, stash, unpublished commits | Keep target pending. Retry with bounded backoff after safe verdict; do not discard. |
| Probe/transport/removal failure or unresolved provider result | Keep inventory and progress; retry safe reconciliation with bounded backoff. |
| Disabled or unknown reclaim consent, shared/replaced directory, unsupported platform, invalid path, or unsupported checkout | Preserve it, surface as blocked with the reason, not removal success. No destructive retry without renewed proof of existing consent, identity, and eligibility. |
| Unknown verdict | Fail closed; keep inventory and report blocked. |

Never lose original target identity or completed phases at an attempt limit.
A resumed job needs no new firing. Report success only when every owned
target is removed or verified absent. Ordinary/manual cleanup keeps its
existing outcome semantics.

## Preserve retained usage

The retention path must not use the unowned `PreserveTaskUsage` /
`ReleaseTaskUsage` pair. With Usage History enabled, reserve first and use
the existing usage capture/cursor mechanism with ownership by the same
retention operation and claim token. Extend the preservation fence with that
ownership, matching task incarnation as well. Serialize with ordinary task
deletion and refuse a different owner's fence; do not overwrite or release
it. Each copying page, ready transition, abort, and completion must verify the
exact token under the task/usage fence. Usage projections keep their existing
idempotent keys; copied records are accounted once, not duplicated on retry.

Release a retention fence and its cursors on abort or abandoned-reservation
recovery only when the exact token still owns the uncommitted reservation,
under the same task-row boundary; release both parts atomically before an old
task becomes admissible. A successor copies any usage since the old fence's
release using fresh high-water marks; old pages and releases cannot touch the
successor. At the joint commit, validate the ready fence and detach retained
usage links with `CompleteTaskUsageTx` using the matching owner, before the
task row is removed. Do not detach on abort. No retention usage fence is
necessary when Usage History is disabled, but always reconcile existing
fences despite a flag change. If it becomes enabled before commit, require
completed preservation or abort the attempt without deleting either row.
