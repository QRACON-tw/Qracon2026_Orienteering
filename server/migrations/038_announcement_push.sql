-- Every newly published announcement is pushed once to all active users; existing ones are marked as already pushed.
ALTER TABLE announcements ADD COLUMN IF NOT EXISTS pushed_at timestamptz;
UPDATE announcements SET pushed_at = clock_timestamp() WHERE pushed_at IS NULL;
