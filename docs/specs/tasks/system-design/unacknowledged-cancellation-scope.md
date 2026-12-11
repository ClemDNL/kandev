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

The first delivery qualifies `RuntimeStandalone` only (executor types local, local_pc, worktree and mock_remote). It is the only runtime with an installation-owned proof store and a controller locator (see the stop design, "Peer survival and first contact"). Docker, Kubernetes, SSH, Sprites and plugin runtimes keep the existing cancel and local escalation unchanged: they never allocate an intent, pin or exact stop, and no runtime-specific storage is implied. The requirement states this outcome. Qualification is decided at admission from the executor runtime. On a qualified runtime, an unavailable or unwritable proof store is a typed admission failure before any intent; the cancellation then uses the legacy cancel and escalation, so nothing regresses.

## Older peers

An ACP v1 peer that does not negotiate exact cancellation keeps the existing legacy `agent.cancel`, local waiter and escalation behavior unchanged, with no intent. It is not made worse than before this work, and the incident remains possible against it. A surviving older controller is not refused adoption for lacking the capability. This replaces any rule that a legacy peer receives no cancel.

## Downgrade guard

An older backend cannot enforce an intent it does not know. Rollback is therefore blocked while an intent or pin-finalization obligation exists:

- Shipped releases have no store-version refusal (migrations are idempotent named statements; the recorded version is informational). A precursor work order (WO-00) therefore adds a durable refusal marker (a `kandev_meta` key) that startup checks and refuses on. The marker is written only while an intent or pin-finalization obligation exists and cleared on finalization, so supported rollback stays available otherwise. WO-00 ships in a release before WO-01 and WO-02 enable intent allocation; that release gate is a plan dependency. Until the gate is in the baseline, a downgrade to an earlier release is unprotected beyond the agentctl refusal and the public documentation, which is the stated residual risk.
- Independently of the backend, agentctl refuses reclaim, shutdown and destructive control calls for a pinned instance from a backend that has not negotiated the capability, so an old backend cannot erase retained proof.
- Public documentation states that cancellations must settle before downgrading.

## Projection revisions

Every change to the cancellation tuple, including the retryable bit and epoch rebasing, increments the revision. Retryable becomes true when settlement fails after early idle or recovery is pending; false when settlement, supersession or finalization completes. The client accepts only a higher revision; an equal revision must carry an identical tuple. A stale REST or hydration response at the same revision cannot re-enable or hide Cancel.

## Cancellation sources

Every source reaching `cancelAgentExecution` qualifies: the composer, Send now, clarification and peer interrupts, workflow context reset, the step-completion watchdog, coordinator turns, the plugin exact `CancelTurn` (`CancelAgentIfTarget`) and the retained-runtime retry and provider-interruption continuation cancels. Continuation cancels carry `completionEligible=false` and settle silently. Their in-memory continuation entries are not resurrected after restart; existing failure recovery re-arms them from durable state. Persist the effective eligibility and explicit-effect obligation, not only the source kind: a composer cancel re-owned as a confirmed continuation is silent, while the plugin `CancelTurn` is explicit and keeps its status message and workflow evaluation. Recovery reproduces the persisted eligibility.

## Journal state before exit proof

On the unacknowledged and `write_broken` paths, the escalation helper must not call `CancelDeliverySubmission` and must not set the reusable execution marker (`cancelEscalatedPromptGeneration`) that lets a stream disconnect keep the execution. The submission stays live or `interrupted_unknown` until exact reap, then settles as the stop design's delivery table requires. Acknowledged and plain-escalated cancellations keep today's behavior.

## Stream disconnect during quarantine

Without the reusable `cancelEscalatedPromptGeneration` marker, a disconnect of the quarantined generation would take the generic failure path. Add `handleStreamDisconnectWithAttempt` and `publishStreamDisconnectError` to the fenced paths: while pending or quarantined, persist ordered journal frames but defer failure projection to the exact owner. The disconnect neither fails the session nor publishes `AgentFailed`, and keeps the submission for exact settlement.

## Deletion, archive and reset outcome

A refused session, task, workspace, archive or reset operation returns a typed `cancellation_in_progress` conflict through the existing error response, with no new UI control. The escape is the authorized session Stop, which supersedes the intent and releases the guard. If exit proof can never be obtained, Stop supersession still proceeds and states that process exit is unverified. In the pin-finalization-only state, Stop's teardown first finalizes the pin through the release handshake; if the authorized Stop removes the controller first, the supersession record retires the obligation.

## Exact stop disposition

`stop-exact` marks the captured process generation as an intentional stop before signalling, so its exit publishes no process-exit error, `AgentFailed` or failure remediation.

## Test mechanisms

E2E-only knobs live in the `e2eTuning` block of `profiles.yaml` and reach the backend through the existing environment path, never in dev or prod: a settlement-hold file barrier, a post-idle settlement failure injector, and a mock-agent PID file. They are listed in the plan inventory.
