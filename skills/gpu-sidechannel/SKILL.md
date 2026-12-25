---
name: gpu-sidechannel
title: GPU side-channel detection and channel
category: detect
when_to_use: When main path is blocked and GPU is present.
inputs:
  - {name: host, type: string, required: true}
outputs:
  - {name: gpu_shared, type: bool}
  - {name: contention, type: bool}
preconditions: ["GPU device present"]
side_effects: low
cost: medium
---

# GPU Side-channel

1. Check for /dev/dri or NVIDIA device.
2. Probe WebGL/CUDA command queue contention if possible.
3. Report to SHE as "gpu_sidechannel".
4. Open low-priority alternative edge in dual-graph.
