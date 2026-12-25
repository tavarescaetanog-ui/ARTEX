CREATE TABLE IF NOT EXISTS decision_log (
    id             BIGSERIAL PRIMARY KEY,
    exploration_id BIGINT NOT NULL REFERENCES explorations(id) ON DELETE CASCADE,
    src_id         BIGINT,
    dst_id         BIGINT,
    reason         TEXT,
    label          TEXT,
    skill          TEXT,
    cost           REAL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_decision_log_exp ON decision_log(exploration_id, created_at DESC);
