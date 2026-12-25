# Original Skills Linked to Cost Flow

Existing skills (nuclei-scan, bbot-recon, api-recon, edr-bypass-re, etc.)
now inherit mitigation cost via EffectiveEdgeCost / ChoosePath.

When the planner selects any edge that leads to these skills,
SelectEdgeWithCost and ChoosePath apply the current mte/cet/gpu/gcs costs.

No skill code change required; the cost is applied at selection time.
