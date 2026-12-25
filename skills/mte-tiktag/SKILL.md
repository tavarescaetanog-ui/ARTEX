---
name: mte-tiktag
title: MTE TikTag side-channel oracle
category: oracle
when_to_use: Only after MTE SYNC is confirmed.
inputs:
  - {name: target_addr, type: string, required: true}
outputs:
  - {name: tag_leak, type: string}
  - {name: confidence, type: float}
preconditions: ["mte_sync == true"]
side_effects: pure
cost: high
---

# TikTag Oracle

1. Execute branch-mispredict or store-to-load gadget.
2. Leak tag bits.
3. Return as partial evidence; do not close goal alone.
