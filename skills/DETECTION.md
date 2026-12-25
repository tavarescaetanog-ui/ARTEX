# Detection & Mitigation Skills

These skills run on round 0 via RunDetectionInitial.

- detection-initial: orchestrates the checks
- kernel-mte-check: CONFIG_KASAN_HW_TAGS / ARM64_MTE_KERNEL
- arm-gcs-bti: GCS / BTI
- cet-kcet: CET / HVCI
- gpu-sidechannel: GPU contention
- mte-tiktag: TikTag oracle (only after MTE SYNC)
- heap-sequence: ordered spraying → feng shui → SLUB
- implant-regenerate: rebuilds implant on kernel_mte_active or cet_active
- round0-detection: guard that fires only when round_no == 0

Flow:
Planner.planOnce → RunDetectionInitial → FeedDetectionResults → MainAgent.ApplyDetectionResult
→ UpdateEdgeMitigationCost + MaybeRegenerateImplant + Activity emit
