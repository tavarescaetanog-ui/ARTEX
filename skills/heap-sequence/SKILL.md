---
name: heap-sequence
title: Ordered heap attack sequence
category: attack
when_to_use: When heap layout control is required.
inputs:
  - {name: target_cache, type: string, required: true}
outputs:
  - {name: free_addrs, type: array}
  - {name: layout_ok, type: bool}
preconditions: ["kernel_mte_active == false"]
side_effects: high
cost: high
---

# Heap Sequence Meta-skill

1. Call spraying skill, record free addresses.
2. Pass addresses to feng shui.
3. Call cross-cache SLUB only after layout confirmed.
4. SHE classifies "heap_layout_failed" and regenerates spray size on failure.
