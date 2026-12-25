# Reasoning Logic — ARTEX

## Flow

1. Round 0
   LiveSkillRunner runs host checks (KASAN/MTE, CET, GCS/BTI, GPU).
   Output goes to ClassifyMitigation.

2. ClassifyMitigation
   Maps output string → label:
   - kernel_mte_active
   - cet_active
   - gcs_present
   - gpu_sidechannel
   - mte_sync

3. ApplyDetectionResult
   Label updates dual-graph cost columns (mte_cost, cet_cost, gpu_cost, gcs_cost).
   MaybeRegenerateImplant produces a bypass marker if label is blocking.

4. EffectiveEdgeCost
   base + sum of the four cost columns on the edge.
   FirstEdge supplies real src/dst when any edge exists.

5. PathUtility
   utility = mitigation_cost + (1 - historical_success)
   lower is better.

6. ShouldUseSideChannel
   true only when utility >= 0.7.

7. ChoosePath
   computes utility, decides side-channel, logs reason
   ("utility" or "sidechannel_allowed") into decision_log.

8. OrderedHeapSequence
   only fired when planner needs heap work.
   order: spray → feng shui → SLUB.

## Invariants

- Cost is applied before any skill dispatch.
- Side-channel is never preferred when main path utility is low.
- Every decision is written to decision_log.
- Regeneration creates a zero-cost bypass edge.

## Historical Success

exploration_edges now tracks success_count and attempt_count (migration 0053).

EdgeHistoricalSuccess returns the ratio (neutral 0.5 prior if no attempts).
ChoosePath uses the real ratio when the caller passes the neutral prior.

## Multi-path

ComparePaths evaluates two candidate edges and returns the one with lower PathUtility.
