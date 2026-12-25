-- Idempotency flag for round-0 detection.
ALTER TABLE explorations
    ADD COLUMN IF NOT EXISTS detection_done BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_explorations_detection_done ON explorations(detection_done) WHERE detection_done = FALSE;
