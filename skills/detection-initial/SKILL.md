---
name: detection-initial
title: Pre-exploration mitigation detection round
category: detect
when_to_use: Once at the start of every exploration.
inputs:
  - {name: host, type: string, required: true}
outputs:
  - {name: labels, type: array}
preconditions: []
side_effects: pure
cost: low
---

# Initial Detection Round

1. Run kernel-mte-check, arm-gcs-bti, cet-kcet, gpu-sidechannel in parallel.
2. Collect labels via ClassifyMitigation.
3. Update dual-graph costs before any attack worker is released.
4. Planner then chooses edges with the new costs.
