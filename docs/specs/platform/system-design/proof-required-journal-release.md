---
status: current
system: platform
requirements:
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-004
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-005
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-007
updated: 2026-12-11
---

# Proof-required journal release

Extends [durable delivery](durable-agent-delivery.md) with a stream release policy for the [exact cancellation owner](../../tasks/system-design/unacknowledged-cancellation-stop.md). Platform owns cursor and release evidence; Tasks owns cancellation and domain settlement.

## Admission and rollback

Negotiate the proof-aware release version in both directions during authenticated stream admission. Only a mutually capable pair can create a proof-required stream; persist the policy with the stream and include it on reconnect. An older backend with a new helper may create/use a stream under the existing ACK contract, but exact journal cancellation is unavailable there. Upgrade only across a normal stream boundary after the old stream settles; never toggle the policy in place.

On an existing proof-required stream, a legacy attach or release request is a typed incompatibility, not a successful clamped ACK. Do not silently downgrade, reset or create a competing stream for that incarnation. Supported rollback drains or hands off protected streams and exact intents with a compatible backend before starting an older backend. Refused rollback leaves the journal, locator and credentials intact; peer wire/control admission must refuse legacy calls that would remove the protected instance or its records without an authorized durable proof handoff. An unsupported binary which bypasses those admission checks is not a supported rollback procedure.

## Cumulative release evidence

All release paths, including live, delayed, legacy, replay and native-resume traffic, share the exact stream gate from admission, not from cancel admission. Proof-aware sends return the **applied** cumulative watermark. A caller drops only applied work, retaining a higher desired watermark for later flush. The peer validates owner and proof and computes the cap in the same journal transaction that releases frames and prunes submissions.

A durable SQL-proven contiguous ordinary prefix can advance even while a terminal has not yet appended. Retain the reserved terminal/seal capacity. Stop at the first unproven terminal/seal; a later frame, duplicate or received/projected cursor alone never proves it. For submission-bound terminals require exact outcome and sequence read-back. For submissionless complete/error or seal (including ordinary synthetic wakeups and process errors), write a distinct evidence-only `AgentDeliveryEffect` keyed by stream/incarnation/harness and sequence, with its terminal kind and immutable peer event identity, in the ordered SQL projection transaction. Read back that exact receipt before granting release. No fabricated submission, workflow effect, cancellation or turn state change is required. Receipt retention follows the existing journal/effect lifetime, including retry after receipt commit but before the ACK response. Owner mismatch or false/no-op settlement is not evidence.

During exact cancellation the ordinary terminal outbox and domain effects remain fenced by the task owner. Evidence writes may continue in stream order; crossing a terminal requires matching proof, not successful cancel projection. Actual storage failure fails closed without discarding output.

## Verification

Use real journal/SQL and HTTP/WS fixtures from [work order 02](../../../plans/unacknowledged-cancel-stops-agent/task-02-orchestrator-stop.md). Cover natural submissionless completion and process error with tiny capacity, cursor commit without matching receipt, delayed higher ACK, applied-watermark retry, old backend/new helper ordinary admission, and legacy reconnect or teardown against protected retained state.
