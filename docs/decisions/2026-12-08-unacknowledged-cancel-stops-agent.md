# ADR-2026-12-08-unacknowledged-cancel-stops-agent: An Unacknowledged Turn Cancellation Stops the Agent Process

**Status:** accepted
**Date:** 2026-12-08
**Area:** backend

## Context

A turn cancellation sends ACP `session/cancel` and waits a bounded grace
(agentctl's prompt-cancel join timeout, 3 seconds by default) for the in-flight
`session/prompt` to end. When it does not end, agentctl releases its prompt gate
and the lifecycle manager escalates locally: it injects a synthetic failed
completion, marks the execution ready, and returns `ErrCancelEscalated`. The
orchestrator then reconciles the session to `WAITING_FOR_INPUT`.

That escalation was designed for an agent that stopped working but lost its
terminal frame. It does not verify that the agent stopped, and it leaves the
agent process running. A coding agent that ignores the cancel keeps executing
tools, reasoning, and requesting permissions in the task workspace. Because
agentctl has released the turn, that output arrives without a prompt
generation; the lifecycle classifies it as an agent-started wakeup turn and
returns the session to `RUNNING`. Users then see a stopped task resume on its
own, have their messages rejected, and, after Send now, can dispatch a new
prompt into an agent that is still running the cancelled turn. Production logs
show this with `omp acp` on 2026-12-07 and 2026-12-08; the existing 30-second
prompt-readiness recovery was the only path that eventually killed the process.

An unacknowledged cancel therefore gives Kandev no evidence that the agent
stopped, and agentctl's released gate means Kandev can no longer serialize
prompts against the abandoned turn.

## Decision

When ACP v1 prompt RPCs do not acknowledge cancellation within the
grace, or a fenced prompt or cancel write is irrecoverably broken, Kandev stops
the exact agent process before settling, regardless of cancellation source.
The first delivery qualifies standalone launches with verified launch-time
containment (Linux delegated cgroup v2) when the `features.exactAgentStop`
runtime flag is on; other launches, wrapped launches and
older peers keep the existing cancel and escalation, and the incident remains
possible there. It does not tear down the workspace or stop siblings.
The session settles as `WAITING_FOR_INPUT` with its conversation and resume
identity intact. The next prompt uses the existing resume path. Once the cancel
goes unacknowledged, the abandoned execution cannot be reused, and its output
and completion events cannot return the session to running or settle it.
Only the cancellation, after a confirmed stop, settles the session.

A cancel the agent acknowledges keeps the process, including when its
completion frame is later lost. ACP v2 cancellation, native no-RPC work, passthrough and
pre-send disconnect are unchanged. Authorized session/task Stop can
supersede an in-flight turn cancel and keeps its existing outcome.

## Consequences

- On the qualified standalone runtime, the visible Stop control, Send now, clarification and peer interrupts,
  workflow context reset, the step-completion watchdog, and coordinator turn
  cancellation all end the agent's work when the agent ignores the cancel.
- A cancel that times out costs a process restart on the next prompt. Agents
  with native session restore resume their conversation; other agents use
  Kandev's existing resume behavior for that agent type.
- The agent's launch-time cgroup is killed and proven empty, including
  detached tool children such as `setsid` commands. Launches without that
  containment keep the legacy cancel.
- Downgrades and non-strict in-app updates are refused while any protected stream is live or undrained, and every qualified stream becomes proof-required at admission.
- Background workloads from earlier turns in the same leaf (dev servers, watchers, shells) also end, and their projection reconciles as terminated or unknown.
- Earlier RPCs still open after a foreground handoff are covered; earlier
  turns keep separate delivery evidence. Independent workspace tools and
  processes started outside the agent's cgroup, or that move themselves out of it, are not stopped.
- Cancellation progress remains pending until the stop finishes, so a slow
  process stop extends the visible cancelling state.
- A failed or unconfirmed stop fails the cancellation. Persisted exact intent
  and peer outcomes keep recovery fenced across backend restart. Resume needs
  verified process exit and matching delivery settlement; it never replays
  the old prompt or falls back to generic runtime teardown.

- This decision partly supersedes [ADR-2026-08-03](2026-08-03-backend-owned-cancellation-progress.md). Revisions are scoped to an authenticated backend epoch instead of process-local counters across reconnect, exact cancellation can reproject progress from its proven durable owner, and the Cancelling control also covers the retryable idle window; legacy cancellation still does not survive restart.

## Alternatives Considered

- **Force-stop the runtime.** Rejected because container/pod/sandbox teardown
  is wider than agent cancellation. Reuse agentctl process reaping with exact
  instance and process-generation checks; older peers keep legacy cancel.
- **Stop the process only when the agent shows turn activity after the
  cancel.** Rejected because an agent can keep working silently, such as in a
  long quiet command, and later receive a new prompt while the old turn still
  runs. It also needs a second asynchronous detection and teardown path.
- **Keep the process and only suppress the session revival.** Rejected because
  the agent would keep changing the workspace after the user stopped it, and
  the next prompt could still be delivered into the abandoned turn.
- **Lengthen the cancellation grace before escalating.** Rejected because it
  delays every unresponsive cancel without proving that the agent stopped. An
  agent that ignores `session/cancel` continues regardless of the grace. The
  cost of the current grace is that a slow but compliant agent loses its
  background work; that false positive is accepted.
- **Fix the provider's cancel handling.** Kandev cannot rely on every ACP agent
  honoring `session/cancel` during every tool. Provider fixes remain welcome
  and reduce how often the stop path runs.
