---
name: arm-gcs-bti
title: ARM GCS and BTI detection
category: detect
when_to_use: Initial exploration on arm64.
inputs:
  - {name: host, type: string, required: true}
outputs:
  - {name: gcs_active, type: bool}
  - {name: bti_active, type: bool}
preconditions: ["arm64 host"]
side_effects: pure
cost: low
---

# ARM GCS / BTI Check

1. Read CPU features for GCSPR_EL0 and BTI landing pads.
2. SHE classifies "gcs_present" or "bti_present" and raises cost.
