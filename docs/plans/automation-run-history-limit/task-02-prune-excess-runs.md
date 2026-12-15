---
id: "02-prune-excess-runs"
title: "Prune excess runs"
status: pending
wave: 2
depends_on:
  - "01-run-history-limit-setting"
plan: "plan.md"
requirements:
  - REQ-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002
acceptance_criteria:
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.1
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.2
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.3
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.4
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.5
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.6
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.7
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.8
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.9
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.10
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.11
  - AC-OFFICE-AUTOMATION-RUN-HISTORY-LIMIT-002.12
system_design:
  - ../../specs/office/system-design/automation-run-history-limit.md
  - ../../specs/office/system-design/automation-run-history-task-cleanup.md
  - ../../specs/office/system-design/automation-run-history-admission.md
  - ../../specs/office/system-design/automation-run-history-worktree-removal.md
  - ../../specs/office/system-design/automation-run-history-events.md
  - ../../specs/office/system-design/automation-run-history-legacy-worktrees.md
  - ../../specs/office/system-design/automation-run-history-protected-branches.md
---

# Task 02: Prune excess runs

## Summary

After each recorded run, a background worker deletes the automation's runs
beyond its newest N, with their hidden or visible automation tasks, skipping
open, retry-pending, and live runs. A pass that deleted runs publishes
`automation.runs.pruned`, which the gateway forwards to the workspace.

## In scope

- Stamp epoch-bound signals in each run insert without a second write. Claim
  exact cohorts from the worker only; verify worker claim failure does not
  abort admission or dispatch. Keep later signals unconsumed and recover
  missed wakes, interrupted leases, and policy changes.
  Preserve an unclaimed signal on manual single-run deletion. Pause the
  worker, record then delete the sole signal row, restart without another
  firing and verify eligible older rows are pruned. Delete-all cancels work.
- Writer-side final rank, work, retry, authority and ownership checks. Keep
  protected rows when necessary for creator access. Distinguish active tasks
  from referenced tasks, including operation-backed and PR references.
- Existing task lifecycle cleanup barrier, idle-only delete and shared
  run/task transaction wired through backend assembly. Serialize against
  every start/resume, pending interaction and task binding path. Use the same
  task fence for Office blocker writers and the same reservation token for
  retained usage preparation, release and recovery.
- Dedup receipts, atomic delete-all reset, prune-only first-attempt retry
  fallback, prune event and workspace-scoped gateway subscription, the
  durable `automation_prune_notices` gateway reconciliation, and the
  purpose-scoped `reset_preview` read, including the `filtered` purpose for
  exact displayed IDs with skip dispositions and timeline group snapshots.
- Direct workspace mutation admission (file editor, Git handlers, branch,
  changes coordinator, provider PR helpers, canvas authoring) under the task
  fence, and callback-safe Git inspection for retention and overlapping
  legacy removal.
- Writer-side admission and durable delete claims for single-run deletion,
  including each per-run call of a status-filtered delete-all, against the
  reset gate and prune claims. Stop Run and Disable cancellation writers
  take the same admission and defer to, or are enrolled by, the owning claim.
- The `access_generation` fence on Task 01's retention policy writes
  (update and enable-on-create).

## Out of scope

- Frontend handling of the notification (Task 03).
- Changes to manual run deletion outcomes, other than admission against a
  reset, or to the ten-checkout reclaim policy; overlapping legacy removals
  share the new custody boundary.

## Acceptance

- A committed firing under the current enabled epoch prunes excess eligible
  runs only. Stale epochs and ranks cannot authorize deletion; 100 refused
  rows do not prevent later deletions. Pruning never reopens a deduplicated
  delivery, resets PR review-request generation, or changes retry matching.
  Test manual deletion with retention off against automatic pruning and verify
  the old empty-key fallback, explicit empty first attempts, and nonempty keys.
  Test plugin body replay inside its TTL after prune and delete-all, and
  unchanged post-expiry behavior using a controlled clock.
  With the limit on, a terminal run whose unarchived visible Kanban task is
  idle is pruned with that task, while a `task_created` run with a live
  binding and a terminal run whose task has a newly admitted turn survive.
  On both engines, assert retry history page/cursor/high-water with many
  attempt-less terminal groups and a bounded retained run set; no group
  hydration for empty groups and no deletion of replay tombstones. On both
  history endpoints, prune a group's last attempt between group selection
  and attempt loading: the envelope is consistent and its cursor still
  reaches a retained-group control.
  For regular and retry admission on independent stores, pause after a negative
  precheck, commit a winner and prune its held key to a receipt, then resume
  the loser. Assert normal duplicate response, one dispatch and skip audit.
  Exercise the receipt-aware PR precheck and explicit reset ordering.
  Also pause a positive advisory lookup, commit a reset, and resume the
  caller; a stale duplicate audit must not resurrect the cleared key.
- Only an idle, authorized, exclusively owned automation task can be jointly
  deleted with its run. A late start or task binding cannot cross the
  reservation. Prove concurrent firing still works while teardown is stalled;
  preserve related task topology, creator restrictions and the last
  authority-bearing MCP binding. Test two PR subjects so one retains its own
  policy even when earlier eligible rows age out.
  Contrast a completed parked session with an outstanding interaction/answer.
  Launch a real detached background workload from an agent turn and let the
  turn complete: pruning refuses before and after the background
  observation and after restart, and a later firing prunes once the
  workload is confirmed settled.
  Race task shells against retention in both orders, including live script
  shells without terminal rows, lazy starts, and unavailable remote inventory.
  Assert no adopted shell is stopped and no late start touches a pruned task.
  A failed blocker keeps its dependent inadmissible; race both creation and
  replacement against pruning and require no dangling edge.
  Make a completed visible automation task a qualifying child of a
  surviving routine, and race an ordinary reparent against pruning in both
  orders: the child survives, the parent's completion gate is unchanged,
  and no surviving edge points to a deleted task.
  Row-only pruning leaves a discoverable retry-task owner; after its last
  real reference is removed, exercise cleanup and stale delivery fencing.
  Test a lone shared continuation pointer later replaced: the old task must
  remain discoverable for cleanup. Use same-creator runs with different
  credential snapshots; exercise recovery and terminal plus prompt/exec
  authorization after an attempted row-only prune.
  Race manual last-owner removal against row-only pruning, in both orders
  on independent stores and for cross-automation references. Require a
  surviving discoverable owner or durable cleanup obligation.
  On two PostgreSQL connections, revoke the policy setter's direct
  membership, and separately an inherited-only unit grant or the workspace's
  unit placement, before the protected prune commit: nothing is deleted,
  even for the matching creator. In the inverse order, the revocation waits
  and then observes the committed prune. A workspace owner without a direct
  membership row remains authorized.
  For the versioned history reset, the receipt-only reset, the legacy
  delete-all, a single-run delete and a status-filtered delete-all item,
  commit a workspace revocation (direct or inherited) between the caller's
  initial service check and durable admission on a second connection
  through the production dispatcher: no claim, cancellation, retry
  cancellation, teardown, task or run deletion, or receipt clearing
  happens, even for a matching creator.
  Through the real WS dispatcher on two PostgreSQL connections, pause a
  limit enable after its initial authorization, revoke the caller's
  workspace access, then resume: the policy is unchanged and the next
  firing prunes nothing. In the reverse order, the committed enable stays
  valid for unprotected rows.
  Pause ordinary identified dispatch after its initial lookup and attempt to
  prune its exact run: pruning refuses while publication or dispatch is
  unresolved. Separately fence a proven non-launch (or use a duplicate of an
  already settled claim), prune that eligible row, then resume the stale
  identified delivery: no task, continuation, provider, or audit row
  effects, and exactly one later valid dispatch.
  Test live ordinary claims across peer startup, owner exit before and after
  acceptance, and ceiling-deferred handoff with stale-owner settlement.
  Pause ordinary firing after commit but before event publication; test peer
  startup while publisher lives and recovery after publisher exit. Verify
  dedup and dispatch count, safe input projection, and a late stale offer.
  Open a second real store with a failed-looking keyed webhook whose
  terminal/protocol state is still live or ambiguous; verify the key survives
  schema initialization and same-key delivery is still deduplicated.
  Exercise the one-time legacy proven taskless repair and terminal release.
  For managed delivery, lose the last enqueue response after the host commits;
  protect the failed-looking run until authoritative terminal evidence, and
  prune only the row without touching the original managed conversation.
  Lose acknowledgement before destination/session replacement or approval
  revocation; settle only against original host evidence, with no redirection.
  Race host admission against settle-or-close in both orders. Pause before
  host commit; after closure a stale sender cannot enqueue, while an admission
  winner is reconciled from its pinned queue without deleting its input.
- Task/run deletion is atomic and committed cleanup is recoverable on restart.
  Verify live and expired claim ownership on two stores. Restart after usage
  fence acquisition and after ready, assert resumed writes on intact tasks,
  reject stale owner release, and retain usage exactly once on commit.
  With Usage History off, race reservation against manual Keep Files and
  archive reclaim on separate PostgreSQL connections in both directions.
  Assert that uncommitted activation/cancel/restore attempts cannot start
  cleanup or change the reservation and that the workspace survives.
  In the already-required `internal/backendapp` PostgreSQL suite, race real
  task-scoped canvas admission and pruning on two connections in both orders.
  Test an active task canvas, a separately promoted workspace canvas, and
  interrupted/rolled-back deletion; preserve release authority and files.
  Prune events follow commits and are forwarded only to the owning workspace.
  Crash the custodian after a prune commit and before publish, and separately
  accept the publish but fail the peer handoff (transient workspace reader
  error), while a peer browser stays connected and idle. With no later firing
  or navigation, gateway notice reconciliation refreshes it within 15 s.
  Start a gateway with no baseline, have its browser read stale history,
  commit a prune and drop its hint before the first notice read: that first
  read still refreshes the browser within one interval plus coalescing.
  With a process-local ordinary bus and a peer gateway, prune a task shown as
  a visible Kanban card and open in a task route on the peer, including a
  crash before `task.deleted` publishes: the card disappears and the route
  converges through generic membership handling. Only a delivered
  `task.deleted` with reason `automation_retention` shows the retention
  notice. In the same hint window, manually delete or revoke access to
  another open task: it converges without a retention notice.
  In a previous/current database fixture, enable a limit after upgrade on a
  standalone backend with a verifiable pre-upgrade Worktree and on shared
  retention with an unstamped one. Seed the standalone checkout through the
  previous writer with no synthetic cleanup HEAD and a branch advanced from
  its base. Assert the first is pruned under its proved HEAD and captured
  incarnation; the second and an ambiguous one keep task, run and files
  with a logged reason.
  On a shared previous/current database, leave an already-deleted task with
  a pending ordinary cleanup job and no placement: the cutover readiness
  check fails until the job is drained by the old worker or resolved by a
  proven-identity backfill; a same-path file in a different home survives.
  Validate the coordinated cutover in an isolated previous/current writer
  fixture (`TestAutomationRetentionCutover`, backendapp). Exercise a legacy
  writer still connected before cutover and reconnect afterward with the old
  credentials. Assert it cannot replay a pruned key or mutate reserved cleanup,
  and that the compatible worker can still dedup and resume cleanup.
  For committed cleanup, start a second backend with a separate PostgreSQL
  connection while the owner is blocked after claim and during removal.
  Prove only the process-lifetime custodian can reset jobs; after its exit
  a successor drains the job without another firing. Check a mismatched home.
  Verify real peer-local resource placement with separate homes on one DB;
  absence under the custodian's different root must not settle cleanup.
  With every limit off, perform ordinary deletion on the private peer;
  restart that placement worker and drain its job only. Verify its original
  files disappear, a same-path custodian file survives, and the custodian
  never resets or settles the peer's job.
  Run two compatible gateways with the isolated NATS coordination bridge
  and PostgreSQL. Fire real ordinary and retry-enabled automations, proving
  one execution per occurrence and local execution bus semantics unchanged.
  An idle peer receives pruning; a peer legacy wake reaches its custodian.
  Drop a legacy wake and restart: the durable request is drained and the
  checkout reclaimed. Delete the finalizing run before the owner runs, and
  give the task a newer reference from another automation: the request
  still reclaims under the settling automation only. Share one idle dirty
  checkout between automations A and B, with independent writer
  transactions: (1) with B already on, or B's enable winning first, A's
  sweep uses the retention disposition and touches neither the dirty bytes
  nor a cleanup-script canary; (2) with both off and A reserving first, B's
  enable returns `retention_busy` with no policy write and A settles with
  ordinary legacy behavior; (3) after A settles, B enables and the next
  overlapping removal uses retention. An unshared off-mode checkout keeps
  legacy behavior.
  Reject mismatched coordination configuration and preserve a peer-private
  aged-out checkout plus a same-path custodian checkout.
  Exercise SSH-only targets: clean with opt-in on/off or unknown, known
  absence, dirt/unreachable, clean replacement at the same path, late stash
  and unpublished commits, and crash after removal before persistence.
  Preserve the replacement and recover a verified absent original on restart.
  Start a compatible peer with all limits off and run retry admission and
  recovery over PostgreSQL independently of cleanup custody.
  Use the real SSH materialization, tracked/persisted stop and removal paths:
  pause after preflight, replace or dirty the directory, and verify neither
  scripts nor deletion touch it. Include a clean successful removal.
  Admit a Kandev-managed SSH shell before reservation: the task, run and
  bytes stay. After reservation, a new shell is rejected without any runtime
  call. An out-of-band write before the final reclaim recheck keeps the
  bytes and the recoverable job. On a real SSH target, hide a tracked change
  behind assume-unchanged before preparation, and separately dirty it
  before the final recheck: both keep task, run and bytes. An fsmonitor
  and an external filter canary never run; a clean control is removed.
  Put a sentinel under a Git-ignored bind mount on a real SSH target: a
  pre-existing mount keeps task, run and sentinel; a mount added before the
  post-commit recheck keeps the sentinel and the pending job; an unmounted
  control is removed.
  Pause real local worktree cleanup after audit, substitute the path, and
  prove no script or removal touches the replacement. Exercise a clean
  original and late-dirty original through the same automatic job. Assert
  manual cleanup still invokes its ordinary hook.
  Stop after commit, replace the worktree directory before restart with the
  same pathname, branch/HEAD and registration: no removal or inventory
  finalization, and the job stays blocked. A verified original completes.
  Use an identity-provider fixture that returns the same device and inode
  for two incarnations: a missing or different generation token prevents
  removal and finalization of both checkout and admin directory. Without
  extended-attribute support pruning refuses before commit; with no birth
  time but a valid marker it proceeds, and with a birth time but a missing
  or unreadable marker it refuses before commit.
  With a birth time present but xattrs unavailable or marker creation
  refused, there is no joint delete, physical effect or committed job.
  Crash right after Git writes the registration lock and before any
  checkpoint: recovery treats the matching lock as acquired, reruns the
  verdict and completes; a foreign lock blocks without unlocking.
  Pause a stale reservation owner immediately before its marker write and
  before its abort compensation, let an independent owner take over and
  commit, then resume the stale owner: the successor's job still verifies
  and removes the original. Cover xattr and NTFS stream markers.
  Leave a real merge with a clean index and worktree but pending
  `MERGE_HEAD`: preflight and the committed-removal recheck both refuse.
  Interrupt removal after the first unlink inside the moved directory, and
  after the moved directory is gone but before the admin directory is
  removed: restart completes the original without a firing, while a new
  checkout at the original path and an unrelated registration survive.
  Crash before and after each no-replace rename (footprint root and admin
  directory) and before its `moved` checkpoint: recovery retries from the
  verified original, adopts only a matching destination, blocks on
  ambiguity, never settles inventory from absence after intent alone, and
  never adopts a foreign registration lock. Crash after the phase-4 intent
  but before the admin rename, with the checkout already removed: recovery
  uses the phase-4 verdict without checkout status and completes, while a
  replacement admin directory at that name refuses. On Linux, swap the
  footprint source name after the last identity check: the destination
  mismatch is renamed back and the job blocks without deleting anything.
  Crash after `move_intent` but
  before the rename, then dirty the still-original checkout while the
  backend is down: recovery reruns the full audit and keeps the bytes and a
  blocked job; a clean original control completes. With a parent-root
  footprint, put a sibling mount under the parent root (outside every
  checkout) before commit: preflight refuses. Restart after a child
  checkout is removed while the moved parent is still present: recovery
  identifies the parent by its own incarnation and completes.
  Hold a real job before and after commit and race storage dependency
  cleanup and orphan quarantine in both orders, including a late-dirty
  checkout: neither moves, deletes or finalizes any recorded root.
  Stop after the admin directory's children are removed but before its root
  unlink: restart identifies the moved admin directory by its extended
  attribute and completes; a replacement at that boundary is refused.
  Pause after the first admin unlink: a managed writer on the enclosing
  repository cannot enter the moved name, and recovery completes despite
  the digest change the job itself caused. A job blocked before the admin
  `moved` checkpoint still requires the digest on resume. While such a job
  is blocked, let an admitted writer retarget the admin entry's `gitdir`
  backlink to another checkout with the lock and other digest fields
  unchanged: resume refuses and the entry is kept. Repeat with the writer
  changing only `kandev-nested-workspace.include` and `.exclude`, and
  `config.worktree`, for automatic pruning and checkout-only legacy reclaim:
  resume refuses and the changed bytes stay.
  Rebase a real linked Worktree through the agentctl Git handler so its old
  tip is reachable only from `ORIG_HEAD`: preflight refuses for automatic
  pruning and overlapping legacy removal, and the commit stays; a control
  whose old tip is on the task branch is removed. With tag pruning
  configured, a rebase whose old tip only a local tag names refuses for
  both automatic pruning and overlapping legacy reclaim, and the commit
  stays reachable across a production refresh. Make the old tip an
  ancestor of the task branch only through a replace ref: both automatic
  pruning and overlapping legacy reclaim refuse; a raw-ancestor control is
  removed. After checkout removal, block the job before the admin move,
  let an admitted writer on the enclosing repository rewind only the task
  branch so the checkout HEAD and `ORIG_HEAD` commits are no longer on it,
  then resume: the admin entry is kept. A fast-forward control that keeps
  those commits completes. In the same blocked interval, have that writer
  change only the common `remote.*.fetch` mapping to cover `refs/heads/*`,
  then run the production refresh while blocked and again after restart:
  the protected-ref record rejects it before it touches the task branch,
  and the admin entry and the commit stay; a remote-tracking-only control
  completes. After phase 4, give a sibling Worktree a per-worktree refmap
  that writes `refs/heads/*` and run a real agentctl Pull there, and a
  repository and clone refresh: each fails closed with a configuration
  error and the kept branch still reaches its original tip; a
  remote-tracking-only Pull control succeeds. After pruning, a real
  `PullBeforeWorktree` create and recreate of an unrelated named branch
  through its explicit `<branch>:<branch>` fetch succeeds. After
  checkout-only reclaim, recreate the PR Worktree with a fetched snapshot
  that diverges from the kept branch: the branch and its audited tips stay,
  with a typed conflict, including after restart; a snapshot that contains
  the tips recreates normally. With no checkout registered, a Kandev ref
  update naming the kept branch that does not keep its tip as an ancestor
  returns a typed conflict and the audited tips stay reachable; a
  fast-forward update and an unprotected branch proceed. Recreate the
  checkout through Kandev with every audited tip reachable: the record
  retires, and a `Pull(rebase=true)` with a diverged upstream in that real
  attached checkout then proceeds as for any task.
  Register the Office config clone as a Worktree source and, after
  retention keeps a branch there, run Office status and pull with a
  branch-targeting mapping: both are refused without running Git; a
  remote-tracking-only control works.
  Restore a quarantined directory into the vacated original checkout name
  after the move, in both acquisition orders: the losing restore changes
  neither files nor quarantine state. Race a normal and a forced
  quarantine purge, and a permanent deletion, against reservation and
  against a committed job with no task row, on independent PostgreSQL
  connections: a losing purge issues no Git command, removes no bytes and
  leaves quarantine state unchanged.
  In a normal clone without alternates or promisor packs, make one tracked
  blob unreadable while its working file is intact: preflight refuses for
  automatic pruning and overlapping legacy reclaim; a healthy control is
  removed. Back a readable witness object only by linked object storage
  inside the footprint, and separately supply a missing witness through an
  inherited `GIT_OBJECT_DIRECTORY` override: both refuse before commit for
  full pruning and checkout-only reclaim; a self-contained clone control is
  removed.
  Bind-mount a directory with a sentinel file under a Git-ignored path in
  the checkout: preflight refuses with task, run and sentinel intact; a
  mount that appears after commit blocks the job before traversal and the
  sentinel survives.
  Attach a folder source from an independent task to the candidate checkout,
  to a child directory of it, and to a sibling folder under a parent-root
  task workspace: pruning keeps task, run and bytes. Race that attachment,
  and a managed write through it, against reservation in both orders and
  after commit but before teardown: a winning borrower keeps everything; a
  losing attachment is rejected. A clean parent-root workspace with a
  root-level artifact is removed as one footprint. A sibling repository
  under that root, registered to the workspace but not attached, and an
  unregistered sibling repository both keep task, run and files, as does a
  sibling bare repository holding a unique commit, at preflight and when it
  appears before the committed-removal recheck. Race a
  real local repository initialization under the root against reservation
  in both orders: a winning initialization keeps the footprint; a losing one
  fails before writing. Bind-mount the candidate checkout, and separately one
  of its subdirectories, at an unrelated path, and attach that path as
  another task's folder source: pruning keeps task, run and bytes, and a
  new attachment of the alias is rejected while a reservation exists.
  Register the source repository as a real local repository and add a
  sibling Worktree: retention removes only the candidate checkout and its
  admin entry, while the source repository, its registration and the
  sibling stay. Register the candidate checkout, and separately a path
  inside its admin entry, as another workspace repository through
  production create, exact Host create, find-or-create backfill and
  local-path update. Race each against reservation in both orders and after
  commit before the move: a winning registration keeps task, run and bytes;
  a losing one leaves no row or partial update.
  Give the source repository an object alternate into the footprint, and
  separately make it a partial clone with a missing object: preflight
  refuses before commit, nothing is fetched, and objects, task and run stay.
  Give a Local task the enclosing source repository as its workspace. Pause
  after the final verdict and between the checkout and admin phases, and
  race a managed shell running Git and a write that changes the candidate's index or
  adds a worktree-local ref: writer-first keeps the candidate before commit
  or holds the job with bytes intact, and retention-first refuses the
  writer. After restart and on a blocked-then-resumed job, a changed admin
  digest keeps the admin entry. Repeat for overlapping checkout-only legacy
  reclaim.
  Race production reported and detected adoption on both sides of
  reservation, including failure after an exclusion write: when retention
  wins, no include, exclude, config or inventory change happens.
  Recovery-adopt a checkout with unique commits as its own source clone:
  automatic pruning keeps its task and run, overlapping legacy removal
  keeps its checkout and inventory, and its object store is intact, while
  a linked Worktree control is removed.
  A real populated submodule, clean or not, keeps task, run and files; an
  uninitialized submodule control is removed. Change an uninitialized
  submodule's gitlink in the index under `submodule.<name>.ignore=all`:
  preflight and the committed recheck refuse.
  Hide a tracked change behind assume-unchanged, and a materialized
  skip-worktree file outside sparse checkout: both refuse. A detached HEAD
  and any `refs/worktree/*` or standalone `refs/rewritten/*` ref to a commit
  not reachable from the task branch refuse at preflight and at the final
  recheck.
  A sparse checkout with unmaterialized skip-worktree paths stays eligible.
  On Windows with native handles, a clean Worktree is removed, while a
  junction in the footprint and a replacement directory at the original
  name both refuse. A source substituted before the final no-delete-sharing
  open fails the incarnation check with no rename, and a rename of the
  source attempted while that handle is held gets a sharing denial with no
  substitution. Run the Windows cases on a native Windows host and the
  macOS no-replace rename, mount and crash-before-checkpoint cases on a
  native macOS host; cross-compilation does not count. On macOS, also
  replace a parent name after the parent is pinned: move and rollback act
  through the pinned parent descriptors, not the new name.
  Add an unrelated stale registration in the same repository: retention
  removal leaves it. A reference-transaction hook canary never runs, and
  the branch and its OID are unchanged after retention and after
  overlapping checkout-only legacy reclaim, including after restart. Archive
  that task and run real archived branch maintenance: the keep-ref branch
  stays, while an ordinary archived branch remains eligible for compaction.
  Run a
  real sibling recovery `git worktree prune` after the checkout move: the
  locked pending registration survives until the job removes it.
  At a barrier after preflight, attempt a session launch and a shell
  admission on a real host Worktree: both are refused or keep the task.
  Dirty the worktree before the destructive recheck: bytes and the job
  survive. Give the branch an unpublished commit: the worktree goes and the
  branch stays. Include a clean real Worktree success.
  For Docker, Kubernetes, Sprites and plugin environments with data, assert
  the task and run stay, a log names the provider, and no destroy is
  called, with a manual-delete control. For a Local task, assert the
  selected folder survives deletion.
  Race a real file save and a real Git commit/pull against reservation in
  both orders: a winning writer keeps the task; a losing writer never sends
  its RPC. Hold an uncertain RPC result: the task stays until confirmation.
  Race a cold read/ensure on a parked session and an HTTP streaming upload
  against reservation in both orders, on SSH and on a repository-free
  environment without a recovery claim: a reserved task creates no executor
  or controller, and an upload winner keeps the task until it settles.
  Configure an fsmonitor canary and an external clean filter: aborted
  preparation and the committed-removal recheck invoke neither, refuse the
  filter, and leave the index bytes unchanged. Start the real agentctl
  tracker with a blocking fsmonitor canary: preflight cannot declare the
  task idle while an observation can still invoke it, and a losing
  observation never invokes it. Configure a fetch refspec whose destination
  covers `refs/heads/*` with an unpublished commit on the task branch:
  preflight refuses and the commit stays reachable through repository
  refresh; a remote-tracking-only control is removed and its commit stays
  reachable after refresh during and after unregistration. Give the
  enclosing repository a different effective refspec from the candidate
  (per-worktree config or a conditional include): preflight refuses, and a
  production branch refresh keeps the unique commit reachable. Add an
  `includeIf.hasconfig:remote.*.url` include that a Kandev origin change
  would activate with a branch-targeting refspec: preflight refuses; then
  change origin through Kandev after an eligible control is unregistered
  and refreshed, and its retained branch still reaches the original commit.
  Materialize a Worktree cold through the production clone path from a
  remote that honors `--filter=blob:none`: it is kept with its task and run.
  On two connections, race an `attempt_only` delete of a Failed attempt
  against its group's live Scheduled attempt: the writer refuses with no
  launch, generation, sibling status or outbox change.
  Freeze a timeline group delete, then insert a scheduled attempt on a
  second connection with no client refresh: the group request is rejected
  as stale with no row, status, launch or outbox change. In the inverse
  order the admitted group claim keeps the new attempt out until it
  settles, and later dispatch is unaffected.
  Hold a real agentctl enrichment after basic status but before its detail
  job starts, and separately while the detail command runs with a textconv
  canary: retention-first never starts the detail command, and writer-first
  keeps the candidate until it settles. On a parked Worktree, a signature
  verifier already started by commit history or commit detail blocks
  retention, and a request that acquired its client but lost admission
  starts no verifier.
  Route a real post-commit retention `task.deleted` for a creator-protected
  task through the production broadcaster to the creator, a same-workspace
  non-creator and a foreign workspace: only the creator receives the event,
  with no title, description or session IDs; the non-creator receives only
  the ID-free hint, and the creator's card and route converge.
  Hold a protected task update before routing, commit pruning, deliver the
  prune and delete notifications, then release the old update, and again
  after physical cleanup completes: the same-workspace non-creator receives
  no old payload or task ID. Pause an update after its live-row check,
  apply the deletion and the last board read, then release it, including
  on a peer whose `task.deleted` was lost: the card does not return.
  Commit the joint deletion between the former existence and audience
  reads of a protected task frame and of a `session.state_changed` frame:
  a same-workspace non-creator client receives neither payload. Hold a real
  protected status summary and a review frame until after the joint commit,
  releasing them before and after cleanup retires its metadata: no
  non-creator receives the frame or the task ID. Do the same with a
  delayed `session.pending_action_changed` and a task-linked pull request
  update across a real protected prune: no task or session ID reaches the
  non-creator, and the browser does not restore stale data.
  Age a dirty idle checkout under an enabled policy beyond ten and force
  legacy-first ordering: bytes and inventory survive and no hook runs; a
  clean control is removed. Repeat with a dirty eleventh terminal checkout
  still within the newest 50 under a limit of 50: the same retention
  disposition applies, no hook runs and the branch is unchanged. With the
  limit off, legacy removal is unchanged.
  On a parked Worktree task, race a real non-PTY process start and an
  embedded code-server start (and an already running instance) against
  reservation in both orders: the winner keeps the task and files, the loser
  never starts, and an ambiguous start stays protective across restart.
  Pause a real language-server bridge after the agentctl WebSocket upgrade
  but before `StartPipedProcess`, and race it with reservation in both
  orders; repeat with a detached live lease. A losing bridge never starts
  the process; a winner keeps the task until the process is proved stopped.
  With a Kandev-managed writer, change a tracked file's bytes without
  changing the size, mtime or other metadata Git checks
  (`core.trustctime=false`): preparation and the final audit both refuse,
  and the live index is unchanged. With `core.filemode=false`, change only a
  tracked file's executable bit, and separately replace a tracked regular
  file with a symbolic link to identical content: preparation and the final
  audit refuse; a clean control is removed.
  Race legacy reclaim (paused after its final check) and prune reservation in
  both directions, including active shells/interactions; rollback whichever
  prune preparation owns the target and check original files and inventory.
  Pause an off-mode legacy removal of a dirty checkout with a script canary
  after its reservation, then enable the limit from an independent
  PostgreSQL connection: the enable returns `retention_busy` until the
  legacy reservation settles. When the enable commits first, the legacy
  removal takes the retention disposition: no hook runs and dirty bytes stay.
  Test compatible offline custody rebind to restored storage with a committed
  job, old owner lock contention, and read-only isolated backup verification.
  Exercise the empty-history receipt reset endpoint: scoped boolean only,
  authorize the unscoped reset, reject a raced new run, preserve task pointers,
  and leave plugin webhook TTL isolation intact. Seed a protected receipt with
  no protected run remaining; check both WS reset actions and the projection
  as the non-creator and the creator.
  Lose the receipt-only reset response, generate a different cohort and
  empty history again. Replay the original revision and logical ID through
  WS with a fresh correlation ID; the later keys remain held until a fresh
  confirmation.
  For `history`, a run inserted before `reset_preview` is in the shown count
  and the confirmed cohort; a run inserted after the preview rejects the
  operation before any effect. For `receipts`, a receipt-cohort change after
  the preview rejects; the preview reveals nothing to an unauthorized caller.
  Through the versioned WS dispatcher with the limit off, reset history with
  hidden and visible automation tasks, including restart and replay: the
  hidden task is deleted once, the visible task and workspace survive, and
  both run rows are removed.
  Start a second backend while the first is paused after the plugin worker's
  claim and before task binding: the live owner continues and completes once.
  Kill the first owner instead: the successor marks the claim failed without
  a second task. Hold a reset past the old retry horizon on a controlled
  clock with a pending plugin receipt: attempts are not spent, the payload is
  kept, and exactly one dispatch follows release.
  For unscoped delete-all, pause after writer-side authorization/cohort
  admission and exercise late protected and unprotected firings from a peer.
  No post-snapshot task is swallowed. Mix a foreign receipt with an active
  unprotected task; on denial assert zero stop/delete calls.
  Exercise authenticated filtered, duplicate, and new HTTP webhook requests
  while reset is busy: identical 503, no skip or key consumed. Retry after
  reset and verify uniform 200, durable filter skip, and no duplicate
  dispatch. Manual Run reports busy and polling keeps eligibility.
  Exercise real signed GitHub App push and completed check-run ingress with
  two matching automations, one reset-blocked. After restart and reset release
  assert exactly one execution per intended automation, including redelivery
  of the same GitHub delivery ID and durable acknowledgement before reply.
  Pause signed ingress before committed intake, send overlapping same-ID
  delivery, and stop the first owner. No success before commit; explicit
  redelivery commits one cohort. Test an empty accepted cohort and reject a
  stale claim completion. Disable or replace a matched trigger before queue
  drain; the obsolete event cannot fire its replacement after restart.
  With two connections, race trigger mutation between locked validation and
  insert in both orders; only the unchanged original sibling match can
  execute after an obsolete sibling. Drive a real task-linked PR merge while
  a reset is held, retire its watch and restart. The stored occurrence fires
  once after release without another PR update.
  Restart before the first reset effect, after one deletion, and after the
  final transaction before reply. Resume only the original cohort, reject stale
  owner effects and replay of the completed reset, and reopen admission.
  After one task deletion commits, make the next one a definitive refusal:
  the reset settles as terminal `partial`, the refused and unattempted rows
  keep their dedup keys and cleanup references, replay after restart
  repeats no deletion, and a new firing is admitted once the gate opens.
  Use the production WS dispatcher: lose the versioned reset reply, admit a
  new run, reconnect and replay the logical ID with a fresh correlation ID.
  The new run survives; a new confirmed logical ID can reset it.
  Drop the first unscoped reset frame or crash before its admission commit,
  add a new run, then resolve or replay the original logical ID and confirmed
  revision. The later task survives; a resolved `not_admitted` ID rejects a
  late first frame and the editor can obtain fresh confirmation.
  Exercise the real prior dispatcher when a new client sends the dedicated
  reset action against nonempty history; assert no run, task or pointer is
  touched, and keep the legacy run-array and delete-all contracts unchanged.
  Race ordinary automation, managed schedule and workspace deletion with
  an exact pre-bind dispatch, a reset after its first effect, and an accepted
  managed input with a lost reply. Recover the original operations without
  orphaning tasks, losing evidence, or repeating teardown.
  On independent connections, take the parent gate while a group delete is
  between tasks and while a Stop or disable cancellation has an uncertain
  provider result, in both orders and through direct managed-schedule
  removal: the parent waits for or reconciles the claim, issues no
  duplicate stop or cleanup, and a claim attempted after the gate is busy.
  Race the parent gate against a held prune reservation in both orders on
  independent PostgreSQL connections, including a parent crash and direct
  managed-schedule removal: parent-first admits no retention commit and
  token-aborts the reservation with its usage released before the cascade;
  prune-first keeps its committed cleanup job in custody and the parent
  does not delete that task again.
  On independent PostgreSQL connections, race a single-run delete and a
  filtered delete-all per-run call against an unscoped reset in both
  orders, pausing after each side's admission: exactly one stop and cleanup
  per run, no effects from the loser, and a reset confirmed before the
  delete claim is rejected as stale. Crash a delete claim before and after
  its first effect: recovery releases or completes it, then a reset is
  admitted.
  With two peers, pause before a real ordinary stop and a retry stop, and
  race manual Stop Run and Disable against a reset and a single-run delete
  in both orders: one effective cancellation per run and no retry or plugin
  ledger change outside the owner token.
  Run these races separately for the dedicated disable action and for an
  update with `enabled: false`, in both acquisition orders; an update that
  also carries a stale policy revision persists no cancellation obligation
  and issues no stop or receipt change.
  Through the production host repository status route and fresh-branch
  preparation, race an unregistered selected candidate path, with a blocked
  status callback, against reservation in both orders: a losing request
  starts no Git command, and an admitted callback keeps the checkout until
  it exits.
  With the limit off, let the real ten-checkout sweep remove a checkout,
  then enable the limit and fire: the `already_reclaimed` candidate and its
  run are pruned. Repeat after an enabled checkout-only reclaim. A `deleted`
  inventory row whose directory still exists, and one in a foreign home,
  keep task and run. With the checkout gone but a leftover or unreadable
  Git admin entry for it, a legacy row without a recorded admin basename
  keeps task and run and the entry is untouched; the fully absent control
  is pruned.
  For the `filtered` preview, assert skip dispositions for a live sibling
  outside the displayed IDs and the group snapshot's IDs and generation.
  Through the production preview and dispatcher, a sole scheduled retry and
  a fully displayed live group are both skipped in Attempts, the preview
  counts match the writer's decisions, and no group state changes.
  Through the production dispatcher with no client refresh, let a confirmed
  Running target finish as Succeeded with unchanged IDs and generation: no
  stop, retry cancellation, task delete or run delete happens for it. On
  two connections, park the delete after its projection read and race a
  terminal completion and a primary-session switch in both orders: when
  the status writer wins, the claim is stale and nothing is stopped,
  cancelled or deleted. Repeat without a client refresh for task deletion,
  primary-session deletion, a retry promotion and a plugin receipt failure:
  when the status writer wins, no claim is recorded and nothing is torn
  down. Move the primary session Running → Cancelled → Running through the
  production state writers while a filtered preview is frozen, on separate
  PostgreSQL connections: the old claim is stale with zero effects. Do the
  same for a Triggered → Task Created bind between preview and claim (still
  Running) and an Archived → unarchived → Archived sequence: both old
  confirmations produce no stop, cancellation, teardown or delete. Repeat,
  pausing after validation, for managed delivery settlement, pre-bind task
  publication with no status change, and retry launch reservation: when the
  writer wins, no claim is recorded and nothing is issued. For a timeline
  group, leave the selecting row unchanged and change only a sibling's task
  or primary-session projection, with attempt IDs and generation unchanged:
  the group claim is rejected before any stop, revocation or teardown.
  Through the production stop path, pause after a claim's turn A matches,
  finish A and start turn B in the same session from a peer connection
  before the stop effect: B either waits for the admitted stop or runs
  untouched while the claim settles with no effect for A; no session-wide
  stop hits B. Continue that race through task teardown, in both orders and
  across recovery after the exact no-op stop: B's transcript and workspace
  stay, no task-wide cancellation runs, and the claim reports a no-effect
  refusal or `partial`.
  Enable the limit on a managed automation, detach or revoke its
  destination, then save `0` through the real `automation.update` at the
  current revision: the save succeeds, and an outstanding old-epoch pass
  commits no deletion afterwards.
  In a two-attempt timeline group, commit the first deletion and make the
  second a definitive refusal: the group ends `partial` with the exact
  committed effects, the gate is released, the refused attempt keeps its
  dedup key, and replay with the same logical ID repeats nothing. Let a
  group revoke a scheduled retry, then have the first teardown definitively
  refuse with zero runs removed: it still ends `partial`, the gate is
  released, and replay neither repeats the revocation nor restores the
  pre-cancellation projection. A one-row filtered delete that stops a
  Running groupless run and then hits a definitive teardown refusal also
  ends `partial` with zero rows removed. A versioned unscoped reset that
  stops or revokes first and then has its first teardown refused ends in an
  immutable zero-row `partial`: no row or restorable work disappears,
  replay repeats nothing, and refused rows keep their dedup keys.
  On two PostgreSQL connections, pause a task create after it takes the
  workspace counter and before commit: a competing membership change in
  that workspace blocks, and a board read through both snapshot endpoints
  sees neither change and a watermark below both. Release the first
  writer: both commit in counter order, their frames carry numbers above
  that watermark and apply, and the next snapshot covers both. Abort the
  first writer instead: the competitor proceeds and no committed change is
  hidden. A move bumps both workspaces in stable order without deadlock.
  For the `filtered` timeline preview, load a recent attempt of a group
  beyond the group-page cap whose older attempt is beyond the run-page cap:
  the group is skipped, no request names it, and its unseen task survives.
  Filter Running with a projected Triggered row, a Task Created row and a
  Succeeded control: preview and dispatcher agree that only the first two
  match, and a changed row version still rejects before any effect.

## Verification

```bash
(cd apps/backend && go test ./internal/automation/ ./internal/github ./internal/orchestrator/messagequeue -run 'PruneRunHistory|ListPrunableRuns|RunHistoryPruner|RunRecorded|AutomationRetention' -race -count=1)
(cd apps/backend && KANDEV_TEST_POSTGRES_DSN="${KANDEV_TEST_POSTGRES_DSN:?set a test DSN}" go test ./internal/automation/ ./internal/github ./internal/task/repository/sqlite ./internal/office/repository/sqlite ./internal/analytics/repository/sqlite ./internal/terminal/repository ./internal/backendapp ./internal/system/storage ./internal/system/storage/workspaces -run 'PruneRunHistory|ListPrunableRuns|AutomationRetention' -count=1)
(cd apps/backend && go test ./internal/task/repository/sqlite ./internal/task/service ./internal/office/repository/sqlite ./internal/analytics/repository/sqlite ./internal/canvas ./internal/backendapp -run 'AutomationRetention' -race -count=1)
(cd apps/backend && go test ./internal/agent/handlers ./internal/agent/runtime/lifecycle ./internal/agentctl/server/api ./internal/agentctl/server/process ./internal/gateway/websocket ./internal/orgunit ./internal/orchestrator ./internal/worktree ./internal/task/changes ./internal/system/storage ./internal/system/storage/workspaces -run 'AutomationRetention' -race -count=1)
(cd apps/backend && go test ./internal/gateway/websocket/ -run 'AutomationRunsPruned' -race -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
```

Native gate: add `AutomationRetention` runs for `./internal/worktree`,
`./internal/system/storage` and `./internal/system/storage/workspaces` to the native Windows suite in
`.github/workflows/backend-tests.yml` and to a macOS job (for example next
to `.github/workflows/pty-compatibility.yml`). Each host covers a clean
success, a replacement, a foreign reparse point or mount, and a crash
between rename and checkpoint. Record native results here before Task 04
documents support. Workflow edits need the user's confirmation before they
are committed.

## Files likely touched

- `apps/backend/internal/automation/run_history_limit.go` (new)
- `apps/backend/internal/automation/run_history_limit_test.go`
- `apps/backend/internal/automation/service.go`
- `apps/backend/internal/automation/provider.go`
- `apps/backend/internal/automation/run_recorded.go`
- `apps/backend/internal/github/webhook_service.go`, the automation subscriber,
  managed input host admission and their paired transport/lifecycle tests
- `apps/backend/internal/automation/store.go`, `retry_admission.go`,
  `retry_lifecycle.go`, `plugin_webhook_worker.go`, and continuation/binding
  writers identified in the transaction inventory
- `apps/backend/internal/automation/store_pr_observations.go`,
  `mcp_selection.go`, and paired tests for allocation and authority
- `apps/backend/internal/task/service/handoff_cascade.go`,
  `resource_cleanup_jobs.go`, and paired service tests
- `apps/backend/internal/task/repository/sqlite/task.go`,
  `task_cleanup_barrier.go`, `managed_deletion_session.go`, admission and
  resource cleanup writers and their paired tests
- `apps/backend/internal/office/repository/sqlite/blockers.go` and paired tests
- `apps/backend/internal/analytics/repository/sqlite/usage_history_preservation.go`,
  `usage_history_lifecycle.go`, migrations and paired tests
- `apps/backend/internal/canvas/repository.go` and task-scoped create/install
  admission; place the PostgreSQL integration test in `internal/backendapp`
- `apps/backend/internal/backendapp/turn_adapters.go`
- Task/environment shell setup in `apps/backend/internal/agent/handlers/shell_handlers.go`,
  terminal service and renderer-independent shell admission paths and tests
- SSH task-directory materialization and stop/reclaim in
  `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_operations.go`,
  `executor_ssh.go`, `executor_ssh_reclaim.go`, and paired tests
- `apps/backend/internal/orchestrator/event_handlers_automation.go`,
  `apps/backend/internal/worktree/manager_cleanup.go`, and paired legacy sweep tests
- `apps/backend/internal/events/types.go`
- `apps/backend/pkg/websocket/actions.go`
- `apps/backend/internal/gateway/websocket/automation_notifications.go`
- `apps/backend/internal/gateway/websocket/automation_notifications_test.go`
- `apps/backend/internal/gateway/websocket/system_notifications.go`

## Dependencies

Task 01.

## Risks

- Use independent PostgreSQL connections and the real retry identity trigger.
  Race session/turn admission against pruning in both acquisition orders:
  pruning must not abort foreground admission or wait while holding the
  automation row. Verify lease takeover cannot activate stale cleanup.
- Do not substitute `DeleteTaskWithLifecycle` success for proof of cleanup:
  teardown follows the durable task/run commit, including after restart.
- Deleting a visible task emits the normal task-deleted events; an open task
  view of that task closes.

## Parallelism

`parallel-safe` with Task 03: backend-only files.

## Inputs

- System design: Trigger and worker, Candidate traversal and final admission,
  Preserve admission evidence, Events, and the companion task cleanup design.
- Patterns: `openRunPredicateSQL`, `lockRetryAutomation`,
  `taskCleanupBarrierLocked`, `deleteTaskWithVacatedStep`,
  `reconcilePreparedTaskResourceCleanupJobs`, `subscribeAutomationRunCreated`.

## Results

Pending.
