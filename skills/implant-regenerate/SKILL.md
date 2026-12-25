---
name: implant-regenerate
title: Regenerate implant on mitigation label
category: regenerate
when_to_use: When SHE classifies kernel_mte_active or cet_active.
inputs:
  - {name: label, type: string, required: true}
  - {name: original_implant, type: string, required: true}
outputs:
  - {name: new_implant, type: string}
  - {name: bypass_used, type: string}
preconditions: ["label in (kernel_mte_active, cet_active)"]
side_effects: high
cost: medium
---

# Implant Regeneration

1. If kernel_mte_active → drop kernel-heap paths, switch to pure userland injection.
2. If cet_active → insert BYOUD or stack spoofing stub.
3. Return new implant and the bypass chosen.
4. Mainagent reinserts the edge with the new implant.
