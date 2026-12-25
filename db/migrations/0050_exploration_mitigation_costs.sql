-- Add mitigation cost columns to exploration_edges for SHE labels.
-- Costs are updated by the mainagent after ClassifyMitigation.

ALTER TABLE exploration_edges
    ADD COLUMN IF NOT EXISTS mte_cost REAL NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS cet_cost REAL NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS gpu_cost REAL NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS gcs_cost REAL NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_expedges_mte ON exploration_edges(mte_cost) WHERE mte_cost > 0;
CREATE INDEX IF NOT EXISTS idx_expedges_cet ON exploration_edges(cet_cost) WHERE cet_cost > 0;
