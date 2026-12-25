---
name: round0-detection
title: Trigger detection-initial exactly once on round 0
category: orchestration
when_to_use: At exploration start, before any attack worker.
inputs:
  - {name: exploration_id, type: int, required: true}
outputs:
  - {name: labels_applied, type: int}
preconditions: ["round_no == 0"]
side_effects: pure
cost: low
---

# Round 0 Detection Trigger

1. If exploration.round_no == 0, call detection-initial.
2. For each result, MainAgent.ApplyDetectionResult updates the edge costs.
3. Mark round as detection-complete so it never re-runs.
4. Release attack workers only after this returns.
