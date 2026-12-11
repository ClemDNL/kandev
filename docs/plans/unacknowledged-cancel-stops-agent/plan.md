---
created: 2026-12-08
status: in_progress
requirements:
  - REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002
  - REQ-UI-CANCEL-TURN-PROGRESS-001
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-004
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-005
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-007
system_design:
  - ../../specs/tasks/system-design/workflow-cancelled-turn-completion.md
  - ../../specs/tasks/system-design/unacknowledged-cancellation-stop.md
  - ../../specs/tasks/system-design/unacknowledged-cancellation-scope.md
  - ../../specs/tasks/system-design/unacknowledged-cancellation-fences.md
  - ../../specs/ui/system-design/cancel-turn-progress.md
  - ../../specs/platform/system-design/proof-required-journal-release.md
legacy_specs: []
---

# Fix plan: Unacknowledged cancellation stops the agent

## Overview

A user stopped an `omp acp` turn, Kandev showed it as stopped, and five seconds
later the session returned to running on its own. The agent had ignored
`session/cancel`. Kandev released its own prompt bookkeeping but left the
process running, then treated the agent's continuing output as a new
agent-started turn. On qualified launches (standalone with verified containment) this package
stops the agent process when a cancellation is not acknowledged. It keeps the session resumable and prevents the abandoned
turn's output from reviving the session.

The user chose this policy over two alternatives: stop only on evidence of
continued activity, and never stop. The
[decision record](../../decisions/2026-12-08-unacknowledged-cancel-stops-agent.md)
captures that choice.

## Ownership and requirement conformance

Tasks own turn cancellation, prompt admission, and cancellation settlement, per
the [cancelled-turn design](../../specs/tasks/system-design/workflow-cancelled-turn-completion.md).
The intended behavior was missing from requirements. Criterion 001.1 says that
a cancelled turn stops, but the failure modes allowed escalation to reconcile
locally without stopping a working agent. This package adds
REQ-TASKS-WORKFLOW-CANCELLED-TURN-COMPLETION-002 (criteria 002.1 to 002.13) and
amends the escalation failure mode to reference it. The
[exact stop design](../../specs/tasks/system-design/unacknowledged-cancellation-stop.md)
extends the shared cancellation coordinator.

## Evidence and root cause

Task `f7dccba2-cc4c-4b68-8b65-01c2cebe7518`,
session `9352ffaf-bdcf-474b-80a3-dad9f04323e8`, execution `b5c9cf27-...`,
ACP session `01a255bd-...`. Times are local (UTC+1) on 2026-12-08.

| Time | Source | Event |
| --- | --- | --- |
| 14:29:00.099 | backend | User Stop: `cancelling agent turn` |
| 14:29:00.100 | agentctl | `cancelling session`; omp was streaming one long bash tool |
| 14:29:03.101 | agentctl | `in-flight session/prompt did not end after cancel; releasing prompt gate` (3s) |
| 14:29:03.110 | backend | `agent cancel not acknowledged; escalating immediately`; execution marked failed, then ready; task to `REVIEW` |
| 14:29:03.396 onward | normalized ACP | omp keeps emitting `tool_update in_progress` every ~0.6s, now with no `prompt_generation` |
| 14:29:08.463 | backend | `wakeup-driven turn detected; flipping execution back to Running` (`tool_update`) |
| 14:29:17.950 | agentctl | omp starts a new tool call and its permission request is auto-approved |
| 14:29:18.174 | backend | Task reconciled back to `IN_PROGRESS` |
| 14:29:24 and 14:29:36 | backend | User messages rejected: `agent is already running` |
| 14:29:36.267 | backend | Send now cancels again; agentctl acknowledges at once because no turn remains, and omp keeps running |
| 14:30:06.619 | backend | Prompt readiness times out after 30s; `stopping prompt-unready agent execution before resume` kills omp |
| 14:30:15.865 | backend | Resumed execution restores the ACP session; the queued message is delivered |

On 2026-12-07 at 15:51 to 15:55, execution `b26676f5-...` had the same
sequence. After the first unacknowledged cancel, Send now dispatched a new
prompt into the still-running omp turn. Across the retained agentctl logs,
omp-acp reached the unacknowledged path 13 times.

Root cause:

1. `cancelAgentExecution` (`lifecycle/manager_interaction.go`) handles
   `ErrTurnCancelNotAcknowledged` only with local escalation:
   `escalateStuckCancel` or `cancelDispatchOnlyPrompt` releases the prompt and
   marks the execution `Ready`. Nothing stops the process, though agentctl has
   already released its prompt gate.
2. Later frames from the abandoned turn carry prompt generation 0, so
   `recordActivity` (`lifecycle/manager_events.go`) does not recognize them as
   stale. It treats them as a wakeup-driven turn, sets `Running`, and publishes
   `agent.running`.

The smallest reliable reproductions are a lifecycle test with the agentctl test
server returning `ErrTurnCancelNotAcknowledged` followed by a generation-0
`tool_update in_progress`, and an orchestrator test whose mock cancellation
returns the joined not-acknowledged error.

## Scope

### In scope

- Authenticated peer cancellation, authoritative outcome and durable intent.
- Sticky admission/projection fences for the abandoned execution.
- Exact agent-only reap, bounded cancellation/settlement, and recovery of
  process and delivery evidence without workspace teardown.
- A mock-agent scenario that ignores `session/cancel`, plus desktop and phone
  E2E coverage.
- Re-running both real timeout cases and same-process acknowledgement guards,
  classified by their actual join and hold settings.
- Public documentation statements: stop outcome, downgrade drain, out-of-cgroup processes and per-install outcome.

### Out of scope

- Agent-side cancel compliance in omp or other providers.
- Changing the prompt-cancel join timeout, `cancelWaitTimeout`, or
  `cancelEscalationTimeout`.
- ACP v2/native no-RPC work, passthrough terminals and pre-send disconnected
  streams. Whole-session/task Stop behavior stays intact apart from durable
  arbitration when it supersedes an exact cancellation.
- Re-tagging arbitrary stale ACP output; exact ordered foreground-binding
  records are in scope.
- Stale output emitted by an agent right after native restore. This was seen
  once on 2026-12-07 at 15:55:04 with execution `765d3de0-...` and needs its
  own investigation if it recurs.
- New UI controls, copy or schemas beyond the inventory below; the one runtime toggle (scope design) is in the inventory.

### Persistence and contract inventory

| Contract or record | Owner | Migration / rollback |
| --- | --- | --- |
| `POST /api/v1/agent/stop-exact`, exact cancel and outcome WS actions | agentctl (WO-01/02) | Capability negotiated before intent; old peers and unqualified runtimes use legacy cancel with no intent |
| Typed cancellation intent and pin-finalization obligation (keyed table only; `executors_running` carries no intent; see the scope design) | task repository (WO-01/02) | A new keyed table via owner migration with SQLite and PostgreSQL coverage and upgrade fixture; rollback is blocked by the WO-00 marker while an intent or finalization exists |
| Stop supersession | state of the keyed obligation entry (WO-02) | Same migration, rollback and marker predicate as the intent |
| Evidence-only delivery effect kind and negotiated proof-required stream policy | durable delivery journal and SQL (WO-02) | Per the platform proof-required design; legacy peers never attach to protected streams |
| Installation-owned finalization and leaf-exit receipt store | backend/agentctl control state (WO-02) | Private control-state file with startup scan; an unavailable store on the qualified runtime fails admission before intent and uses legacy cancel |
| `cancellation_epoch`, `cancellation_retryable` projection fields, `snapshot`, `subscription_generation`, failure-marked and duplicate subscribe replies | orchestrator, gateway and web (WO-02/03) | Optional wire fields; old clients ignore them |
| systemd unit `Delegate=yes`, per-generation cgroup leaf and its ID in the receipt, delegated CI job | launcher, agentctl and CI (WO-02/03) | Unit regenerates on install and update; uncontained launches keep legacy cancel |
| Protected-stream record (drained state), set at admission and cleared by the SQL drained record; a sibling of the keyed obligation table created by the same migration, with an epoch column | task repository (WO-02) | Same migration; drives the marker predicate |
| Runtime toggle `features.exactAgentStop` / `KANDEV_FEATURES_EXACT_AGENT_STOP` for exact cancel and proof-required admission | runtime flags registry (WO-01) | Consulted at negotiation, admission and launch-time containment; off in prod and dev when merged, on in e2e (documented exception) |
| Agentctl authority token on process-mutating routes, `CONFLICT`/`cancellation_in_progress` mapping | agentctl API and WS/HTTP handlers (WO-02) | Older peers ignore the field and never pin; a binary without the field never pins |
| `exact_cancel_store_epoch` key and an epoch column on intent, obligation and stream rows; `--no-running-backends` CLI flag; drain authority | WO-00 (key, generic advance, flag), WO-02 (columns, checks, drain) | Older binaries ignore the key; the epoch is advanced by restore and `accept-downgrade` |
| Updater 409 `error_code: downgrade_blocked_by_active_agents` and its localized copy in every locale | `system/updates/handler.go`, `use-self-update.ts` (WO-02, WO-03) | New field on an existing error body; older clients show the raw message |
| `cancellation_in_progress` code-to-i18n mapping in every locale | web error path (WO-03) | New copy; older clients show raw text |
| Durable downgrade-refusal marker (`kandev_meta`) | startup (WO-00) | Value is a required enforcement level, set while any intent, obligation or protected stream that is live or not SQL-proven drained exists; refused at startup by releases containing WO-00; agentctl refuses destructive calls from non-negotiated backends |
| E2E-only fake-leaf, `realLeaf` (`KANDEV_E2E_REAL_LEAF`) and `forceUnqualified` (`KANDEV_E2E_FORCE_UNQUALIFIED`) switches, settlement hold, failure injector and mock PID file (each an `e2eTuning` env identity, names fixed in WO-03) | `profiles.yaml` `e2eTuning` (WO-03) | Test profile only; absent in dev and prod |

Persistence verification adds `go run ./cmd/sqlguard ./internal`,
`go test -race ./internal/persistence/storeconformance -count=1`, PostgreSQL
coverage with `KANDEV_TEST_POSTGRES_DSN`, and updates to `requiredstores`,
the `storeconformance` adapters and the explicit-tag upgrade fixture where
schema history changes.

## Technical approach

### Work order 01: Authoritative cancel outcome and quarantine

Reserve cancellation against final ordinary/steer dispatch. Bind the cancel
itself to the authenticated process and peer-admitted prompt, including
accepted-but-not-started work. Commit one peer timeout outcome before
abandoning its local SDK wait. Persist exact intent before the RPC and query
the same peer operation on loss. Fence new dispatch and stale terminal
projection without stopping journal persistence.

### Work order 02: Exact process stop and cancellation settlement

Use an exact authenticated agentctl route for bounded admission and process
reap, not generic workspace teardown. Receipt provenance, not generic
cleanup completion, controls settlement. Reconcile retained intent before
startup/reconnect adoption and confirm peer journal plus SQL disposition
after reap before unblocking the session. Carry bounded contexts through
outer waiters, and gate all queued lifecycle, raw-stream and retained-failure
projections. Resume into a fresh process in the retained environment.

### Work order 03: Ignore-cancel mock and E2E

Add `/e2e:ignore-cancel <marker>` to the mock agent. On desktop and phone,
verify the original process has exited at Stop settlement before sending a
follow-up. Check the old transcript watermark and confirm the follow-up is
answered in a fresh execution. Re-run the affected specs and update public docs.

## ASCII UI preview

**UI-01: Pending stop in the task chat composer.** Desktop and phone use
the same inline status and outcome; keep the existing phone bottom composer,
safe-area behavior, chat scroll owner and 44px minimum touch size. Desktop
retains the 28px control. No overlay or new navigation is introduced.

```text
Current:  WAITING_FOR_INPUT + pending  [Message input] [Send]
Revised:  WAITING_FOR_INPUT + pending  [Message input] [Cancelling (disabled)]
Settled:  WAITING_FOR_INPUT + settled  [Message input] [Send]
```

AC-002.7; the label describes the existing spinner, not new visible copy.
[Work order 03](task-03-ignore-cancel-e2e.md#ascii-ui-preview) covers the
real server checkpoint, reload, and disabled-control checks in both projects.

## Compatibility matrix

| Path | Before | After | Evidence |
| --- | --- | --- | --- |
| Acknowledged cancel | Process kept | Process kept | WO-01 acknowledged test; existing cancel specs |
| Acknowledged cancel, completion lost (10s timeout) | Local escalation | Unchanged | WO-01 timeout test |
| Unacknowledged cancel, Kandev prompt in flight | Local escalation; agent keeps running | Process stopped; session `WAITING_FOR_INPUT` | WO-01, WO-02, WO-03 |
| Unacknowledged cancel, dispatch-only prompt | Same as above | Same as above | WO-01 dispatch-only test |
| Unacknowledged cancel, dispatch-only, successor took ownership | `ErrPromptActivityNotOwned` | Unchanged; successor neither marked nor stopped | WO-01 ownership test |
| Native async turn without in-flight prompt RPC | Existing notification path | Unchanged; nil is not timeout evidence | WO-01 real adapter compatibility test |
| Disconnected stream before cancel | Local escalation | Unchanged | WO-01 disconnected test |
| Send now, peer, clarification | Shared seam | Silent: stop, then the existing resume path for the replacement prompt or queued dispatch, no status message | WO-02 silent-seam test; WO-03 cancel-hold reruns |
| Workflow context reset | Fails on any escalation | Stop, then the no-live-execution reset path; plain escalation still fails | WO-02 reset test; existing reset tests |
| Coordinator `CancelTurn`, step-completion watchdog | `ForPrompt` seam; escalation counts as confirmed | Stop, then confirmed | WO-02 ForPrompt-seam test |
| Stop failure or concurrent teardown in progress | Not applicable | Cancellation fails; no `agent.ready`; session stays `RUNNING`; flag kept; retry stops; prompts refused | WO-01 ready and retry tests; WO-02 failure and concurrent-owner tests |
| Backup restore and factory reset | Legacy quiesce, no predicate | Non-detaching drain of only protected-stream executions; base quiesce and detach for everything else | WO-02 restore/reset tests, flag off and on |
| Ordinary qualified (contained) standalone delivery, no cancellation | Cumulative ACK | Proof-required: release stops at unproven terminals; submissionless terminals write evidence | WO-02 delivery tests |
| Uncontained standalone launch (no delegation, wrapper, adopted, macOS, Windows) | Legacy cancel | Unchanged; no intent; the incident remains possible | WO-02 unqualified-containment test |
| Qualified standalone launch | Generic stop may affect the environment | Authenticated agent-only reap; retain environment and sibling processes | WO-02 real process, runtime seam and inventory tests |
| Docker, Kubernetes, SSH, Sprites, plugin runtimes | Existing escalation | Unchanged; no intent, pin or exact stop | WO-02 unqualified-runtime test |
| Old ACP v1 agentctl peer or unqualified runtime | Legacy cancel and local escalation | Unchanged: legacy cancel, no intent; the incident remains possible there but nothing regresses | WO-01 legacy WS guard, WO-02 unqualified-runtime test |
| ACP v2 and v2-to-v1 fallback | V2 settles foreground by notifications | V2 cancel unchanged; contained v2 streams are proof-required at admission (fences design); negotiate exact support on effective v1 adapter after verified fallback | WO-01 compatibility fixture |
| Unavailable peer after exact admission | No process exit proof | Refuse settlement without destructive fallback | WO-02 failed-stop test |
| Sent response lost / backend restart | Local gate release may look like acknowledgement or permit adoption | Exact peer outcome plus durable backend intent; no success or dispatch without proof | WO-01 WS and WO-02 retained-peer tests |
| Journal or SQL settlement fails after reap | Process cleanup cannot prove delivery | Keep intent and exact receipt, retry ordered settlement without replay | WO-02 real delivery test |
| Unwritten or overlapping written steer | Turn handoff can hide a live predecessor | Cancel the frozen wire cohort; one genuine RPC reply cannot settle the rest | WO-01 wire barrier, WO-02 durable steer tests |
| Foreground-idle handoff across logical turns | Prior ACP RPC may remain open | Same-session wire cohort, separate logical submission effects | WO-01 ACP barrier and WO-02 real delivery test |
| Healthy peer rotates before first send | Retry cannot distinguish unseen from unsent | Positive non-admission tombstone prevents delayed send and retires only losing cancel | WO-01 retained-peer test |
| Authorized session/task Stop removes peer | Narrow cancellation loses the receipt source | Durable Stop supersedes it and retains ordinary Stop outcome | WO-02 real endpoint removal and restart |
| User joins silent cancellation | Explicit effects live only in the joining callback | Durable obligation with exact source-entry effect and message receipts | WO-02 restart test |
| Passthrough (Ctrl-C) | Unchanged | Unchanged | Existing passthrough cancel tests |

## Design review

The [maintainer audit](https://github.com/kdlbs/kandev/issues/5784#issuecomment-7527012016)
approved the policy. Its five findings are folded into the system design and
the work orders above: `agent.ready` suppression, workflow reset quiescence,
ownership-conflict and error-join handling, the complete revival and admission
fence with a sticky flag, and token-scoped claim rollback with a detached
relock and `IsNotFound` classification. Of the suggested E2E re-runs,
`quick-chat-cancel-palette.spec.ts` already sets the 12s join timeout and stays
an acknowledged-path guard. `queue-admission-reliability.spec.ts` joins the
stop-path re-run list.

Round 1 (reviewed `f21bebe792`, zero consecutive clean reviews): revised
terminal inventory and real resume proof; replaced runtime-level force with
identity-bound process reap; separated cancel, stop and settlement contexts;
bound both cancellation seams to the captured execution/generation; fenced all
terminal forms and queued orchestration callbacks; reserved cancellation against
final dispatch/steer; scoped native async work by actual in-flight RPC evidence;
and required pre-follow-up process exit plus a message watermark in E2E.

Round 2 (reviewed `d34a73411f`, zero consecutive clean reviews): consolidated
peer acknowledgement, bound cancellation before adapter selection and handled
accepted-before-RPC admission, required exit receipt provenance, fenced raw
and retained terminal consumers, made quarantine recoverable across backend
restart, specified peer/SQL delivery settlement, and bounded admission/reap
and the outer reset waiter. E2E RED now targets the process still running
before follow-up.

Round 3 (reviewed `b92f7438f4`, zero consecutive clean reviews): defined the
ACP wire boundary and immutable RPC revision; made receipt exchange recover
across first-send and retirement gaps; distinguished causal abandonment,
unwritten and unrelated unknown delivery; fenced actual startup housekeeping
and delivery outbox; checkpointed source-specific turn, message and workflow
effects; bounded backend transport admission; and corrected the E2E matrix
and exact-process RED.

Round 4 (reviewed `13da663488`, zero consecutive clean reviews): defined
all-written-RPC acknowledgement through steer overlap; bound logical delivery
through handoff and synthetic journal streams; capped live/replayed cumulative
release; serialized every peer cancel writer; made explicit joins durable;
and negotiated old-peer refusal before intent allocation.

Round 5 (reviewed `4058705725`, zero consecutive clean reviews): defined
capacity-safe prefix release, durable whole-Stop supersession, authenticated
tombstones for never-admitted rotated targets, separate cross-generation
delivery ownership, and ACP v1 capability negotiation with v2 compatibility.

Round 6 (reviewed `47f790592b`, zero consecutive clean reviews): anchored
synthetic cancel to the backend-observed ordered revision; protected the
peer receipt with atomic idle-admission pins and an unarmed draft phase;
gated terminal ACK release before any cancellation reaches the peer; and
kept desktop/phone Cancelling visible until the authoritative settlement.

Round 7 (reviewed `cc8e1678c8`, zero consecutive clean reviews): preserved
pinned peers through graceful shutdown even with survival off; checkpointed
destination on-enter until the cancel fence clears; added authenticated
projection epochs for same-tab reconnect; and required exact retirement of
an armed but provably unsent prepare pin.

Round 8 (reviewed `e168ae2ed5`, zero consecutive clean reviews): preflight
launcher protection with survival off; split receipt tombstone from pin
finalization; reap agent-created ACP terminals; gate both `on_enter` lanes;
buffer same-socket progress before the snapshot; support idle retry; and
capture the cancelled turn's workspace endpoint before allowing a successor.

Round 9 (reviewed `3d8ac2e823`, zero consecutive clean reviews): retained ACP
process-tree ownership through kill/release; fenced deletion at service and
transaction boundaries; recovered synthetic bindings after live-only drops;
and made cancellation-owned workflow effects atomic with their move receipt.

Round 10 (reviewed `33dfa38090`, zero consecutive clean reviews): fenced
parent deletion and secret cleanup; defined ordinary submissionless terminal
proof and reverse-version stream admission; made a revoked partial/stalled
ACP wire authorize only exact stop; and aligned unsent-pin tests with the
two-stage tombstone and finalization protocol.

Round 11 (reviewed `7b7ed5a79e`, zero consecutive clean reviews): fenced
environment reset, archive and deferred cleanup; bounded even a stalled
cancel writer after a fully written prompt; made finalization proof survive
both instance reclaim and controller exit.

Round 12 (reviewed `ae34a659c3`, zero consecutive clean reviews): inventory, process-group terminals and the marked epoch snapshot.

Round 13 (reviewed `b600d810f5`, zero consecutive clean reviews): scoped exact stop to the standalone runtime, kept legacy cancel for older peers and unqualified runtimes, added a downgrade guard, revision-per-change, source coverage, deletion conflict outcome and verification coverage.

Round 14 (reviewed `63eed9a50b`, zero consecutive clean reviews): replaced the nonexistent version refusal with a precursor marker work order, split plugin and continuation sources by eligibility, fenced stream disconnect, resolved the missing-store rule, and fixed work-order ownership, verification and table gaps.

Round 15 (reviewed `1b31d54612`, zero consecutive clean reviews): coupled WO-01 and WO-02, listed every other stop and restart entry point, made the marker a level-based global guard, qualified by platform proof and resolved runtime, and fixed owners, names and contradictions.

Round 16 (reviewed `e3759083ac`, zero consecutive clean reviews): typed stop authority instead of reason strings, a narrower marker predicate, WO-00 refusal placement, keyed obligation storage, the reset refusal scope, the sentinel definition and stale references.

Round 17 (reviewed `5b80056c21`, zero consecutive clean reviews): descendant-tree capture for detached tool children, a single keyed obligation table, authority minted at the user handlers, a mutation-free refusal point, marker maintenance transactions and the stale UI data model.

Round 18 (reviewed `afcb21d26f`, zero consecutive clean reviews): replaced the racy descendant walk with launch-time cgroup v2 containment (other platforms unqualified), shared the downgrade check across offline writers, recomputed the marker on every retirement path, and fixed names and wording.

Round 19 (reviewed `2a6e60de4d`, zero consecutive clean reviews): made containment a per-binding admission attribute, defined the cgroup probe, `Delegate=yes`, deployment outcomes and a CI job, excluded wrapped launches, per-generation leaves, and aligned the requirement and ADR wording.

Round 20 (reviewed `871c04c9b4`, zero consecutive clean reviews): test containment seam and CI job shape, a user-readable delegation probe, orphaned-leaf adoption, a qualified-launch scope for the criteria, and plan inventory alignment.

Round 21 (reviewed `d9fbf7cc0a`, zero consecutive clean reviews): survival-off shutdown now recovers through the persisted leaf instead of a surviving peer, the fake-leaf switch is inventoried and prod-inert, stable-release gating, WO-00 scope, runnable real-cgroup commands, traceability, and superseding Stop kills the leaf.

Round 22 (reviewed `2af4aebc5c`, zero consecutive clean reviews): durable leaf-exit receipts for survival-off recovery, a phase settlement table, a downgrade override, owner-death rules, an e2e-environment-only fake leaf, and the REQ-001 text restored.

Round 23 (reviewed `d4feb39797`, zero consecutive clean reviews): one survival-off shutdown rule, boot-ID bound exit proof, a receipt-before-removal sweep, a driver-agnostic downgrade override, factory reset coverage, verification selectors and the armed-phase outcome.

Round 24 (reviewed `350b5d36e9`, zero consecutive clean reviews): ACP SDK fork cancellation producers and the RPC-ID seam, background-work consequence, a global e2e fake leaf with exit assertions, and unpinned generic stop unchanged.

Round 25 (reviewed `d52a6a47b6`, zero consecutive clean reviews): typed shutdown authority, the synthetic wakeup quarantine branch, a SQL-computable marker predicate, a background-work criterion and weighed ADR cost, E2E delivery coverage on both profiles, UI Restart, traceability and gating.

Round 26 (reviewed `44319f0537`, zero consecutive clean reviews): a mechanical stop-caller inventory with dispositions, a vacuous cgroup gate fixed, a runtime toggle, marker wording, WO-03 commands and spec assignments, the shutdown wording and a database-scoped override lock.

Round 27 (reviewed `47f2a76177`, zero consecutive clean reviews): a drained-stream marker predicate that clears without deletion, a flag that follows the repo invariant, the authority at the stop choke point with `agent.stop` refused, a pinned-connection advisory lock, a spawn-record fake leaf, a force-unqualified switch and AC-002.10 scoping.

Round 28 (reviewed `47fd382d4f`, zero consecutive clean reviews): agentctl as the real stop choke point with lifecycle-internal dispositions, backup restore and in-app updater guarded by the marker predicate, WO-00 and WO-03 verification alignment, criteria range.

Round 29 (reviewed `7935030aea`, zero consecutive clean reviews): every process-mutating agentctl route gated, a defined authority token, job-time restore and reset checks with one predicate, the conflict code mapped at boundaries, the runtime flag's tests and files, traceability, systemd leaf pruning.

Round 30 (reviewed `990d2f5c50`, zero consecutive clean reviews): an exact-cancel admission latch for restore and reset, retained-owner resume through a bounded finalize-then-dispose handshake, ownership shutdown dispositions, the shutdown token dropped, WO-02 and WO-03 verification commands and the containment spec.

Round 31 (reviewed `86b20dc59a`, zero consecutive clean reviews): the route-walk limited to process-mutating routes with a positive settlement-route test, controller replacement after verified owner death, restore and reset gated on intents and obligations only, the stall specs and message-queue guard, and the full refusal surface in AC-002.8.

Round 32 (reviewed `83425b7fd1`, zero consecutive clean reviews): AC-002.2 split by eligibility, updater and restore predicates named, the stale shutdown token removed, the admission check moved after the maintenance lock, ACP session mutations fenced, test knobs inventoried, commands and risks.

Round 33 (reviewed `7d4504ded2`, zero consecutive clean reviews): a new fences design owns the permission and session-mutation fence, the SDK option scope, stop-API callers, the reap-proof mirror, lock health and restore reconciliation at the next startup.

Round 34 (reviewed `fa5944cbef`, zero consecutive clean reviews): restore and reset stop agents without detaching before dropping state, every row older than the epoch is superseded at startup (restore and downgrade forfeits), the PostgreSQL override gap is fenced by the epoch, plan front matter and record naming.

Round 35 (reviewed `03fef74244`, zero consecutive clean reviews): a distinct non-detaching drain authority as the last refusable step with a job-held admission guard, unconditional epoch supersession, the restore epoch written into the staged file, WO-00 and WO-02 ownership of the epoch work, the epoch compared at every transition and marker write.

Round 36 (reviewed `d1bd827717`, zero consecutive clean reviews): a forfeit-release handshake and token kind, the drain limited to protected-stream executions, the restore epoch written before verification, WO-02 selectors and anchors, AC-002.8 restart wording.

Round 37 (reviewed `e56ba91652`, zero consecutive clean reviews): the flag gates launch-time containment, stream qualification from admission-time inputs, a leaf-vanished proof, an epoch-to-cause log, and parked messages during the prompt fence.

Round 38 (reviewed `dab4739177`, zero consecutive clean reviews): pinned instances stop through the leaf-receipt path instead of deferring, messages during the fence are rejected not parked, projection inputs without the tuple never change cancellation fields, the flag has a name, a self-escaping-process limit, and a legacy shard. Layering: the single WO-01+WO-02 merge is delivered as four reviewable commit layers (lifecycle quarantine and exact-identity stop; durable intent and restart recovery; containment, receipts and pins; marker, epochs, restore, reset and updater). They cannot ship separately. The flag is off in prod and dev, but a dark partial merge would leave the real path untested in every CI until the last layer, while turning the e2e flag on early would strand sessions in quarantine without the stop; one flag-gated merge keeps the path exercised and shippable, and each layer carries its own regressions.

Round 39 (reviewed `98a1a2084b`, zero consecutive clean reviews): fence-time queue admission kept for MCP and external sends, stall specs split by qualification, one rule for token-less generic stop of a pinned generation, the epoch log in `kandev_meta` rows, a renamed test.

Round 40 (reviewed `64992c11ad`, zero consecutive clean reviews): duplicate fences sections removed, idle-window MCP and external sends re-queued, WO-02 MCP files and package, restore and reset contract alignment, a requirement cross-reference.

Round 41 (reviewed `bdf2ad2641`, zero consecutive clean reviews): WO-00 writes the epoch cause and a missing cause is a forfeit, unowned shutdown converts the pin receipt into the leaf-exit receipt, duplicate subscribe carries a tuple-only notification, PostgreSQL marker and epoch transactions share an advisory lock, the flag travels with each launch request, web direct sends, and wording.

Round 42 (reviewed `487e8e8508`, zero consecutive clean reviews): two PostgreSQL advisory keys, restore causes for skipped epochs, web `cancellation_retryable` in WO-03, MCP stop docs and AC-002.8, graceful survival-on shutdown runs the authorized stop first.

Round 43 (reviewed `c5c0c65590`, zero consecutive clean reviews): REQ-002 moved to its own requirement file with AC-002.11 and .12, a closed token-kind set, flag-off re-admission on live streams, fake-leaf terminals, the restore cause range and anchors, ADR wording and env identities.

Round 44 (reviewed `c3939d40e8`, zero consecutive clean reviews): REQ-001 escalation text scoped to unqualified launches, flag-off re-admission only at stream boundaries, AC-002.12 as diagnostics, a typed localized updater error, enumerated refusals and the token-client Stop, draft-write fallback, summary-pair handling, AC classification.

Round 45 (reviewed `61d76af701`, zero consecutive clean reviews): an updater admission latch and helper re-check, a typed preflight 409, plugin-managed stop dispositions, summary-pair and epoch-input consistency, flag restart metadata, a dedicated presence connection.

Round 46 (reviewed `57755f74fe`, zero consecutive clean reviews): refusals narrowed to unacknowledged or retryable intents, draft failure and closed latch fall back to legacy with a warning, the updater latch tied to the apply guard, dead-harness streams recorded at startup, flag-off admission guard, retention exclusion, a shared i18n mapping, verification selectors.

Round 47 (reviewed `622c34e945`, zero consecutive clean reviews): all refusals narrowed to the Gate-scope states, the updater helper reads the marker unlocked with a non-strict-only latch released on every error and an explicit timer, one closed-latch rule, per-package verification, accept-downgrade forfeit-release before clearing, explicit flag mutability, the 2026-08-03 ADR left unchanged, requirement mapping and idle-cancel guard specs.

Round 48 (reviewed `899bb01a0d`, zero consecutive clean reviews): WO-02 matches the updater latch design, the latch is never released by timeout while the helper may swap and the check and close are atomic, the flag is mutable, cancellation consumers are inventoried, restore and reset escape for stuck obligations, new copy named consistently, ADR cross-references, staged `EnsureMetaTable`, AC-002.13.

Round 49 (reviewed `bbe03ea363`, zero consecutive clean reviews): superseded entries are terminal, pin-only forfeit keeps a non-killing unpin retry, AC-002.13 scope and mapping, summary-pair seeding made consistent, one closed-latch rule.

Round 50 (reviewed `c98e15a03a`, cap reached): forfeited pin-only rows keep counting and restore and reset unpin or refuse, an unprovable supersession is a counted state, deletion finalizes then stops, a file-based updater helper contract, SQLite `K_marker`, package selectors.

## Dependency order

Run the work orders in order. WO-00 must ship in a published release before WO-01 and WO-02 merge, and in a stable release before any stable release with them (release gate). WO-01 and WO-02 land in one merge behind the capability advertised only when both exist. WO-02 consumes WO-01's sentinel, and WO-03's
end-to-end assertions need both.

## Work orders

- [x] [Task 00: Downgrade refusal marker](task-00-downgrade-refusal.md)
- [ ] [Task 01: Authoritative cancel outcome and quarantine](task-01-lifecycle-unacknowledged-cancel.md)
- [ ] [Task 02: Stop the agent after an unacknowledged cancel](task-02-orchestrator-stop.md)
- [ ] [Task 03: Ignore-cancel mock, E2E, and public docs](task-03-ignore-cancel-e2e.md)

## Risks

- Install kinds without cgroup delegation (npx, desktop, macOS, Windows, Docker, stale units, wrapped profiles) keep the legacy cancel, so the incident remains possible there.
- Every standalone exact-capable stream becomes proof-required at admission, even without a cancellation. Release stops at unproven terminals and every submissionless terminal adds an SQL evidence write; watch journal capacity and ACK latency.
- Agents that settle cancellation in more than 3 seconds now restart on their
  next prompt. This is the selected trade-off. Watch the WARN log for
  frequency.
- A launch admitted as legacy during an updater latch window keeps legacy cancel for its whole harness lifetime.
- Every cancel on a qualified launch, acknowledged or not, adds the intent draft, peer prepare-pin, arm CAS, outcome persistence and finalization round trips. An SQL intent-draft write failure or an unavailable proof store falls back to legacy cancel, since nothing has been sent to the peer.
- The Cancelling control lasts through process stop and guarded settlement.
  Forced stops took 3 to 21 seconds in the retained logs. The 15s UI request
  timeout does not override authoritative backend progress.
- Timeout cases exercise stop-and-resume. MCP and join-override specs instead
  verify same-process acknowledgement and pending progress. WO-03 lists both.
- If exact stop fails, the session remains retryable and blocked from prompt
  admission. Readiness recovery must not substitute a broader runtime stop.

## Verification strategy

Each work order owns its regressions, which must fail before the fix. The
package needs desktop and phone E2E evidence for the user-visible outcome.
Do not run full suites. Run the named Go test selectors, scoped Go lint on
changed files, the named E2E specs, and the documentation validators.
