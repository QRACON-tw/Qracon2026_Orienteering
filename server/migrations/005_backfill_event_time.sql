-- Preserve when a scored activity happened separately from when an
-- administrator records an offline paper event after the scoring cutoff.
ALTER TABLE score_events
  ADD COLUMN occurred_at TIMESTAMPTZ;

UPDATE score_events
SET occurred_at = created_at
WHERE occurred_at IS NULL;

ALTER TABLE score_events
  ALTER COLUMN occurred_at SET DEFAULT CURRENT_TIMESTAMP,
  ALTER COLUMN occurred_at SET NOT NULL;

ALTER TABLE task_scans
  ADD COLUMN occurred_at TIMESTAMPTZ;

UPDATE task_scans
SET occurred_at = created_at
WHERE occurred_at IS NULL;

ALTER TABLE task_scans
  ALTER COLUMN occurred_at SET DEFAULT CURRENT_TIMESTAMP,
  ALTER COLUMN occurred_at SET NOT NULL;

DROP INDEX IF EXISTS idx_score_events_user_rule_status;
CREATE INDEX idx_score_events_user_rule_status
    ON score_events (user_id, rule_id, status, occurred_at);

CREATE INDEX idx_task_scans_user_task_occurred
    ON task_scans (user_id, task_id, occurred_at);
