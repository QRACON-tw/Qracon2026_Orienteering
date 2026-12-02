-- Task overview requires a server-side schedule and stable display order.
-- Existing rows remain unavailable until both schedule values are populated.
ALTER TABLE physical_tasks
  ADD COLUMN IF NOT EXISTS list_position INTEGER NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS opens_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS closes_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_physical_tasks_active_schedule
  ON physical_tasks (opens_at, closes_at)
  WHERE active = TRUE;
