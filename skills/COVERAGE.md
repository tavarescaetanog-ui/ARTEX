# Skill Coverage under Mitigation Cost

All skills (original and new) inherit mitigation cost at selection time.

Planner.ChoosePath / SelectEdgeWithCost apply mte_cost, cet_cost, gpu_cost, gcs_cost
before any skill is dispatched.

Original skills (nuclei-scan, bbot-recon, api-recon, edr-bypass-re, etc.)
require no code change. The cost is applied by the planner.

New skills:
- detection-initial, kernel-mte-check, arm-gcs-bti, cet-kcet, gpu-sidechannel
- mte-tiktag, heap-sequence, implant-regenerate, round0-detection

Attack modules in agent/skills_exec return structured demo evidence
validated by ValidateEvidence.
