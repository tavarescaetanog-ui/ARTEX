---
name: kernel-mte-check
title: Kernel MTE / KASAN HW_TAGS detection
category: detect
when_to_use: At the start of exploration on Linux arm64 hosts to detect kernel-level MTE.
inputs:
  - {name: host, type: string, required: true}
outputs:
  - {name: mte_kernel, type: bool}
  - {name: config_source, type: string}
  - {name: evidence, type: string}
preconditions: ["target is Linux arm64"]
side_effects: pure
cost: low
---

# Kernel MTE Check

1. Read `/proc/config.gz` or `/boot/config-$(uname -r)` or sysfs for CONFIG_KASAN_HW_TAGS and ARM64_MTE_KERNEL.
2. Return true if either is enabled.
3. Record the source of the config as evidence.
4. SHE classifies "kernel_mte_active" if true and raises cost on kernel-heap edges.
