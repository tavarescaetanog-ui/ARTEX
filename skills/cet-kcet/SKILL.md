---
name: cet-kcet
title: CET / KCET detection and bypass selection
category: detect
when_to_use: Windows or HVCI hosts.
inputs:
  - {name: host, type: string, required: true}
outputs:
  - {name: cet_active, type: bool}
  - {name: bypass, type: string}
preconditions: ["Windows host"]
side_effects: low
cost: medium
---

# CET / KCET

1. Detect HVCI SHSTK.
2. If active, select BYOUD or stack spoofing path.
3. SHE regenerates implant with chosen bypass.
