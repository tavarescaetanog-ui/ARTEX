-- internal/rsi/schema.sql
CREATE TABLE IF NOT EXISTS lessons (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    skill_slug    TEXT    NOT NULL,
    gap_type      TEXT    NOT NULL CHECK (gap_type IN
                    ('missing_tool','skill_failure','manual_intervention','slow_path','wrong_output')),
    trigger       TEXT    NOT NULL,
    what_worked   TEXT    NOT NULL DEFAULT '',
    what_failed   TEXT    NOT NULL DEFAULT '',
    confidence    REAL    NOT NULL DEFAULT 0.5 CHECK (confidence BETWEEN 0 AND 1),
    source_run_id TEXT    NOT NULL,
    status        TEXT    NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending','approved','rejected')),
    created_at    TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
    reviewed_at   TEXT,
    reviewer      TEXT,
    UNIQUE (skill_slug, gap_type, trigger)
);
CREATE INDEX IF NOT EXISTS idx_lessons_status ON lessons (status, skill_slug);
CREATE INDEX IF NOT EXISTS idx_lessons_run    ON lessons (source_run_id);
CREATE VIEW IF NOT EXISTS skill_gaps AS
SELECT skill_slug,
       gap_type,
       COUNT(*)                                   AS occurrences,
       MIN(trigger)                               AS example_trigger,
       MAX(created_at)                            AS last_seen,
       SUM(CASE WHEN status = 'pending' THEN 1 ELSE 0 END)  AS pending,
       SUM(CASE WHEN status = 'approved' THEN 1 ELSE 0 END) AS approved
FROM lessons
WHERE status <> 'rejected'
GROUP BY skill_slug, gap_type;
