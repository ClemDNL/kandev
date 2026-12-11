---
status: current
system: tasks
requirements:
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002
updated: 2026-12-11
---

# Exact agent stop: qualification, compatibility and recovery boundaries

This design completes the [exact agent stop design](unacknowledged-cancellation-stop.md). It owns which runtimes and peers qualify, what everything else does, the downgrade guard, and the remaining source, projection and settlement rules. The [decision record](../../../decisions/2026-12-08-unacknowledged-cancel-stops-agent.md) explains the trade-off.

## Qualified runtimes and unqualified fallback

The first delivery qualifies a launch only when its resolved `execution.RuntimeName` is `RuntimeStandalone` (executor types local, local_pc, worktree, mock_remote and the empty default-local type, resolved as `manager_executor.go` does through `getExecutorBackend`) **and** the launch has launch-time process containment (below). Linux with a delegated cgroup v2 is the only containment in this delivery; macOS and Windows, and Linux without cgroup delegation, are unqualified and keep legacy cancel. Every other runtime, including `remote_docker` and unknown, is unqualified. It is the only runtime with an installation-owned proof store and a controller locator (see the stop design, "Peer survival and first contact"). Docker, Kubernetes, SSH, Sprites and plugin runtimes keep the existing cancel and local escalation unchanged: they never allocate an intent, pin or exact stop, and no runtime-specific storage is implied. The requirement states this outcome. Qualification is decided at admission from the executor runtime. On a qualified runtime, an unavailable or unwritable proof store is a typed admission failure before any intent; the cancellation then uses the legacy cancel and escalation, so nothing regresses.

## Older peers

An ACP v1 peer that does not negotiate exact cancellation keeps the existing legacy `agent.cancel`, local waiter and escalation behavior unchanged, with no intent. It is not made worse than before this work, and the incident remains possible against it. A surviving older controller is not refused adoption for lacking the capability. This replaces any rule that a legacy peer receives no cancel.

## Runtime toggle

A runtime feature flag (staged per `/runtime-feature-flags`) is consulted only at capability negotiation and stream admission. When off, new bindings and streams negotiate legacy (no intent, no proof-required policy), while existing protected streams and intents drain under their own rules. It is the first mitigation before any downgrade or override, and defaults on.

## Delivery coupling

WO-01 and WO-02 land in one merge. agentctl advertises the exact-cancel capability only when both the exact cancel action and `stop-exact` exist **and** only for a process generation spawned into a verified containment leaf. That attribute is part of the authenticated adapter binding. Admission requires a standalone runtime and a contained binding, so an uncontained launch, even on a capable agentctl, allocates no intent and a partial build never quarantines a session.

## Downgrade guard

An older backend cannot enforce an intent it does not know. Rollback is therefore blocked while an intent or pin-finalization obligation exists:

- Shipped releases have no store-version refusal (migrations are idempotent named statements; the recorded version is informational). A precursor work order (WO-00) therefore adds a durable refusal marker (a `kandev_meta` key) that startup checks and refuses on. The marker value is a required enforcement level. A binary refuses when its supported level is lower; WO-00 itself supports level 0, so it refuses level 1 and later formats can raise it. Set and clear are computed transactionally from the global existence of any intent, pin-finalization obligation or admitted protected (proof-required) stream not yet finally sealed and retired in SQL, never per session. Admission sets it and a SQL final-seal/retirement record (a retired stream state in the keyed protected-stream table, added to the plan inventory) clears it; per-event cursor and ACK transactions neither set nor clear it. A sealed, fully released stream does not count. Factory reset clears the marker only together with the intent store. Supported rollback stays available when none exist; before downgrading, operators stop agents and let delivery drain, as the public docs state. The marker is maintained only in intent/obligation CAS, stream admission and final seal/release transactions, never in per-event cursor or ACK transactions. It is also recomputed from the global predicate at startup after recovery and in every transaction that retires, purges or deletes a protected stream or obligation (session deletion retirement jobs, the retirement and orphan workers, maintenance retention), so a stale marker clears. WO-00 owns the level constant, reader and refusal, checked by one shared helper called from persistence provide (inside `provideSQLite` (and `providePostgres`) right after `ensureMetaTable`), `maintenance.Run` after opening its connection and before `createVerifiedBackup` (dry run included) and `inventoryrepair`'s shared `runRepair` (covering `Apply` and `Rollback`); it runs before stale-staging sweeps, the version-mismatch snapshot, backup pruning, migrations and launcher work, so a refused boot leaves `backups/` byte-identical. The writer and predicate belong to WO-01 and WO-02. WO-00 ships in a published release before WO-01 and WO-02 merge, and a stable release containing WO-00 must precede any stable release containing WO-01 or WO-02 (a nightly alone protects only nightly users); this is a release-checklist item and plan dependency. Until the gate is in the baseline, a downgrade to an earlier release is unprotected beyond the agentctl refusal and the public documentation, which is the stated residual risk.
- Independently of the backend, agentctl refuses reclaim, shutdown and destructive control calls for a pinned instance from a backend that has not negotiated the capability, so an old backend cannot erase retained proof.
- An operator override, a driver-agnostic `kandev maintenance accept-downgrade` entry point that does not go through `maintenance.Run` (so it also works on PostgreSQL) and is explicitly exempt from the refusal, under the ownership lock and, on PostgreSQL, a database-scoped advisory lock that every running backend also holds (so it cannot clear the marker under another backend), records the forfeited intents and streams and clears the marker so a broken release can be rolled back. The newer binary records exact forfeits; a WO-00 binary records a generic summary; agentctl peer refusals remain.
- Public documentation states that agents must be stopped and delivery drained before downgrading.

## Process containment

Agent tools may start detached children (for example omp's bash tool uses `setsid`) and may fork while being enumerated, so group proof and a `/proc` walk are not exit proof. Containment is established at launch: agentctl creates a per-agent leaf in its delegated cgroup v2 subtree before exec and places the agent and every ACP `terminal/create` command in it. Stop-exact writes `cgroup.kill` (kernel 5.14 or later; otherwise `cgroup.freeze` then per-member SIGKILL until empty), and exit proof is `cgroup.events` reporting `populated 0`, after which the leaf is removed. Independent workspace and user terminals are not in the leaf. Source of the subtree: agentctl probes its own cgroup from `/proc/self/cgroup`, the cgroup2 mount, delegation evidence readable by the service user (the D-Bus `Delegate` property of the unit owning that cgroup), writable `cgroup.procs`, and a spawn smoke test with `SysProcAttr.UseCgroupFD`; any failure means unqualified. No cgroup controllers are enabled: only the core `cgroup.kill`, `cgroup.freeze` and `cgroup.events` files are used. `renderSystemdUnit` emits `Delegate=yes` through normal install and update regeneration (systemd forbids sub-cgroups otherwise). Terminal and npx runs under a logind session scope, the official container (read-only cgroupfs) and unrenewed units are unqualified unless the probe passes; the requirement and public docs say so. There is one leaf per process generation; its cgroup ID is bound into the receipt. On a non-exact exit (ordinary exit, generic stop, restart) remove the leaf when empty, otherwise retain it and report it. The leaf path and cgroup ID persist with the intent. After a controller exit, a launcher-provisioned controller adopts an orphaned leaf only when the installation, delegated root and cgroup ID all match, kills it and settles with a typed leaf receipt distinct from the old controller's; it also sweeps and reports orphaned leaves at startup. A launch where cgroup creation or placement fails, an adopted agent started without a leaf, or any launch through a profile command-prefix `LaunchWrapper` (a wrapper that hands off to a daemon runs the agent in another cgroup) is unqualified and keeps legacy cancel; whole-tree ownership is never assumed. Processes started outside the leaf, for example by an already-running daemon, are not owned, and the public docs say so. WO-03 adds an `/e2e:ignore-cancel` variant whose tool double-forks a `setsid` child, and WO-02 a fork-loop test racing the kill.

## Test containment seam

Unit and integration tests inject a fake leaf (kill, populated, cgroup ID) behind the same probe and binding interface. E2E runs shipped binaries, so a fake leaf is a runtime switch in `profiles.yaml` `e2eTuning` (empty in dev and prod; honored only when `DetectEnvironment()` is `EnvE2E` in both backend and agentctl, which re-checks the signal it receives; a test sets it under prod and dev environments and expects an unqualified launch). It must still kill and prove exit of the captured mock process tree by PID-file process-group kill plus liveness check. Only `TestCgroupProbe`, `TestExactAgentStopCgroupForkRace` and the setsid E2E variant need a real delegated cgroup. A real-cgroup test binary is built as the user and run inside `sudo systemd-run --scope -p Delegate=yes --uid=$(id -u) --gid=$(id -g)`. The main desktop and phone specs run against the fake-leaf E2E profile and assert exit of the captured mock process; the delegated job runs the setsid variant. Without a seam or delegation, the legacy path is asserted explicitly and the incident remains possible there.

## Survival-off recovery

Survival is off by default, so the controller and agents die with the backend and agentctl's own `instance.Manager.Shutdown` runs `StopInstance` on every instance. For a generation bound to a pin or intent, `Shutdown`, generic stop and stop-exact instead `cgroup.kill`, observe `populated 0`, and write a typed leaf-exit receipt to the installation-owned control-state store **before** removing the leaf: installation, delegated root path and ID, leaf cgroup ID, process generation, operation/sequence, owner controller identity (pid and start time) and the kernel boot ID (`/proc/sys/kernel/random/boot_id`), which the intent and leaf record also carry. A changed boot ID is exit proof for a leaf-bound generation (a reboot kills every member); an empty leaf counts only when its boot ID matches. If the write fails the leaf is retained and the stop reports failure. Recovery accepts that receipt, or a still-present empty leaf with a matching ID, as exit proof. This store is what "retain proof" means for qualification.

Each persisted leaf names its owning controller. A leaf is orphaned only after verified death of that owner; the startup sweep writes the typed receipt (new-controller identity) before removing any leaf with a persisted binding, removes other empty leaves only, and kills a leaf only when it is intent-bound and its owner is verified dead. The binding lives in the leaf record agentctl can read. Backend intent recovery re-runs once the old owner is verified dead, so an intent found retryable during the old controller's shutdown window recovers without a user retry. A survival-off launch never adopts a pinned survivor: toggling survival from on to off contacts a pinned survivor for exact recovery only, otherwise recovery fails closed. With survival on, agentctl's unowned-shutdown latch follows the pinned-instance rules for hosted pins; with survival off, the parent-death shutdown is the leaf-receipt path above, never passive reclamation and never a refusal.

Leaf-receipt settlement depends on the phase:

| Phase | Settlement |
| --- | --- |
| Unarmed draft | Abandon: no status, workflow or success; existing crash recovery follows |
| Armed or pending, no committed timeout | The stop design's causal settlement after reap (the causal row settles as cancelled; unrelated unknown history stays). Session `WAITING_FOR_INPUT`, captured turn closed, and the status message and explicit workflow evaluation run once per the persisted eligibility, as for a committed timeout |
| Committed timeout, stopped, not retired | Normal exact settlement and retirement |
| Settled, unretired | Retire only |

Delivery for a dead controller settles through the receipt as in the stop design's table row for exact reap.

## ACP SDK cancellation producers

The forked ACP SDK (`kdlbs/acp-go-sdk`, `go.mod` replace) writes cancellations itself: `ClientSideConnection.Prompt` sends a deadline-free `session/cancel` when its context ends, and `waitForResponse` queues an async `$/cancel_request` and drops the pending entry. The fork gains a per-connection option that suppresses both and routes any cancellation through the arbiter, retains pending entries until exact retirement, and exposes a reader-level terminal observation hook so cohort acknowledgement still sees provider evidence after the SDK wait is abandoned. The seam that pins RPC IDs is a wrapper writer that parses outbound frames at the `peerInput` writer (`server/acp/connection.go` is only the constructor); the fork's `sendMessage` is the frame writer. WO-01 includes the fork bump and asserts zero SDK-originated `session/cancel` and `$/cancel_request` frames on the wire.

## Background work

The leaf also holds background workloads (dev servers, watchers, shells) from earlier turns, so exact stop ends them too, from any source (AC-002.10), not only a user Stop. The accepted cost is that a slow but compliant agent that misses the 3-second grace loses its background work; the grace is unchanged and the ADR weighs this. After a stop their background-work projection is reconciled as terminated or unknown (AC-AGENTS-BACKGROUND-WORK-002.3 semantics), never left live, and the public docs and ADR say so.

## Obligation storage

Intents and pin-finalization obligations live only in a keyed table (installation, controller, instance, manager/process, operation/sequence), independent of the current `executors_running` owner, created by an additive migration; conditional CAS runs on that table and `executors_running` carries no intent metadata. `models.RowMustBePreserved` stays a pure predicate and takes an explicit `hasCancellationObligation` input from a repository-level query, so every delete path consults the table. Successor upserts preserve every entry. A new intent for a session with an outstanding obligation is a separate entry; admission does not wait for the previous finalization.

## Projection revisions

Every change to the cancellation tuple, including the retryable bit and epoch rebasing, increments the revision. Retryable becomes true when settlement fails after early idle or recovery is pending; false when settlement, supersession or finalization completes. Within one backend epoch the client accepts only a higher revision; an equal revision must carry an identical tuple. The authoritative new-epoch snapshot may replace it at a lower revision. A stale REST or hydration response at the same revision cannot re-enable or hide Cancel.

## Unacknowledged outcome sentinel

`lifecycle.ErrCancelNotAcknowledged` (re-exported from `internal/agent/runtime/errors.go`; `executor.IsCancelNotAcknowledgedError` tests it) means the exact outcome was a committed peer timeout or a fenced `write_broken`, so exact stop is required. It is distinct from the transport `ErrTurnCancelNotAcknowledged` and is returned joined with `ErrCancelEscalated`, so existing escalation checks still match.

## Cancellation sources

Every source reaching `cancelAgentExecution` qualifies: the composer, Send now, clarification and peer interrupts, workflow context reset, the step-completion watchdog, coordinator turns, the plugin exact `CancelTurn` (`CancelAgentIfTarget`) and the retained-runtime retry and provider-interruption continuation cancels. Continuation cancels carry `completionEligible=false` and settle silently. Their in-memory continuation entries are not resurrected after restart; existing failure recovery re-arms them from durable state. Persist the effective eligibility and explicit-effect obligation, not only the source kind: a composer cancel re-owned as a confirmed continuation is silent, while the plugin `CancelTurn` is explicit and keeps its status message and workflow evaluation. Recovery reproduces the persisted eligibility.

## Journal state before exit proof

On the unacknowledged and `write_broken` paths, the escalation helper must not call `CancelDeliverySubmission` and must not set the reusable execution marker (`cancelEscalatedPromptGeneration`) that lets a stream disconnect keep the execution. The submission stays live or `interrupted_unknown` until exact reap, then settles as the stop design's delivery table requires. Acknowledged and plain-escalated cancellations keep today's behavior.

## Stream disconnect during quarantine

Without the reusable `cancelEscalatedPromptGeneration` marker, a disconnect of the quarantined generation would take the generic failure path. Key the fence on execution quarantine or a pending intent, not on one generation. Fence `handleStreamDisconnectWithAttempt` and `publishStreamDisconnectErrorWithAttempt`, including generation-0 uncertain failure and the `Failed` status fallback, the numbered branch's turn-change finish and completion, and the other callers (workspace rebind and runtime replacement). Persist ordered journal frames but defer failure projection to the exact owner. The disconnect neither fails the session nor publishes `AgentFailed`, and keeps the submission for exact settlement.

## Other stop and restart entry points

While an intent or pin-finalization obligation is unfinished, these return `cancellation_in_progress`: workspace rebind (`RebindWorkspaceForSession`), user context reset (`Service.ResetAgentContext`, before its STARTING write), `RestartAgentProcess` and any model-switch restart. Supersession is keyed on a typed, non-wire `StopAuthority` minted only in the user transport handlers (`orchestrator.stop` and `session.stop` in `orchestrator/handlers/handlers.go`), passed explicitly and recorded in the durable Stop admission write; `Service.StopSession` and `StopTask` are non-superseding by default, never on the free-form reason string (WS clients choose it). A missing or internal authority refuses or defers. Archive and delete (`task archived`, `task deleted`), executor-policy drain, transient retry relaunch, dynamic route fallback, copilot grant recovery, coordinator MCP stop, plugin exact stop, failure cleanup, startup missing-session cleanup and workflow profile lifecycle carry a non-superseding authority, and deletion admission refuses before `StopSession` is reached. The external management `StopSession` is never a mint point and is non-superseding. The test iterates the authority values and every in-tree caller of `StopAgentWithReason`, `StopSession`, `StopSessionSynchronously`, `StopTask`, `StopTaskForCoordinator`, `CancelTaskExecutionSynchronously`, `executionStopper.StopExecution` and config chat restart. The repository delete path and `models.RowMustBePreserved` also refuse `executors_running` row deletion while an intent or obligation exists, except for authorized supersession.

The workflow-reset continuation through `resetAgentContextWithError` is owned by cancellation settlement and is exempt.

## Shutdown and reserved reasons

Backend shutdown carries a typed, non-wire shutdown authority minted only by `StopAllAgents` and the shutdown coordinator; the pinned-peer fence and detach key on it, never on the string `backend shutdown`. The WS and REST stop boundaries reject or normalize reserved reason strings ("backend shutdown", the recoverable-agent-failure reason), and `TestExactAgentStopAuthorityDispositions` covers a client sending them. The web Restart action's Stop leg is a user Stop and supersedes the cancellation (killing the leaf) before its launch leg; a handler test covers it.

## Stop caller dispositions

The caller inventory is built mechanically: `TestExactAgentStopAuthorityDispositions` greps every call site of `StopAgentWithReason`, `StopSession`, `StopSessionSynchronously`, `StopTask`, `CancelTaskExecutionSynchronously`, `executionStopper.StopExecution` and the runtime facade `Stop`, and fails on any site without a classification. All of these defer or refuse while an intent or obligation is unfinished (none supersede): prompt-readiness recovery (`stopPromptUnreadyExecution`, the 30-second kill path, so readiness recovery waits and never substitutes a broader stop); cancelled resume-startup cleanup (`resume_attempt.go`, `task_operations.go` cancelled resume); session removal quiesce (refused through deletion admission); executor bootstrap-failure and profile-changed stops (`executor_execute.go`); `stopRuntimeForStartupCleanup`; the office run-session launcher through the runtime facade (deferred, keeping its settlement-unconfirmed capacity row); and `CancelTaskExecutionSynchronously` (handoff cascade). Only the user `orchestrator.stop` and `session.stop` handlers supersede.

## Deletion, archive and reset outcome

A refused session, task, workspace, archive or reset operation returns a typed `cancellation_in_progress` conflict through the existing error response, with no new UI control. The escape is the authorized session Stop, which supersedes the intent and releases the guard. If exit proof can never be obtained, Stop supersession still proceeds and states that process exit is unverified. In the pin-finalization-only state, Stop's teardown first finalizes the pin through the release handshake; if the authorized Stop removes the controller first, the supersession record retires the obligation.

## Exact stop disposition

`stop-exact` marks the captured process generation as an intentional stop before signalling, so its exit publishes no process-exit error, `AgentFailed` or failure remediation.

## Test mechanisms

E2E-only knobs live in the `e2eTuning` block of `profiles.yaml` and reach the backend through the existing environment path, never in dev or prod: a fake-leaf switch, a settlement-hold file barrier, a post-idle settlement failure injector, and a mock-agent PID file. The fake-leaf switch is global under `EnvE2E`, so the whole suite runs qualified (every standalone stream is proof-required, as in production) and every stop-path re-run asserts the captured process exited, so a silent fallback to legacy cancel fails. The hold and the injector are inert unless armed per test by a file or session-ID marker, and the PID file path is scoped to the session. They are listed in the plan inventory.
